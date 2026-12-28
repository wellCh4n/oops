package kubernetes

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	apps "k8s.io/api/apps/v1"
	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/wellch4n/oops/assets"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func resourceID() string { return crypto.NewNanoID() }

func (g *Gateway) GetDefaultIDEConfig(ctx context.Context, env *domain.Environment) (*port.IdeConfigDto, error) {
	raw, e := assets.FS.ReadFile("ide-default-config.json")
	if e != nil {
		return nil, e
	}
	var defaults struct {
		Settings        json.RawMessage
		Env, Extensions string
	}
	if e = json.Unmarshal(raw, &defaults); e != nil {
		return nil, e
	}
	dto := &port.IdeConfigDto{
		Settings:   jsonString(defaults.Settings),
		Env:        defaults.Env,
		Extensions: defaults.Extensions,
	}
	if env == nil {
		return dto, nil
	}
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	api := c.Kube.CoreV1().ConfigMaps(env.WorkNamespace)
	cm, e := api.Get(ctx, "ide-config", meta.GetOptions{})
	if apierrors.IsNotFound(e) {
		cm = &v1.ConfigMap{ObjectMeta: metadata(env.WorkNamespace, "ide-config")}
	} else if e != nil {
		return nil, e
	}
	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	settings, a := cm.Data["settings.json"]
	vars, b := cm.Data[".env"]
	extensions, d := cm.Data["extensions"]
	if a && b && d {
		return &port.IdeConfigDto{Settings: settings, Env: vars, Extensions: extensions}, nil
	}
	cm.Data["settings.json"] = dto.Settings
	cm.Data[".env"] = dto.Env
	cm.Data["extensions"] = dto.Extensions
	_, e = save(ctx, api, cm)
	return dto, e
}

func (g *Gateway) Create(ctx context.Context, namespace, appName string, env *domain.Environment, app *domain.Application, b *domain.ApplicationBuildConfig, req port.CreateIdeCommand) (string, error) {
	fetch, e := gitFetch(g.Config.Pipeline.Image.Clone, b.Repository(), req.Branch, false)
	if e != nil {
		return "", e
	}
	settings := strings.TrimSpace(req.Settings)
	if settings == "" {
		defaults, e := g.GetDefaultIDEConfig(ctx, env)
		if e != nil {
			return "", e
		}
		settings = defaults.Settings
	}
	id := resourceID()
	name := appName + "-ide-" + id
	ns := env.WorkNamespace
	m := metadata(ns, name)
	m.Labels = map[string]string{typeLabel: "IDE", "oops.app": app.Name, "oops.ide.id": id}
	if strings.TrimSpace(req.Name) != "" {
		m.Annotations = map[string]string{"oops.ide.name": req.Name}
	}
	home := quote("/home/coder/" + appName)
	commands := []string{
		"cp -r /workspace " + home,
		"mkdir -p /home/coder/.local/share/code-server/User",
		"printf '%s' " + quote(settings) + " > /home/coder/.local/share/code-server/User/settings.json",
	}
	for ext := range strings.SplitSeq(req.Extensions, "\n") {
		if ext = strings.TrimSpace(ext); ext != "" {
			commands = append(commands, "code-server --install-extension "+quote(ext))
		}
	}
	commands = append(commands, "exec code-server --bind-addr 0.0.0.0:1114 --auth none --disable-workspace-trust --proxy-domain '{{port}}-{{host}}' "+home)
	main := shellContainer(app.Name, g.Config.IDE.Image, strings.Join(commands, " && "))
	main.WorkingDir = ""
	for line := range strings.SplitSeq(req.Env, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			main.Env = append(main.Env, v1.EnvVar{Name: strings.TrimSpace(k), Value: escapeExpansion(strings.TrimSpace(v))})
		}
	}
	main.Env = append(main.Env, v1.EnvVar{
		Name:  "EXTENSIONS_GALLERY",
		Value: `{"serviceUrl":"https://marketplace.visualstudio.com/_apis/public/gallery","itemUrl":"https://marketplace.visualstudio.com/items"}`,
	})
	main.Ports = []v1.ContainerPort{{ContainerPort: 1114}}
	main.ReadinessProbe = &v1.Probe{
		ProbeHandler:        v1.ProbeHandler{HTTPGet: &v1.HTTPGetAction{Path: "/", Port: intstr.FromInt(1114)}},
		InitialDelaySeconds: 5,
		PeriodSeconds:       5,
		FailureThreshold:    60,
	}
	pod := v1.PodSpec{
		InitContainers: []v1.Container{fetch},
		Containers:     []v1.Container{main},
		Volumes:        []v1.Volume{emptyDir("workspace"), gitVolume()},
	}
	sts := &apps.StatefulSet{
		ObjectMeta: m,
		Spec: apps.StatefulSetSpec{
			Replicas:    ptr(int32(1)),
			ServiceName: name,
			Selector:    &meta.LabelSelector{MatchLabels: m.Labels},
			Template:    v1.PodTemplateSpec{ObjectMeta: meta.ObjectMeta{Labels: m.Labels}, Spec: pod},
		},
	}
	c, e := g.client(env)
	if e != nil {
		return "", e
	}
	api := c.Kube.AppsV1().StatefulSets(ns)
	created, e := api.Create(ctx, sts, meta.CreateOptions{})
	if e != nil {
		return "", e
	}
	if e = applyService(ctx, c, created, []v1.ServicePort{portSpec("web", 80, 1114)}); e == nil {
		e = g.ideRoute(ctx, c, created)
	}
	if e != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return "", errors.Join(e, ignoreMissing(api.Delete(cleanup, name, meta.DeleteOptions{})))
	}
	return id, nil
}

func (g *Gateway) ideRoute(ctx context.Context, c *ClientBundle, s *apps.StatefulSet) error {
	ok, _, e := traefik(c)
	if e != nil || !ok {
		return e
	}
	m := metadata(s.Namespace, s.Name)
	m.OwnerReferences = owner(s)
	var tlsConfig object
	entry := "web"
	if g.Config.IDE.HTTPS {
		entry = "websecure"
		tlsConfig = object{"certResolver": g.Config.Ingress.CertResolver}
	}
	host := s.Name + "." + g.Config.IDE.Domain
	obj := route(m, host, s.Name, entry, 80, tlsConfig, g.Config.IDE.ResolvedMiddlewares(), true)
	return saveCRD(ctx, c.Dynamic.Resource(ingressRoutes).Namespace(s.Namespace), obj)
}

func (g *Gateway) Delete(ctx context.Context, env *domain.Environment, name string) error {
	if env == nil {
		return nil
	}
	return g.DeleteWorkload(ctx, env, env.WorkNamespace, name)
}

func (g *Gateway) List(ctx context.Context, env *domain.Environment, appName string) ([]port.IdeDto, error) {
	out := []port.IdeDto{}
	if env == nil {
		return out, nil
	}
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	list, e := c.Kube.AppsV1().StatefulSets(env.WorkNamespace).List(ctx, meta.ListOptions{LabelSelector: typeLabel + "=IDE,oops.app=" + appName})
	if e != nil {
		return nil, e
	}
	slices.SortFunc(list.Items, func(a, b apps.StatefulSet) int { return b.CreationTimestamp.Time.Compare(a.CreationTimestamp.Time) })
	for _, s := range list.Items {
		out = append(out, port.IdeDto{
			ID:        s.Name,
			Name:      cmp.Or(s.Annotations["oops.ide.name"], s.Name),
			Host:      s.Name + "." + g.Config.IDE.Domain,
			HTTPS:     g.Config.IDE.HTTPS,
			CreatedAt: timestamp(s.CreationTimestamp.Time),
			Ready:     s.Status.ReadyReplicas > 0,
		})
	}
	return out, nil
}
