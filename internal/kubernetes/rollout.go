package kubernetes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	apps "k8s.io/api/apps/v1"
	"k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func canaryReady(pods []*v1.Pod, count int, r *domain.RolloutState, revision string) bool {
	if count <= 0 || revision == "" || len(pods) < count {
		return false
	}
	seen := map[int]bool{}
	for _, p := range pods {
		if p.DeletionTimestamp != nil {
			return false
		}
		n := ordinal(p.Name)
		if n < 0 || n >= count {
			continue
		}
		if !ready(p) {
			return false
		}
		actual := p.Labels[revisionLabel]
		if n >= int(partition(r)) {
			if actual != revision {
				return false
			}
		} else if r.PreviousRevision != "" {
			if actual != r.PreviousRevision {
				return false
			}
		} else if actual == revision {
			return false
		}
		seen[n] = true
	}
	return len(seen) == count
}

func fatalReason(pods []*v1.Pod, revision string) string {
	for _, p := range pods {
		if p.DeletionTimestamp != nil || revision != "" && p.Labels[revisionLabel] != revision {
			continue
		}
		for _, c := range p.Status.ContainerStatuses {
			if w := c.State.Waiting; w != nil {
				switch w.Reason {
				case "ImagePullBackOff", "ErrImagePull", "CrashLoopBackOff":
					return w.Reason + " (" + p.Name + ")"
				}
			}
		}
	}
	return ""
}

func oldestUnready(pods []*v1.Pod) *time.Time {
	var oldest *time.Time
	for _, p := range pods {
		var t time.Time
		if len(p.Status.Conditions) == 0 {
			t = p.CreationTimestamp.Time
		}
		for _, cond := range p.Status.Conditions {
			if cond.Type == v1.PodReady && cond.Status != v1.ConditionTrue {
				t = cond.LastTransitionTime.Time
				if t.IsZero() {
					t = p.CreationTimestamp.Time
				}
				break
			}
		}
		if !t.IsZero() && (oldest == nil || t.Before(*oldest)) {
			oldest = &t
		}
	}
	return oldest
}

func (g *Gateway) GetDeploymentHealth(ctx context.Context, env *domain.Environment, ns, name, id string, r *domain.RolloutState) (*port.DeploymentHealth, error) {
	var s *apps.StatefulSet
	if id != "" && !r.IsAborting() {
		if b := g.Informers.bundle(env); b != nil {
			candidate, ok := cached[*apps.StatefulSet](b.sets, ns, name)
			if ok && candidate != nil && candidate.Annotations[pipelineLabel] == id && (r == nil || getPartition(candidate) == partition(r)) {
				s = candidate
			}
		}
	}
	fromCache := s != nil
	if !fromCache {
		c, e := g.client(env)
		if e != nil {
			return nil, e
		}
		s, e = workload(ctx, c, ns, name)
		if e != nil {
			return nil, e
		}
	}
	h := &port.DeploymentHealth{WorkloadMissing: s == nil, Progress: domain.RolloutProgressInProgress}
	if s == nil {
		return h, nil
	}
	status := s.Status
	h.DesiredReplicas = s.Spec.Replicas
	h.ReadyReplicas = &status.ReadyReplicas
	desired := value(s.Spec.Replicas)
	observed := status.ObservedGeneration >= s.Generation
	current, update := status.CurrentRevision, status.UpdateRevision
	if observed && status.UpdatedReplicas == desired && status.ReadyReplicas == desired {
		switch {
		case r == nil || r.IsFullRollout():
			h.Progress = domain.RolloutProgressConverged
		case r.IsAborting():
			restored := r.PreviousRevision != "" && current == r.PreviousRevision && update == current
			image := r.PreviousArtifact != "" && r.PreviousArtifact == containerImage(s) && (update == "" || update == current)
			if getPartition(s) == 0 && (restored || image) {
				h.Progress = domain.RolloutProgressConverged
			}
		case desired > 0 && current != "" && current == update:
			h.Progress = domain.RolloutProgressNoChange
		}
		if h.RolloutComplete() {
			return h, nil
		}
	}
	if t, e := time.Parse(time.RFC3339Nano, s.Annotations[rolloutStarted]); e == nil {
		h.NotReadySince = &t
	}
	if !observed && h.NotReadySince != nil {
		return h, nil
	}
	pods, usedCache, e := g.pods(ctx, env, ns, name, fromCache)
	if e != nil {
		return nil, e
	}
	if observed {
		// Confirm decisive pod observations live. Pod and StatefulSet watches
		// are independent and can temporarily disagree even within one server.
		for {
			reason := fatalReason(pods, update)
			step := r.IsCanaryStep() && reason == "" && canaryReady(pods, int(desired), r, update)
			if !usedCache || reason == "" && !step {
				h.FailureReason = reason
				if step {
					h.Progress = domain.RolloutProgressStepConverged
				}
				break
			}
			pods, usedCache, e = g.pods(ctx, env, ns, name, false)
			if e != nil {
				return nil, e
			}
		}
	}
	if h.NotReadySince == nil {
		h.NotReadySince = oldestUnready(pods)
	}
	return h, nil
}

func baselineTemplate(ctx context.Context, c *ClientBundle, s *apps.StatefulSet, revision string) (*v1.PodTemplateSpec, error) {
	if revision == "" {
		return nil, nil
	}
	rev, e := c.Kube.AppsV1().ControllerRevisions(s.Namespace).Get(ctx, revision, meta.GetOptions{})
	if e != nil {
		return nil, ignoreMissing(e)
	}
	if len(rev.OwnerReferences) > 0 && !slices.ContainsFunc(rev.OwnerReferences, func(ref meta.OwnerReference) bool {
		return ref.Kind == "StatefulSet" && (s.UID != "" && ref.UID == s.UID || s.UID == "" && ref.Name == s.Name)
	}) {
		return nil, nil
	}
	// Decoding into a typed pod template discards the strategic merge
	// directive ($patch) stored in ControllerRevision data.
	var data struct {
		Spec struct{ Template *v1.PodTemplateSpec }
	}
	if len(rev.Data.Raw) == 0 {
		return nil, nil
	}
	if e = json.Unmarshal(rev.Data.Raw, &data); e != nil {
		return nil, e
	}
	return data.Spec.Template, nil
}

func (g *Gateway) ApplyRolloutStep(ctx context.Context, env *domain.Environment, ns, name, id string, next *domain.RolloutState) error {
	if next == nil {
		return errors.New("Rollout state is required")
	}
	c, e := g.client(env)
	if e != nil {
		return e
	}
	n := partition(next)
	e = editWorkload(ctx, c, ns, name, true, func(s *apps.StatefulSet) error {
		annotateRollout(s, id)
		setPartition(s, n)
		if !next.IsAborting() {
			return nil
		}
		template, err := baselineTemplate(ctx, c, s, next.PreviousRevision)
		if err != nil {
			return err
		}
		if template != nil {
			s.Spec.Template = *template
			return nil
		}
		if next.PreviousArtifact == "" {
			return errors.New("Baseline revision and previous image are not available for abort")
		}
		main := applicationContainer(s)
		if main == nil {
			return fmt.Errorf("Application container not found in StatefulSet: %s", name)
		}
		main.Image = next.PreviousArtifact
		return nil
	})
	if e == nil {
		unstick(ctx, c, ns, name, n)
	}
	return e
}
