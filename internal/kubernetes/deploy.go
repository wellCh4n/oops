package kubernetes

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	apps "k8s.io/api/apps/v1"
	"k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/wellch4n/oops/internal/domain"
)

func probe(p domain.Probe, portNumber int32) *v1.Probe {
	if !p.ProbeEnabled() {
		return nil
	}
	return &v1.Probe{
		ProbeHandler:        v1.ProbeHandler{HTTPGet: &v1.HTTPGetAction{Path: p.NormalizedPath(), Port: intstr.FromInt32(portNumber)}},
		InitialDelaySeconds: int32(p.EffectiveInitialDelaySeconds()),
		PeriodSeconds:       int32(p.EffectivePeriodSeconds()),
		TimeoutSeconds:      int32(p.EffectiveTimeoutSeconds()),
		FailureThreshold:    int32(p.EffectiveFailureThreshold()),
	}
}

func partition(state *domain.RolloutState) int32 {
	if state.IsCanaryStep() {
		return int32(state.TotalReplicas - state.TargetReplicas)
	}
	return 0
}

func setPartition(s *apps.StatefulSet, n int32) {
	s.Spec.UpdateStrategy = apps.StatefulSetUpdateStrategy{
		Type:          apps.RollingUpdateStatefulSetStrategyType,
		RollingUpdate: &apps.RollingUpdateStatefulSetStrategy{Partition: &n},
	}
}

func getPartition(s *apps.StatefulSet) int32 {
	if rolling := s.Spec.UpdateStrategy.RollingUpdate; rolling != nil {
		return value(rolling.Partition)
	}
	return 0
}

func annotateRollout(s *apps.StatefulSet, id string) {
	if s.Annotations == nil {
		s.Annotations = map[string]string{}
	}
	s.Annotations[rolloutStarted] = time.Now().UTC().Format(time.RFC3339Nano)
	if id != "" {
		s.Annotations[pipelineLabel] = id
	}
}

func copyPullSecret(ctx context.Context, c *ClientBundle, from, to string) error {
	if from == to || from == "" {
		return nil
	}
	sec, e := c.Kube.CoreV1().Secrets(from).Get(ctx, "dockerhub", meta.GetOptions{})
	if e != nil {
		return ignoreMissing(e)
	}
	_, e = save(ctx, c.Kube.CoreV1().Secrets(to), &v1.Secret{ObjectMeta: metadata(to, "dockerhub"), Type: sec.Type, Data: sec.Data})
	return e
}

func portSpec(name string, port, target int32) v1.ServicePort {
	return v1.ServicePort{Name: name, Port: port, Protocol: v1.ProtocolTCP, TargetPort: intstr.FromInt32(target)}
}

func applyService(ctx context.Context, c *ClientBundle, s *apps.StatefulSet, ports []v1.ServicePort) error {
	m := metadata(s.Namespace, s.Name)
	m.Labels = s.Labels
	m.OwnerReferences = owner(s)
	_, e := save(ctx, c.Kube.CoreV1().Services(s.Namespace), &v1.Service{
		ObjectMeta: m,
		Spec:       v1.ServiceSpec{Type: v1.ServiceTypeClusterIP, Selector: s.Spec.Selector.MatchLabels, Ports: ports},
	})
	return e
}

func (g *Gateway) Deploy(
	ctx context.Context, p *domain.Pipeline, app *domain.Application, env *domain.Environment,
	spec *domain.RuntimeEnvironmentConfig, hc *domain.HealthCheck, svc *domain.ApplicationServiceConfig,
	expert *domain.ExpertEnvironmentConfig, state *domain.RolloutState, domains []*domain.Domain,
) error {
	c, e := g.direct(env)
	if e != nil {
		return e
	}
	defer c.Close()
	ns, name := app.Namespace, app.Name
	if e = ensureNamespace(ctx, c, ns); e != nil {
		return e
	}
	if e = copyPullSecret(ctx, c, env.WorkNamespace, ns); e != nil {
		return e
	}
	resources, e := mergeResources(v1.ResourceRequirements{}, value(spec))
	if e != nil {
		return e
	}
	main := v1.Container{Name: name, Image: p.Artifact, ImagePullPolicy: v1.PullIfNotPresent, Resources: resources}
	portNumber := int32(value(value(svc).Port))
	var ports []v1.ServicePort
	if portNumber > 0 {
		main.Ports = []v1.ContainerPort{{Name: "http", ContainerPort: portNumber}}
		main.LivenessProbe = probe(hc.LivenessOrDefault(), portNumber)
		main.ReadinessProbe = probe(hc.ReadinessOrDefault(), portNumber)
		ports = append(ports, portSpec("web", 80, portNumber))
	}
	for _, n := range svc.DistinctInternalPorts() {
		if n == 80 {
			continue
		}
		key := "tcp-" + strconv.Itoa(n)
		if int32(n) != portNumber {
			main.Ports = append(main.Ports, v1.ContainerPort{Name: key, ContainerPort: int32(n)})
		}
		ports = append(ports, portSpec(key, int32(n), int32(n)))
	}
	pod := v1.PodSpec{
		EnableServiceLinks: ptr(false),
		Containers:         []v1.Container{main},
		ImagePullSecrets:   []v1.LocalObjectReference{{Name: "dockerhub"}},
	}
	if expert != nil {
		if e = applyExpert(ctx, c, &pod, *expert); e != nil {
			return e
		}
	}
	if e = injectConfig(ctx, c, ns, name, &pod); e != nil {
		return e
	}
	m := metadata(ns, name)
	m.Labels = appLabels(name)
	s := &apps.StatefulSet{
		TypeMeta:   meta.TypeMeta{Kind: "StatefulSet", APIVersion: "apps/v1"},
		ObjectMeta: m,
		Spec: apps.StatefulSetSpec{
			ServiceName: name,
			Replicas:    ptr(int32(value(value(spec).Replicas))),
			Selector:    &meta.LabelSelector{MatchLabels: m.Labels},
			Template:    v1.PodTemplateSpec{ObjectMeta: meta.ObjectMeta{Labels: m.Labels}, Spec: pod},
		},
	}
	annotateRollout(s, p.ID)
	setPartition(s, partition(state))
	// Server-side apply preserves fields managed by other controllers.
	data, e := json.Marshal(s)
	if e != nil {
		return e
	}
	s, e = c.Kube.AppsV1().StatefulSets(ns).Patch(ctx, name, types.ApplyPatchType, data, meta.PatchOptions{FieldManager: "oops", Force: ptr(true)})
	if e != nil {
		return e
	}
	unstick(ctx, c, ns, name, partition(state))
	if portNumber > 0 {
		if e = applyService(ctx, c, s, ports); e != nil {
			return e
		}
	}
	return g.applyRoutes(ctx, c, s, svc.EnvironmentConfigsFor(env.Name), domains)
}

func ordinal(name string) int {
	i := strings.LastIndexByte(name, '-')
	if i < 0 {
		return -1
	}
	n, e := strconv.Atoi(name[i+1:])
	if e != nil {
		return -1
	}
	return n
}

func ready(p *v1.Pod) bool {
	return p.Status.Phase == v1.PodRunning && slices.ContainsFunc(p.Status.Conditions, func(cond v1.PodCondition) bool { return cond.Type == v1.PodReady && cond.Status == v1.ConditionTrue })
}

func unstick(ctx context.Context, c *ClientBundle, ns, name string, minOrdinal int32) {
	api := c.Kube.CoreV1().Pods(ns)
	list, e := api.List(ctx, appOptions(name))
	if e != nil {
		slog.Warn("Cannot list rollout pods", "namespace", ns, "app", name, "error", e)
		return
	}
	for i := range list.Items {
		p := &list.Items[i]
		n := ordinal(p.Name)
		if p.DeletionTimestamp != nil || ready(p) || n >= 0 && n < int(minOrdinal) {
			continue
		}
		opts := meta.DeleteOptions{}
		if p.UID != "" {
			opts.Preconditions = &meta.Preconditions{UID: &p.UID}
		}
		if err := ignoreMissing(api.Delete(ctx, p.Name, opts)); err != nil {
			slog.Warn("Cannot delete rollout-blocking pod", "namespace", ns, "app", name, "pod", p.Name, "error", err)
		} else {
			slog.Info("Deleted rollout-blocking unready pod", "namespace", ns, "app", name, "pod", p.Name, "minOrdinal", minOrdinal)
		}
	}
}
