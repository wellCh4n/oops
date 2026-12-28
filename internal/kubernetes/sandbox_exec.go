package kubernetes

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	batch "k8s.io/api/batch/v1"
	"k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func sandboxJob(ns string, s port.SandboxJobSpec) (*batch.Job, error) {
	id := resourceID()
	m := metadata(ns, sandboxPrefix+id)
	m.Labels = sandboxLabels(id, "ephemeral", s.CreatedByUserID, "")
	pod, e := sandboxPod(s.Image, s.Env, domain.RuntimeEnvironmentConfig{
		CPURequest:    s.CPURequest,
		CPULimit:      s.CPULimit,
		MemoryRequest: s.MemoryRequest,
		MemoryLimit:   s.MemoryLimit,
	})
	if e != nil {
		return nil, e
	}
	pod.RestartPolicy = v1.RestartPolicyNever
	pod.Containers[0].Command = []string{"/bin/sh", "-c", escapeExpansion(s.Command)}
	return &batch.Job{
		ObjectMeta: m,
		Spec: batch.JobSpec{
			BackoffLimit:            ptr(int32(0)),
			ActiveDeadlineSeconds:   ptr(int64(s.TimeoutSeconds)),
			TTLSecondsAfterFinished: ptr(int32(s.TTLSecondsAfterFinished)),
			Template:                v1.PodTemplateSpec{ObjectMeta: meta.ObjectMeta{Labels: m.Labels}, Spec: pod},
		},
	}, nil
}

func sandboxState(p *v1.Pod) v1.ContainerState {
	for _, c := range p.Status.ContainerStatuses {
		if c.Name == "sandbox" || len(p.Status.ContainerStatuses) == 1 {
			return c.State
		}
	}
	return v1.ContainerState{}
}

func (g *SandboxGateway) runJob(ctx context.Context, env *domain.Environment, s port.SandboxJobSpec, emit func(string) error) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.TimeoutSeconds+30)*time.Second)
	defer cancel()
	c, e := g.gateway.direct(env)
	if e != nil {
		return -1, e
	}
	defer c.Close()
	ns := env.WorkNamespace
	job, e := sandboxJob(ns, s)
	if e != nil {
		return -1, e
	}
	if _, e = c.Kube.BatchV1().Jobs(ns).Create(ctx, job, meta.CreateOptions{}); e != nil {
		return -1, e
	}
	api := c.Kube.CoreV1().Pods(ns)
	var pod *v1.Pod
	for pod == nil {
		list, e := api.List(ctx, meta.ListOptions{LabelSelector: "job-name=" + job.Name})
		if e != nil {
			return -1, e
		}
		for i := range list.Items {
			p := &list.Items[i]
			state := sandboxState(p)
			if state.Running != nil || state.Terminated != nil {
				pod = p
				break
			}
			if terminal(p) {
				return -1, fmt.Errorf("Sandbox pod failed: %s", p.Status.Reason)
			}
		}
		if pod == nil {
			if e = waitFor(ctx, 500*time.Millisecond); e != nil {
				return -1, e
			}
		}
	}
	// A kubelet follow connection can stay open after termination. Allow
	// the tail to drain, then cancel that request even if no EOF arrived.
	logCtx, stopLogs := context.WithCancel(ctx)
	defer stopLogs()
	stream, e := api.GetLogs(pod.Name, &v1.PodLogOptions{Container: "sandbox", Follow: sandboxState(pod).Terminated == nil}).Stream(logCtx)
	if e != nil {
		return -1, e
	}
	defer stream.Close()
	finished := make(chan error, 1)
	go func() { finished <- readLines(stream, func(line string, _ bool) error { return emit(line) }) }()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		if t := sandboxState(pod).Terminated; t != nil {
			if finished != nil {
				select {
				case e = <-finished:
				case <-time.After(2 * time.Second):
					stopLogs()
					stream.Close()
					<-finished
				case <-ctx.Done():
					stopLogs()
					stream.Close()
					<-finished
					return -1, ctx.Err()
				}
			}
			return int(t.ExitCode), e
		}
		select {
		case <-ctx.Done():
			e = ctx.Err()
		case e = <-finished:
			finished = nil
		case <-tick.C:
			pod, e = api.Get(ctx, pod.Name, meta.GetOptions{})
		}
		if e != nil {
			stopLogs()
			stream.Close()
			if finished != nil {
				<-finished
			}
			return -1, e
		}
	}
}

func (g *SandboxGateway) Execute(ctx context.Context, env *domain.Environment, s port.SandboxJobSpec) (*port.SandboxExecutionResult, error) {
	var out strings.Builder
	code, e := g.runJob(ctx, env, s, func(line string) error { out.WriteString(line); out.WriteByte('\n'); return nil })
	if e != nil {
		return nil, fmt.Errorf("Sandbox execution failed: %w", e)
	}
	return &port.SandboxExecutionResult{ExitCode: code, Output: out.String()}, nil
}

func (g *SandboxGateway) Stream(ctx context.Context, env *domain.Environment, s port.SandboxJobSpec, sink port.EventStreamSink) error {
	code, e := g.runJob(ctx, env, s, func(line string) error { return sink.Send("log", "", line) })
	if e != nil {
		return e
	}
	// Let the HTTP adapter report errors before closing its SSE stream.
	if e = sink.Send("exit", "", strconv.Itoa(code)); e != nil {
		return e
	}
	return sink.Close()
}

func (g *SandboxGateway) exec(ctx context.Context, env *domain.Environment, id, command string, seconds int, out, stderr io.Writer) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	c, e := g.gateway.direct(env)
	if e != nil {
		return -1, e
	}
	defer c.Close()
	e = execPod(ctx, c, env.WorkNamespace, sandboxPrefix+id+"-0", "sandbox", []string{"/bin/sh", "-c", command}, remotecommand.StreamOptions{Stdout: out, Stderr: stderr})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return -1, bizerr.New("Sandbox exec timed out")
	}
	var status interface{ ExitStatus() int }
	if errors.As(e, &status) {
		return status.ExitStatus(), nil
	}
	if e != nil {
		return -1, bizerr.Wrap("Sandbox exec failed: "+e.Error(), e)
	}
	return 0, nil
}

func (g *SandboxGateway) ExecInstance(ctx context.Context, env *domain.Environment, id, command string, seconds int) (*port.SandboxExecutionResult, error) {
	var out, stderr bytes.Buffer
	code, e := g.exec(ctx, env, id, command, seconds, &out, &stderr)
	if e != nil {
		return nil, e
	}
	return &port.SandboxExecutionResult{ExitCode: code, Output: out.String() + stderr.String()}, nil
}

type lineWriter struct {
	buf  bytes.Buffer
	send func(string) error
}

func (w *lineWriter) flush() error {
	line := w.buf.String()
	w.buf.Reset()
	return w.send(strings.TrimSuffix(line, "\r"))
}

func (w *lineWriter) Write(data []byte) (int, error) {
	for i, b := range data {
		if b == '\n' {
			if e := w.flush(); e != nil {
				return i, e
			}
		} else {
			w.buf.WriteByte(b)
		}
	}
	return len(data), nil
}

func (g *SandboxGateway) StreamExecInstance(ctx context.Context, env *domain.Environment, id, command string, seconds int, sink port.EventStreamSink) error {
	var mu sync.Mutex
	send := func(line string) error { mu.Lock(); defer mu.Unlock(); return sink.Send("log", "", line) }
	out, stderr := &lineWriter{send: send}, &lineWriter{send: send}
	code, e := g.exec(ctx, env, id, command, seconds, out, stderr)
	if e != nil {
		return e
	}
	for _, w := range []*lineWriter{out, stderr} {
		if w.buf.Len() > 0 {
			if e = w.flush(); e != nil {
				return e
			}
		}
	}
	// Let the HTTP adapter report errors before closing its SSE stream.
	if e = sink.Send("exit", "", strconv.Itoa(code)); e != nil {
		return e
	}
	return sink.Close()
}
