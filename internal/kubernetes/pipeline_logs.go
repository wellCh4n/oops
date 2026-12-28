package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

const expiredLogs = "Logs expired: the build job has been cleaned up"

func steps(names []string, p *v1.Pod) port.PipelineStepsSnapshot {
	out := port.PipelineStepsSnapshot{Phase: "Pending", Steps: make([]port.PipelineStepStatus, 0, len(names))}
	states := map[string]v1.ContainerState{}
	if p != nil {
		if p.Status.Phase != "" {
			out.Phase = string(p.Status.Phase)
		}
		for _, c := range slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses) {
			states[c.Name] = c.State
		}
	}
	for _, name := range names {
		step := port.PipelineStepStatus{Name: name, State: "PENDING"}
		state := states[name]
		switch {
		case state.Terminated != nil:
			t := state.Terminated
			step.State = "SUCCEEDED"
			if t.ExitCode != 0 {
				step.State = "FAILED"
			}
			step.ExitCode = &t.ExitCode
			step.Reason = t.Reason
			step.StartedAt = timestamp(t.StartedAt.Time)
			step.FinishedAt = timestamp(t.FinishedAt.Time)
		case state.Running != nil:
			step.State = "RUNNING"
			step.StartedAt = timestamp(state.Running.StartedAt.Time)
		case state.Waiting != nil:
			step.Reason = state.Waiting.Reason
		}
		out.Steps = append(out.Steps, step)
	}
	return out
}

func (g *Gateway) buildSteps(ctx context.Context, p *domain.Pipeline, env *domain.Environment) ([]string, error) {
	job, e := g.job(ctx, env, p.JobName())
	if e != nil {
		return nil, e
	}
	if job == nil {
		if p.Finished() {
			return nil, errors.New(expiredLogs)
		}
		return nil, errors.New("Job not found")
	}
	spec := job.Spec.Template.Spec
	names := []string{}
	for _, c := range slices.Concat(spec.InitContainers, spec.Containers) {
		names = append(names, c.Name)
	}
	return names, nil
}

func (g *Gateway) watchBuild(ctx context.Context, p *domain.Pipeline, env *domain.Environment, visit func(*v1.Pod) (bool, error)) error {
	seen := false
	return g.watchPods(ctx, env, env.WorkNamespace, "job-name", p.JobName(), func(pods []*v1.Pod) (bool, error) {
		var newest *v1.Pod
		for _, pod := range pods {
			if newest == nil || pod.CreationTimestamp.After(newest.CreationTimestamp.Time) {
				newest = pod
			}
		}
		if newest == nil && seen {
			return true, nil
		}
		if newest == nil && p.Finished() {
			// A cache miss can race creation of a very short job.
			c, e := g.client(env)
			if e != nil {
				return false, e
			}
			list, e := c.Kube.CoreV1().Pods(env.WorkNamespace).List(ctx, meta.ListOptions{LabelSelector: "job-name=" + p.JobName()})
			if e != nil {
				return false, e
			}
			for i := range list.Items {
				pod := &list.Items[i]
				if newest == nil || pod.CreationTimestamp.After(newest.CreationTimestamp.Time) {
					newest = pod
				}
			}
			if newest == nil {
				if p.Status == domain.PipelineStatusStopped {
					return false, errors.New("Logs unavailable: the build pod has been removed")
				}
				return false, errors.New(expiredLogs)
			}
		}
		seen = newest != nil
		return visit(newest)
	})
}

func (g *Gateway) WatchSteps(ctx context.Context, p *domain.Pipeline, env *domain.Environment, sink port.EventStreamSink) (io.Closer, error) {
	return runStream(ctx, sink, true, func(ctx context.Context) error {
		names, e := g.buildSteps(ctx, p, env)
		if e != nil {
			return e
		}
		sent := false
		return g.watchBuild(ctx, p, env, func(pod *v1.Pod) (bool, error) {
			if !sent {
				if e := sink.Send("steps", "", jsonString(names)); e != nil {
					return false, e
				}
				sent = true
			}
			snap := steps(names, pod)
			return snap.Finished(), sink.Send("status", "", jsonString(snap))
		})
	}), nil
}

func waitFor(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func (g *Gateway) StreamContainerLog(ctx context.Context, p *domain.Pipeline, env *domain.Environment, container, id string, sink port.EventStreamSink) (io.Closer, error) {
	return runStream(ctx, sink, true, func(ctx context.Context) error {
		names, e := g.buildSteps(ctx, p, env)
		if e != nil {
			return e
		}
		if !slices.Contains(names, container) {
			return fmt.Errorf("Unknown build step: %s", container)
		}
		name := ""
		e = g.watchBuild(ctx, p, env, func(pod *v1.Pod) (bool, error) {
			if pod == nil {
				return false, nil
			}
			if steps([]string{container}, pod).Steps[0].State != "PENDING" {
				name = pod.Name
				return true, nil
			}
			return terminal(pod), nil
		})
		if e != nil || name == "" {
			return e
		}
		c, e := g.direct(env)
		if e != nil {
			return e
		}
		defer c.Close()
		api := c.Kube.CoreV1().Pods(env.WorkNamespace)
		since, _ := time.Parse(time.RFC3339Nano, id)
		for attempt := 0; attempt <= 10; attempt++ {
			r, err := api.GetLogs(name, logOptions(container, since, true)).Stream(ctx)
			if err == nil {
				var last string
				last, err = streamLines(r, since, sink)
				r.Close()
				if last != "" {
					since, _ = time.Parse(time.RFC3339Nano, last)
				}
			}
			if err == nil || ctx.Err() != nil || !sink.IsOpen() || attempt == 10 {
				return err
			}
			if _, check := api.Get(ctx, name, meta.GetOptions{}); apierrors.IsNotFound(check) {
				return nil
			}
			if e = waitFor(ctx, time.Duration(attempt+1)*2*time.Second); e != nil {
				return e
			}
		}
		return nil
	}), nil
}
