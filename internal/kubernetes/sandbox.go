package kubernetes

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"

	apps "k8s.io/api/apps/v1"
	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

const (
	sandboxPrefix  = "oops-sandbox-"
	sandboxID      = "oops.sandbox.id"
	sandboxKind    = "oops.sandbox.kind"
	sandboxCreator = "oops.sandbox.created-by"
	sandboxImage   = "oops.sandbox.image"
	sandboxName    = "oops.sandbox.name"
)

// SandboxGateway has its own Stream signature distinct from pod logs.
type SandboxGateway struct{ gateway *Gateway }

func NewSandboxGateway(g *Gateway) *SandboxGateway { return &SandboxGateway{gateway: g} }

var invalidLabel = regexp.MustCompile(`[^A-Za-z0-9._-]`)

func imageLabel(image string) string {
	v := invalidLabel.ReplaceAllString(image, "_")
	return strings.Trim(v[:min(63, len(v))], "._-")
}

func sandboxLabels(id, kind, user, image string) map[string]string {
	m := map[string]string{typeLabel: "sandbox", sandboxKind: kind}
	if id != "" {
		m[sandboxID] = id
	}
	if user != "" {
		m[sandboxCreator] = user
	}
	if image != "" {
		m[sandboxImage] = imageLabel(image)
	}
	return m
}

func sandboxPod(image string, env map[string]string, spec domain.RuntimeEnvironmentConfig) (v1.PodSpec, error) {
	resources, e := mergeResources(v1.ResourceRequirements{}, spec)
	if e != nil {
		return v1.PodSpec{}, e
	}
	c := v1.Container{
		Name:            "sandbox",
		Image:           image,
		ImagePullPolicy: v1.PullAlways,
		Resources:       resources,
		SecurityContext: &v1.SecurityContext{Privileged: ptr(true)},
	}
	for _, name := range slices.Sorted(maps.Keys(env)) {
		c.Env = append(c.Env, v1.EnvVar{Name: name, Value: escapeExpansion(env[name])})
	}
	return v1.PodSpec{Containers: []v1.Container{c}, ImagePullSecrets: []v1.LocalObjectReference{{Name: "dockerhub"}}}, nil
}

func persistentSet(ns string, s port.PersistentSandboxSpec) (*apps.StatefulSet, bool, error) {
	m := metadata(ns, sandboxPrefix+s.SandboxID)
	m.Labels = sandboxLabels(s.SandboxID, "persistent", s.CreatedByUserID, s.Image)
	m.Annotations = map[string]string{
		sandboxName:                   s.Name,
		sandboxImage:                  s.Image,
		"oops.sandbox.cpu-request":    s.CPURequest,
		"oops.sandbox.cpu-limit":      s.CPULimit,
		"oops.sandbox.memory-request": s.MemoryRequest,
		"oops.sandbox.memory-limit":   s.MemoryLimit,
	}
	image, vars := s.Image, s.Env
	builtin, known := domain.FindBuiltinSandboxRuntime(s.Image)
	selector := m.Labels
	if known {
		image = builtin.Image
		selector = map[string]string{sandboxID: s.SandboxID}
		vars = map[string]string{"PUID": "1000", "PGID": "1000", "TZ": "Asia/Shanghai", "SUBFOLDER": "/", "TITLE": s.Name}
		maps.Copy(vars, s.Env)
	}
	pod, e := sandboxPod(image, vars, domain.RuntimeEnvironmentConfig{
		CPURequest:    s.CPURequest,
		CPULimit:      s.CPULimit,
		MemoryRequest: s.MemoryRequest,
		MemoryLimit:   s.MemoryLimit,
	})
	if e != nil {
		return nil, false, e
	}
	pod.RestartPolicy = v1.RestartPolicyAlways
	main := &pod.Containers[0]
	switch {
	case known:
		main.SecurityContext.SeccompProfile = &v1.SeccompProfile{Type: v1.SeccompProfileTypeUnconfined}
		main.Ports = []v1.ContainerPort{
			{Name: "http", Protocol: v1.ProtocolTCP, ContainerPort: 3000},
			{Name: "https", Protocol: v1.ProtocolTCP, ContainerPort: 3001},
		}
		main.VolumeMounts = []v1.VolumeMount{{Name: "config", MountPath: "/config"}, {Name: "dshm", MountPath: "/dev/shm"}}
		shm := emptyDir("dshm")
		shm.EmptyDir.Medium = v1.StorageMediumMemory
		shm.EmptyDir.SizeLimit = ptr(resource.MustParse("1Gi"))
		pod.Volumes = []v1.Volume{emptyDir("config"), shm}
	case s.UseDefaultKeepalive:
		main.Command = []string{"/bin/sh", "-c", "trap : TERM INT; sleep infinity & wait"}
	default:
		main.Stdin = true
		main.TTY = true
	}
	tmpl := v1.PodTemplateSpec{ObjectMeta: meta.ObjectMeta{Labels: m.Labels, Annotations: m.Annotations}, Spec: pod}
	return &apps.StatefulSet{
		ObjectMeta: m,
		Spec: apps.StatefulSetSpec{
			ServiceName: m.Name,
			Replicas:    ptr(int32(1)),
			Selector:    &meta.LabelSelector{MatchLabels: selector},
			Template:    tmpl,
		},
	}, known, nil
}

func sandboxStatus(s *apps.StatefulSet, p *v1.Pod) domain.SandboxInstanceStatus {
	if s.DeletionTimestamp != nil {
		return domain.SandboxStatusTerminating
	}
	if p == nil || len(p.Status.ContainerStatuses) == 0 {
		return domain.SandboxStatusPending
	}
	status := domain.SandboxStatusRunning
	for _, c := range p.Status.ContainerStatuses {
		if c.Ready {
			continue
		}
		status = domain.SandboxStatusPending
		if w := c.State.Waiting; w != nil {
			switch w.Reason {
			case "CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "CreateContainerConfigError":
				return domain.SandboxStatusFailed
			}
		}
	}
	return status
}

func sandboxInstance(ctx context.Context, c *ClientBundle, env *domain.Environment, s *apps.StatefulSet) (*domain.SandboxInstance, error) {
	p, e := c.Kube.CoreV1().Pods(env.WorkNamespace).Get(ctx, s.Name+"-0", meta.GetOptions{})
	if e != nil && !apierrors.IsNotFound(e) {
		return nil, e
	}
	a := s.Annotations
	return &domain.SandboxInstance{
		ID:            s.Labels[sandboxID],
		Name:          a[sandboxName],
		Environment:   env.Name,
		Image:         a[sandboxImage],
		Status:        sandboxStatus(s, p),
		CreatedBy:     s.Labels[sandboxCreator],
		CreatedAt:     s.CreationTimestamp.Time,
		CPURequest:    a["oops.sandbox.cpu-request"],
		CPULimit:      a["oops.sandbox.cpu-limit"],
		MemoryRequest: a["oops.sandbox.memory-request"],
		MemoryLimit:   a["oops.sandbox.memory-limit"],
	}, nil
}

func (g *SandboxGateway) CreatePersistent(ctx context.Context, env *domain.Environment, s port.PersistentSandboxSpec) (*domain.SandboxInstance, error) {
	c, e := g.gateway.client(env)
	if e != nil {
		return nil, e
	}
	set, builtin, e := persistentSet(env.WorkNamespace, s)
	if e != nil {
		return nil, e
	}
	api := c.Kube.AppsV1().StatefulSets(env.WorkNamespace)
	created, e := api.Create(ctx, set, meta.CreateOptions{})
	if e != nil {
		return nil, bizerr.Wrap("Failed to create sandbox: "+e.Error(), e)
	}
	if builtin {
		if e = applyService(ctx, c, created, []v1.ServicePort{portSpec("http", 3000, 3000), portSpec("https", 3001, 3001)}); e != nil {
			return nil, errors.Join(e, ignoreMissing(api.Delete(ctx, created.Name, meta.DeleteOptions{})))
		}
	}
	return sandboxInstance(ctx, c, env, created)
}

func (g *SandboxGateway) ListPersistent(ctx context.Context, env *domain.Environment, user, image string) ([]domain.SandboxInstance, error) {
	c, e := g.gateway.client(env)
	if e != nil {
		return nil, e
	}
	selector := labels.Set(sandboxLabels("", "persistent", user, image)).String()
	list, e := c.Kube.AppsV1().StatefulSets(env.WorkNamespace).List(ctx, meta.ListOptions{LabelSelector: selector})
	if e != nil {
		return nil, e
	}
	out := make([]domain.SandboxInstance, 0, len(list.Items))
	for i := range list.Items {
		item, e := sandboxInstance(ctx, c, env, &list.Items[i])
		if e != nil {
			return nil, e
		}
		out = append(out, *item)
	}
	slices.SortFunc(out, func(a, b domain.SandboxInstance) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (g *SandboxGateway) FindPersistent(ctx context.Context, env *domain.Environment, id string) (*domain.SandboxInstance, error) {
	c, e := g.gateway.client(env)
	if e != nil {
		return nil, e
	}
	s, e := workload(ctx, c, env.WorkNamespace, sandboxPrefix+id)
	if e != nil || s == nil || s.Labels[sandboxKind] != "persistent" {
		return nil, e
	}
	return sandboxInstance(ctx, c, env, s)
}

func (g *SandboxGateway) DeletePersistent(ctx context.Context, env *domain.Environment, id string) error {
	return g.gateway.DeleteWorkload(ctx, env, env.WorkNamespace, sandboxPrefix+id)
}
