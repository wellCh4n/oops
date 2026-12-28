package kubernetes

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"time"

	apps "k8s.io/api/apps/v1"
	"k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func workload(ctx context.Context, c *ClientBundle, ns, name string) (*apps.StatefulSet, error) {
	s, e := c.Kube.AppsV1().StatefulSets(ns).Get(ctx, name, meta.GetOptions{})
	if e != nil {
		return nil, ignoreMissing(e)
	}
	return s, nil
}

func editWorkload(ctx context.Context, c *ClientBundle, ns, name string, required bool, edit func(*apps.StatefulSet) error) error {
	api := c.Kube.AppsV1().StatefulSets(ns)
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		s, e := api.Get(ctx, name, meta.GetOptions{})
		if e != nil {
			if !required {
				return ignoreMissing(e)
			}
			return e
		}
		if e = edit(s); e != nil {
			return e
		}
		_, e = api.Update(ctx, s, meta.UpdateOptions{})
		return e
	})
}

func (g *Gateway) DeleteWorkload(ctx context.Context, env *domain.Environment, ns, name string) error {
	c, e := g.client(env)
	if e != nil {
		return e
	}
	return ignoreMissing(c.Kube.AppsV1().StatefulSets(ns).Delete(ctx, name, meta.DeleteOptions{}))
}

func (g *Gateway) RestartPod(ctx context.Context, env *domain.Environment, ns, name string) error {
	c, e := g.client(env)
	if e != nil {
		return e
	}
	return ignoreMissing(c.Kube.CoreV1().Pods(ns).Delete(ctx, name, meta.DeleteOptions{}))
}

func (g *Gateway) RolloutRestart(ctx context.Context, env *domain.Environment, ns, name string) error {
	c, e := g.client(env)
	if e != nil {
		return e
	}
	restarted := false
	e = editWorkload(ctx, c, ns, name, false, func(s *apps.StatefulSet) error {
		setPartition(s, 0)
		t := &s.Spec.Template
		if t.Annotations == nil {
			t.Annotations = map[string]string{}
		}
		t.Annotations["kubectl.kubernetes.io/restartedAt"] = time.Now().UTC().Truncate(time.Minute).Format(time.RFC3339)
		restarted = true
		return nil
	})
	if e == nil && restarted {
		unstick(ctx, c, ns, name, 0)
	}
	return e
}

func (g *Gateway) ApplyRuntimeSpec(ctx context.Context, env *domain.Environment, ns, name string, spec *domain.RuntimeEnvironmentConfig) error {
	if spec == nil {
		return nil
	}
	c, e := g.client(env)
	if e != nil {
		return e
	}
	changed := false
	e = editWorkload(ctx, c, ns, name, false, func(s *apps.StatefulSet) error {
		changed = false
		setPartition(s, 0)
		if spec.Replicas != nil {
			s.Spec.Replicas = ptr(int32(*spec.Replicas))
		}
		if main := applicationContainer(s); main != nil {
			before := RuntimeSpecFromStatefulSet(env.Name, s)
			r, err := mergeResources(main.Resources, *spec)
			if err != nil {
				return err
			}
			main.Resources = r
			changed = !reflect.DeepEqual(before, RuntimeSpecFromStatefulSet(env.Name, s))
		}
		return nil
	})
	if e == nil && changed {
		unstick(ctx, c, ns, name, 0)
	}
	return e
}

func (g *Gateway) FindInternalServiceDomain(ctx context.Context, env *domain.Environment, ns, name string) (string, error) {
	c, e := g.client(env)
	if e != nil {
		return "", e
	}
	list, e := c.Kube.CoreV1().Services(ns).List(ctx, meta.ListOptions{LabelSelector: appLabel + "=" + name})
	if e != nil || len(list.Items) == 0 {
		return "", e
	}
	return list.Items[0].Name + "." + ns + ".svc.cluster.local", nil
}

func (g *Gateway) FindCurrentImage(ctx context.Context, env *domain.Environment, ns, name string) (string, error) {
	if b := g.Informers.bundle(env); b != nil {
		if s, ok := cached[*apps.StatefulSet](b.sets, ns, name); ok {
			return containerImage(s), nil
		}
	}
	return g.SnapshotDeployedImage(ctx, env, ns, name)
}

func (g *Gateway) SnapshotDeployedImage(ctx context.Context, env *domain.Environment, ns, name string) (string, error) {
	c, e := g.client(env)
	if e != nil {
		return "", e
	}
	s, e := workload(ctx, c, ns, name)
	return containerImage(s), e
}

func (g *Gateway) GetWorkloadBaseline(ctx context.Context, env *domain.Environment, ns, name string) (*domain.WorkloadBaseline, error) {
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	s, e := workload(ctx, c, ns, name)
	if e != nil || s == nil {
		return nil, e
	}
	return &domain.WorkloadBaseline{
		SpecReplicas:    int(value(s.Spec.Replicas)),
		ReadyReplicas:   int(s.Status.ReadyReplicas),
		CurrentRevision: s.Status.CurrentRevision,
		UpdateRevision:  s.Status.UpdateRevision,
		CurrentArtifact: containerImage(s),
	}, nil
}

func (g *Gateway) pods(ctx context.Context, env *domain.Environment, ns, name string, useCache bool) ([]*v1.Pod, bool, error) {
	if useCache {
		if b := g.Informers.bundle(env); b != nil && b.pods.live() {
			return b.appPods(ns, name), true, nil
		}
	}
	c, e := g.client(env)
	if e != nil {
		return nil, false, e
	}
	list, e := c.Kube.CoreV1().Pods(ns).List(ctx, appOptions(name))
	if e != nil {
		return nil, false, e
	}
	pods := make([]*v1.Pod, len(list.Items))
	for i := range list.Items {
		pods[i] = &list.Items[i]
	}
	return pods, false, nil
}

func timestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func podViews(pods []*v1.Pod) []port.ApplicationPodStatusView {
	out := make([]port.ApplicationPodStatusView, 0, len(pods))
	for _, p := range pods {
		v := port.ApplicationPodStatusView{
			Name:       p.Name,
			Namespace:  p.Namespace,
			Status:     string(p.Status.Phase),
			PodIP:      p.Status.PodIP,
			NodeName:   p.Spec.NodeName,
			Revision:   p.Labels[revisionLabel],
			Containers: []port.ContainerStatus{},
		}
		for _, c := range p.Status.ContainerStatuses {
			item := port.ContainerStatus{Name: c.Name, Image: c.Image, Ready: &c.Ready, RestartCount: &c.RestartCount}
			switch {
			case c.State.Running != nil:
				item.StartedAt = timestamp(c.State.Running.StartedAt.Time)
			case c.State.Waiting != nil:
				item.Reason = c.State.Waiting.Reason
			case c.State.Terminated != nil:
				item.Reason = c.State.Terminated.Reason
			}
			v.Containers = append(v.Containers, item)
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b port.ApplicationPodStatusView) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (g *Gateway) GetPodStatuses(ctx context.Context, env *domain.Environment, ns, name string) ([]port.ApplicationPodStatusView, error) {
	pods, _, e := g.pods(ctx, env, ns, name, true)
	return podViews(pods), e
}

func (g *Gateway) GetEvents(ctx context.Context, env *domain.Environment, ns, name string, since *time.Time, limit int) ([]port.ApplicationEventView, error) {
	pods, _, e := g.pods(ctx, env, ns, name, true)
	if e != nil {
		return nil, e
	}
	names := map[string]bool{}
	for _, p := range pods {
		names[p.Name] = true
	}
	match := func(ref v1.ObjectReference) bool {
		switch ref.Kind {
		case "Pod":
			return names[ref.Name] || strings.HasPrefix(ref.Name, name+"-")
		case "StatefulSet", "Service", "ConfigMap":
			return ref.Name == name
		case "IngressRoute":
			return ref.Name == name || strings.HasPrefix(ref.Name, name+"-")
		}
		return false
	}
	events, e := g.events(ctx, env, ns)
	if e != nil {
		return nil, e
	}
	out := []port.ApplicationEventView{}
	for _, ev := range events {
		if !match(ev.Regarding) && !match(value(ev.Related)) {
			continue
		}
		t := ev.EventTime.Time
		count := max(ev.DeprecatedCount, 1)
		if ev.Series != nil {
			count = ev.Series.Count
			if !ev.Series.LastObservedTime.IsZero() {
				t = ev.Series.LastObservedTime.Time
			}
		}
		if t.IsZero() {
			t = ev.DeprecatedLastTimestamp.Time
		}
		if t.IsZero() {
			t = ev.CreationTimestamp.Time
		}
		if t.IsZero() || since != nil && t.Before(*since) {
			continue
		}
		out = append(out, port.ApplicationEventView{
			Time:         &t,
			Type:         ev.Type,
			Reason:       ev.Reason,
			Message:      ev.Note,
			ResourceKind: ev.Regarding.Kind,
			ResourceName: ev.Regarding.Name,
			Count:        &count,
		})
	}
	slices.SortFunc(out, func(a, b port.ApplicationEventView) int { return b.Time.Compare(*a.Time) })
	return out[:min(len(out), max(0, limit))], nil
}
