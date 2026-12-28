package kubernetes

import (
	"context"
	"fmt"
	"slices"
	"strings"

	batch "k8s.io/api/batch/v1"
	"k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func (g *Gateway) Submit(ctx context.Context, p *domain.Pipeline, app *domain.Application, b *domain.ApplicationBuildConfig, env *domain.Environment) (*port.PipelineBuildSubmission, error) {
	job, artifact, e := g.buildJob(ctx, p, app, b, env)
	if e != nil {
		return nil, e
	}
	c, e := g.direct(env)
	if e != nil {
		return nil, e
	}
	defer c.Close()
	_, e = c.Kube.BatchV1().Jobs(env.WorkNamespace).Create(ctx, job, meta.CreateOptions{})
	if e != nil {
		return nil, fmt.Errorf("Failed to create pipeline job %s: %w", job.Name, e)
	}
	return &port.PipelineBuildSubmission{PipelineID: p.ID, Artifact: artifact}, nil
}

func jobStatus(j *batch.Job) port.PipelineJobStatus {
	if j == nil {
		return port.PipelineJobStatusUnknown
	}
	if j.Status.Succeeded > 0 {
		return port.PipelineJobStatusSucceeded
	}
	if j.Status.Failed > 0 {
		return port.PipelineJobStatusFailed
	}
	for _, cond := range j.Status.Conditions {
		if cond.Status != v1.ConditionTrue {
			continue
		}
		switch cond.Type {
		case batch.JobComplete:
			return port.PipelineJobStatusSucceeded
		case batch.JobFailed:
			return port.PipelineJobStatusFailed
		}
	}
	return port.PipelineJobStatusRunning
}

func (g *Gateway) job(ctx context.Context, env *domain.Environment, name string) (*batch.Job, error) {
	if b := g.Informers.bundle(env); b != nil {
		if j, ok := cached[*batch.Job](b.jobs, env.WorkNamespace, name); ok && j != nil {
			return j, nil
		}
	}
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	j, e := c.Kube.BatchV1().Jobs(env.WorkNamespace).Get(ctx, name, meta.GetOptions{})
	if e != nil {
		return nil, ignoreMissing(e)
	}
	return j, nil
}

func (g *Gateway) GetStatus(ctx context.Context, env *domain.Environment, name string) (port.PipelineJobStatus, error) {
	j, e := g.job(ctx, env, name)
	return jobStatus(j), e
}

func (g *Gateway) GetStatuses(ctx context.Context, env *domain.Environment, ids []string) (map[string]port.PipelineJobStatus, error) {
	out := map[string]port.PipelineJobStatus{}
	if len(ids) == 0 {
		return out, nil
	}
	b := g.Informers.bundle(env)
	var missing []string
	for _, id := range ids {
		if b != nil && b.jobs.live() {
			found, _ := b.jobs.GetIndexer().ByIndex(pipelineLabel, id)
			if len(found) > 0 {
				out[id] = jobStatus(found[0].(*batch.Job))
				continue
			}
		}
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return out, nil
	}
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	jobs, e := c.Kube.BatchV1().Jobs(env.WorkNamespace).List(ctx, meta.ListOptions{LabelSelector: pipelineLabel + " in (" + strings.Join(missing, ",") + ")"})
	if e != nil {
		return nil, e
	}
	for i := range jobs.Items {
		j := &jobs.Items[i]
		if id := j.Labels[pipelineLabel]; id != "" {
			out[id] = jobStatus(j)
		}
	}
	return out, nil
}

func terminal(p *v1.Pod) bool {
	return p.Status.Phase == v1.PodSucceeded || p.Status.Phase == v1.PodFailed
}

func (g *Gateway) Stop(ctx context.Context, env *domain.Environment, name string) error {
	c, e := g.client(env)
	if e != nil {
		return e
	}
	jobs := c.Kube.BatchV1().Jobs(env.WorkNamespace)
	j, e := jobs.Get(ctx, name, meta.GetOptions{})
	if e != nil {
		return ignoreMissing(e)
	}
	if jobStatus(j) != port.PipelineJobStatusRunning || value(j.Spec.Suspend) {
		return nil
	}
	pods := c.Kube.CoreV1().Pods(env.WorkNamespace)
	list, e := pods.List(ctx, meta.ListOptions{LabelSelector: "job-name=" + name})
	if e != nil {
		return e
	}
	// A scheduled pod with no retries can time out in place, preserving
	// its container logs. Suspending the Job would remove the pod.
	active := slices.DeleteFunc(list.Items, func(p v1.Pod) bool { return terminal(&p) })
	suspend := len(list.Items) == 0
	for _, p := range active {
		if j.Spec.BackoffLimit == nil || *j.Spec.BackoffLimit != 0 || p.Name == "" || p.Status.StartTime == nil && p.Spec.NodeName == "" {
			suspend = true
			break
		}
	}
	if !suspend {
		for _, p := range active {
			if d := p.Spec.ActiveDeadlineSeconds; d != nil && *d <= 1 {
				continue
			}
			_, e = pods.Patch(ctx, p.Name, types.MergePatchType, []byte(`{"spec":{"activeDeadlineSeconds":1}}`), meta.PatchOptions{})
			if ignoreMissing(e) != nil {
				suspend = true
				break
			}
		}
	}
	if !suspend {
		return nil
	}
	_, e = jobs.Patch(ctx, name, types.MergePatchType, []byte(`{"spec":{"suspend":true}}`), meta.PatchOptions{})
	return ignoreMissing(e)
}
