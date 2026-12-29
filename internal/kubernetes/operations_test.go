package kubernetes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	kt "k8s.io/client-go/testing"
	mv "k8s.io/metrics/pkg/apis/metrics/v1beta1"
	mFake "k8s.io/metrics/pkg/client/clientset/versioned/fake"

	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func TestNodeAndPodMetrics(t *testing.T) {
	n := &v1.Node{ObjectMeta: metadata("", "worker")}
	n.Status.Allocatable = v1.ResourceList{v1.ResourceCPU: resource.MustParse("3900m"), v1.ResourceMemory: resource.MustParse("8Gi")}
	p := testPod(0, "v1", true)
	p.Spec.NodeName = n.Name
	container := func(cpu string) v1.Container {
		return v1.Container{Resources: v1.ResourceRequirements{Requests: v1.ResourceList{v1.ResourceCPU: resource.MustParse(cpu)}}}
	}
	side := container("200m")
	side.RestartPolicy = ptr(v1.ContainerRestartPolicyAlways)
	p.Spec.InitContainers = []v1.Container{side, container("1")}
	p.Spec.Containers = []v1.Container{container("300m")}
	p.Spec.Overhead = v1.ResourceList{v1.ResourceCPU: resource.MustParse("50m")}
	g, env, c := setup(t, n, p)
	usage := v1.ResourceList{v1.ResourceCPU: resource.MustParse("250m"), v1.ResourceMemory: resource.MustParse("128Mi")}
	metrics := mFake.NewSimpleClientset()
	metrics.PrependReactor("list", "nodes", func(kt.Action) (bool, runtime.Object, error) {
		return true, &mv.NodeMetricsList{Items: []mv.NodeMetrics{{ObjectMeta: n.ObjectMeta, Usage: usage}}}, nil
	})
	metrics.PrependReactor("list", "pods", func(kt.Action) (bool, runtime.Object, error) {
		return true, &mv.PodMetricsList{Items: []mv.PodMetrics{{ObjectMeta: p.ObjectMeta, Containers: []mv.ContainerMetrics{{Usage: usage}, {Usage: usage}}}}}, nil
	})
	c.Metrics = metrics
	ctx := t.Context()
	nodes, e := g.GetNodes(ctx, env)
	check(t, e)
	equal(t, *nodes[0].CPUAllocatableMillis, 3900)
	equal(t, *nodes[0].MemoryAllocatableBytes, int64(8<<30))
	check(t, g.SetSchedulable(ctx, env, "worker", false))
	nodes, e = g.GetNodes(ctx, env)
	check(t, e)
	equal(t, *nodes[0].Schedulable, false)
	readings, e := g.GetNodeMetrics(ctx, env)
	check(t, e)
	equal(t, value(readings[0].CPURequestMillis), 1250)
	equal(t, value(readings[0].CPUMillis), 250)
	pods, e := g.GetCurrentMetrics(ctx, env, "team", "shop")
	check(t, e)
	equal(t, len(pods), 1)
	equal(t, pods[0].CPUMillis, 500)
	equal(t, pods[0].MemoryBytes, int64(256<<20))
	c.Metrics = nil
	readings, e = g.GetNodeMetrics(ctx, env)
	check(t, e)
	equal(t, value(readings[0].CPURequestMillis), 1250)
	equal(t, readings[0].CPUMillis, nil)
}

func TestIDE(t *testing.T) {
	g, env, c := setup(t)
	enableTraefik(c)
	g.Config.IDE = config.IDEConfig{Image: "code-server", Domain: "example.com", HTTPS: true, Middleware: "login, private"}
	ctx := t.Context()
	defaults, e := g.GetDefaultIDEConfig(ctx, env)
	check(t, e)
	equal(t, defaults.Extensions, "anthropic.claude-code")
	cm, e := c.Kube.CoreV1().ConfigMaps("work").Get(ctx, "ide-config", meta.GetOptions{})
	check(t, e)
	equal(t, cm.Data["settings.json"], defaults.Settings)
	b := &domain.ApplicationBuildConfig{SourceConfig: domain.NewGitSourceConfig("https://git/repo")}
	id, e := g.Create(ctx, "team", "shop", env, &domain.Application{Name: "shop"}, b, port.CreateIDECommand{
		Name:       "workspace",
		Branch:     "main",
		Settings:   `{"theme":"a'b"}`,
		Env:        "A=hello\n#omit\nB=v=1",
		Extensions: "extension",
	})
	check(t, e)
	items, e := g.List(ctx, env, "shop")
	check(t, e)
	equal(t, len(items), 1)
	equal(t, items[0].ID, "shop-ide-"+id)
	equal(t, items[0].Name, "workspace")
	s, e := workload(ctx, c, "work", items[0].ID)
	check(t, e)
	equal(t, len(s.Spec.Template.Spec.Containers[0].Env), 3)
	equal(t, strings.Contains(s.Spec.Template.Spec.InitContainers[0].Command[2], "--depth"), false)
	r, e := c.Dynamic.Resource(ingressRoutes).Namespace("work").Get(ctx, s.Name, meta.GetOptions{})
	check(t, e)
	raw := jsonString(r.Object["spec"])
	for _, part := range []string{`"syntax":"v3"`, "websecure", "HostRegexp", "login", "private"} {
		equal(t, strings.Contains(raw, part), true)
	}
	check(t, g.Delete(ctx, env, s.Name))
}

func TestSandbox(t *testing.T) {
	g, env, c := setup(t)
	gw := NewSandboxGateway(g)
	ctx := t.Context()
	s := port.PersistentSandboxSpec{
		SandboxID:       "box",
		Image:           "alpine-mate",
		Name:            "desktop",
		MemoryLimit:     "512",
		CreatedByUserID: "user",
		Env:             map[string]string{"TZ": "UTC"},
	}
	item, e := gw.CreatePersistent(ctx, env, s)
	check(t, e)
	equal(t, item.Status, domain.SandboxStatusPending)
	set, e := workload(ctx, c, "work", sandboxPrefix+s.SandboxID)
	check(t, e)
	pod := set.Spec.Template.Spec
	equal(t, pod.Containers[0].Image, "linuxserver/webtop:alpine-mate")
	equal(t, pod.Volumes[1].EmptyDir.Medium, v1.StorageMediumMemory)
	svc, e := c.Kube.CoreV1().Services("work").Get(ctx, set.Name, meta.GetOptions{})
	check(t, e)
	equal(t, svc.Spec.Ports[1].Port, 3001)
	list, e := gw.ListPersistent(ctx, env, "user", "alpine-mate")
	check(t, e)
	equal(t, len(list), 1)
	check(t, gw.DeletePersistent(ctx, env, s.SandboxID))
	item, e = gw.FindPersistent(ctx, env, s.SandboxID)
	check(t, e)
	equal(t, item, nil)
	s.Image = "python:3.12-slim"
	s.UseDefaultKeepalive = true
	custom, builtin, e := persistentSet("work", s)
	check(t, e)
	equal(t, builtin, false)
	equal(t, custom.Labels[sandboxImage], "python_3.12-slim")
	equal(t, strings.Contains(custom.Spec.Template.Spec.Containers[0].Command[2], "sleep infinity"), true)
	job, e := sandboxJob("work", port.SandboxJobSpec{
		Image:                   "alpine",
		Command:                 "echo $(date)",
		TimeoutSeconds:          60,
		TTLSecondsAfterFinished: 30,
	})
	check(t, e)
	equal(t, *job.Spec.ActiveDeadlineSeconds, 60)
	equal(t, *job.Spec.TTLSecondsAfterFinished, 30)
	equal(t, job.Spec.Template.Spec.Containers[0].Command[2], "echo $$(date)")
}

func TestGitCredentialAndFilesystem(t *testing.T) {
	g, env, c := setup(t)
	ctx := t.Context()
	env.GitCredential = &domain.GitCredential{Username: "test", Password: "example", PrivateKey: "example-key"}
	check(t, g.SyncGitCredentialSecret(ctx, env))
	api := c.Kube.CoreV1().Secrets("work")
	s, e := api.Get(ctx, "git-credential", meta.GetOptions{})
	check(t, e)
	equal(t, string(s.Data["id_rsa"]), "example-key\n")
	equal(t, string(s.Data[".netrc"]), "default login test password example\n")
	env.GitCredential = nil
	check(t, g.SyncGitCredentialSecret(ctx, env))
	_, e = api.Get(ctx, "git-credential", meta.GetOptions{})
	equal(t, apierrors.IsNotFound(e), true)
	entries, e := parseDirectory("/app", "LF\t123\tB\nD\t0\tZ\nLD\t0\ta\nF\tbad\tx\n")
	check(t, e)
	equal(t, entries[0].Type, port.PodFileTypeSymlinkDirectory)
	equal(t, entries[0].Path, "/app/a")
	equal(t, *entries[2].Size, 123)
	equal(t, entries[3].Size, nil)
	equal(t, g.DeletePath(ctx, env, "team", "pod", "shop", "/").Error(), "Refusing to delete root path")
	equal(t, g.CreateDirectory(ctx, env, "team", "pod", "shop", "bad\n").Error(), "Invalid path")
	equal(t, quote("one'two"), `'one'\''two'`)
}

func TestDirectClientCancellation(t *testing.T) {
	disconnected := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(disconnected)
	}))
	defer server.Close()
	c, e := NewDirectClient(&domain.KubernetesApiServer{URL: server.URL})
	check(t, e)
	r, e := c.Kube.CoreV1().Pods("ns").GetLogs("pod", &v1.PodLogOptions{Follow: true}).Stream(t.Context())
	check(t, e)
	defer r.Close()
	check(t, c.Close())
	take(t, disconnected)
}
