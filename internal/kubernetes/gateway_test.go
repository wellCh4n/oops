package kubernetes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	mFake "k8s.io/metrics/pkg/client/clientset/versioned/fake"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func equal[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func setup(t *testing.T, objects ...runtime.Object) (*Gateway, *domain.Environment, *ClientBundle) {
	t.Helper()
	client := fake.NewClientset(objects...)
	dyn := dfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{ingressRoutes: "IngressRouteList", middlewares: "MiddlewareList"})
	bundle := &ClientBundle{Kube: client, Dynamic: dyn, Metrics: mFake.NewSimpleClientset()}
	pool := NewClientPool()
	pool.factory = func(*domain.KubernetesApiServer, time.Duration) (*ClientBundle, error) { return bundle, nil }
	g := &Gateway{Pool: pool, Config: config.Defaults().Oops}
	t.Cleanup(func() { g.Close(); pool.Close() })
	env := &domain.Environment{
		Name:                "prod",
		WorkNamespace:       "work",
		KubernetesApiServer: &domain.KubernetesApiServer{URL: "https://cluster", Token: "test"},
		ImageRepository:     &domain.ImageRepository{URL: "https://repo.local/team/", Username: "test", Password: "example"},
	}
	return g, env, bundle
}

func enableTraefik(c *ClientBundle) {
	client := c.Kube.(*fake.Clientset)
	client.Resources = append(client.Resources, &meta.APIResourceList{
		GroupVersion: traefikVersion.String(),
		APIResources: []meta.APIResource{{Name: "ingressroutes", Kind: "IngressRoute"}, {Name: "middlewares", Kind: "Middleware"}},
	})
}

func TestClientPool(t *testing.T) {
	pool := NewClientPool()
	defer pool.Close()
	api := &domain.KubernetesApiServer{URL: "https://cluster", Token: "a"}
	a, e := pool.Get(api)
	check(t, e)
	equal(t, a.Config.Insecure, true)
	equal(t, a.Config.Host, api.URL)
	equal(t, a.Config.BearerToken, "a")
	b, e := pool.Get(api)
	check(t, e)
	equal(t, b, a)
	api.Token = "b"
	b, e = pool.Get(api)
	check(t, e)
	if b == a || b.transport == a.transport {
		t.Fatal("credentials shared client")
	}
	direct, e := NewDirectClient(api)
	check(t, e)
	defer direct.Close()
	if direct.transport == b.transport {
		t.Fatal("stream shares transport")
	}
	pool.evict(time.Now().Add(idleTTL))
	equal(t, len(pool.clients), 0)
	check(t, pool.Close())
	if _, e = pool.Get(api); e == nil {
		t.Fatal("closed pool reopened")
	}
}

func TestAPIErrorTranslation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	server.Close()
	pool := NewClientPool()
	defer pool.Close()
	g := &Gateway{Pool: pool}
	_, e := g.NamespaceExists(t.Context(), &domain.KubernetesApiServer{URL: server.URL}, "team")
	if !bizerr.IsEnvironmentUnreachable(e) {
		t.Fatalf("got %T %v", e, e)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	g, env, c := setup(t)
	ctx := t.Context()
	items := []port.UpdateConfigMapCommand{
		{Key: "ZZ", Value: "first", Group: " api ", Comment: " note "},
		{Key: "token", Secret: true, Value: "test"},
		{Key: "A.yaml", MountPath: " /app/a.yaml ", Value: "plain"},
		{Key: "cert", Secret: true, MountPath: "/tls/cert", Value: "secret"},
	}
	check(t, g.UpdateConfigMap(ctx, env, "team", "shop", items))
	got, e := g.GetConfigMaps(ctx, env, "team", "shop")
	check(t, e)
	equal(t, len(got), 4)
	equal(t, got[0].Group, "api")
	equal(t, got[0].Comment, "note")
	equal(t, got[1].Value, "test")
	equal(t, got[2].MountPath, "/app/a.yaml")
	equal(t, got[3].Secret, true)
	cm, e := c.Kube.CoreV1().ConfigMaps("team").Get(ctx, "shop.files", meta.GetOptions{})
	check(t, e)
	equal(t, cm.Annotations[mountsKey], `{"A.yaml":"/app/a.yaml"}`)
	equal(t, annotation[configMeta](cm.ObjectMeta, configMetaKey)["A.yaml"].Order != nil, true)
	cm.Annotations[configMetaKey] = "bad"
	equal(t, len(annotation[configMeta](cm.ObjectMeta, configMetaKey)), 0)
	check(t, g.UpdateConfigMap(ctx, env, "team", "shop", nil))
	got, e = g.GetConfigMaps(ctx, env, "team", "shop")
	check(t, e)
	equal(t, len(got), 0)
	_, e = c.Kube.CoreV1().ConfigMaps("team").Get(ctx, "shop", meta.GetOptions{})
	check(t, e)
	_, e = c.Kube.CoreV1().Secrets("team").Get(ctx, "shop.files", meta.GetOptions{})
	equal(t, apierrors.IsNotFound(e), true)
}

func TestDeployAndWithdraw(t *testing.T) {
	g, env, c := setup(t)
	ctx := t.Context()
	enableTraefik(c)
	check(t, g.SyncImagePullSecret(ctx, env))
	check(t, g.UpdateConfigMap(ctx, env, "team", "shop", []port.UpdateConfigMapCommand{
		{Key: "db.ini", MountPath: "/etc/db.ini"},
		{Key: "cert", Secret: true, MountPath: "/etc/cert"},
	}))
	app := &domain.Application{Name: "shop", Namespace: "team"}
	p := &domain.Pipeline{ID: "p1", Artifact: "app:v2"}
	spec := &domain.RuntimeEnvironmentConfig{Replicas: ptr(3), CPURequest: "0.25", MemoryLimit: "512"}
	hc := &domain.HealthCheck{Liveness: &domain.Probe{Enabled: ptr(true), Path: "health"}}
	svc := &domain.ApplicationServiceConfig{
		Port:          ptr(8080),
		InternalPorts: []int{80, 8080, 8081, 8081},
		EnvironmentConfigs: []domain.ServiceEnvironmentConfig{{
			Environment:           "prod",
			Host:                  "app.test.com",
			HTTPS:                 ptr(true),
			BasicAuthEnabled:      ptr(true),
			BasicAuthUsername:     "user",
			BasicAuthPasswordHash: "hash",
		}},
	}
	expert := &domain.ExpertEnvironmentConfig{
		Priority:           "HIGH",
		ServiceAccountName: "app",
		NodeNames:          []string{"n2", "n1", "n1"},
	}
	r := &domain.RolloutState{TotalReplicas: 3, TargetReplicas: 1}
	domains := []*domain.Domain{
		{Host: "test.com"},
		{
			Host:     "app.test.com",
			CertMode: ptr(domain.DomainCertModeUploaded),
			CertPEM:  ptr("certificate"),
			KeyPEM:   ptr("key"),
		},
	}
	deploy := func() { t.Helper(); check(t, g.Deploy(ctx, p, app, env, spec, hc, svc, expert, r, domains)) }
	deploy()
	s, e := workload(ctx, c, "team", "shop")
	check(t, e)
	equal(t, getPartition(s), 2)
	equal(t, s.Annotations[pipelineLabel], "p1")
	ps := s.Spec.Template.Spec
	equal(t, *ps.EnableServiceLinks, false)
	equal(t, ps.ServiceAccountName, "app")
	equal(t, ps.PriorityClassName, "oops-high-priority")
	equal(t, len(ps.Volumes), 2)
	main := ps.Containers[0]
	equal(t, len(main.EnvFrom), 2)
	equal(t, main.VolumeMounts[0].SubPath, "db.ini")
	equal(t, main.LivenessProbe.HTTPGet.Path, "/health")
	equal(t, main.Resources.Limits.Memory().Value(), int64(512<<20))
	x := ExpertConfigFromStatefulSet("prod", s)
	equal(t, strings.Join(x.NodeNames, ","), "n1,n2")
	pc, e := c.Kube.SchedulingV1().PriorityClasses().Get(ctx, ps.PriorityClassName, meta.GetOptions{})
	check(t, e)
	equal(t, pc.Value, int32(1000000))
	service, e := c.Kube.CoreV1().Services("team").Get(ctx, "shop", meta.GetOptions{})
	check(t, e)
	equal(t, len(service.Spec.Ports), 3)
	equal(t, service.Spec.Ports[0].TargetPort.IntVal, 8080)
	equal(t, service.OwnerReferences[0].Name, "shop")
	api := c.Kube.CoreV1().Secrets("team")
	for _, key := range []string{"dockerhub", "domain-app-test-com", "shop-basic-auth-app-test-com"} {
		_, e = api.Get(ctx, key, meta.GetOptions{})
		check(t, e)
	}
	routes := c.Dynamic.Resource(ingressRoutes).Namespace("team")
	for _, schema := range []string{"http", "https"} {
		route, e := routes.Get(ctx, "shop-"+schema+"-app-test-com", meta.GetOptions{})
		check(t, e)
		raw := jsonString(route.Object["spec"])
		if schema == "http" {
			equal(t, strings.Contains(raw, redirectName), true)
			equal(t, strings.Contains(raw, "basic-auth"), false)
		} else {
			equal(t, strings.Contains(raw, "domain-app-test-com"), true)
			equal(t, strings.Contains(raw, "basic-auth"), true)
		}
	}
	views, e := g.GetApplicationResources(ctx, env, "team", "shop")
	check(t, e)
	equal(t, len(views), 4)
	equal(t, strings.Contains(views[0].Data, "kind: StatefulSet"), true)
	svc.EnvironmentConfigs = nil
	deploy()
	ls, e := routes.List(ctx, meta.ListOptions{})
	check(t, e)
	equal(t, len(ls.Items), 0)
	_, e = api.Get(ctx, "shop-basic-auth-app-test-com", meta.GetOptions{})
	equal(t, apierrors.IsNotFound(e), true)
	mw, e := c.Dynamic.Resource(middlewares).Namespace("team").List(ctx, meta.ListOptions{})
	check(t, e)
	equal(t, len(mw.Items), 1)
	equal(t, mw.Items[0].GetName(), redirectName)
}

func TestNoTraefik(t *testing.T) {
	g, env, _ := setup(t)
	check(t, g.Deploy(t.Context(), &domain.Pipeline{Artifact: "a"}, &domain.Application{Name: "shop", Namespace: "team"}, env, nil, nil, nil, nil, nil, nil))
}
