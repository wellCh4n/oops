package kubernetes

import (
	"bytes"
	"context"
	"io"
	"net/http"

	"k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/streaming/pkg/httpstream"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func executor(c *ClientBundle, ns, pod, container string, command []string, opts remotecommand.StreamOptions) (remotecommand.Executor, error) {
	req := c.Kube.CoreV1().RESTClient().Post().Namespace(ns).Resource("pods").Name(pod).SubResource("exec").
		VersionedParams(&v1.PodExecOptions{
			Container: container,
			Command:   command,
			Stdin:     opts.Stdin != nil,
			Stdout:    opts.Stdout != nil,
			Stderr:    opts.Stderr != nil,
			TTY:       opts.Tty,
		}, scheme.ParameterCodec)
	spdy, e := remotecommand.NewSPDYExecutor(c.Config, http.MethodPost, req.URL())
	if e != nil {
		return nil, e
	}
	ws, e := remotecommand.NewWebSocketExecutor(c.Config, http.MethodGet, req.URL().String())
	if e != nil {
		return spdy, nil
	}
	// Only retry a failed upgrade. Replaying a command after a remote
	// exit status could execute a mutation twice.
	return remotecommand.NewFallbackExecutor(ws, spdy, func(err error) bool { return httpstream.IsUpgradeFailure(err) || httpstream.IsHTTPSProxyError(err) })
}

func execPod(ctx context.Context, c *ClientBundle, ns, pod, container string, command []string, opts remotecommand.StreamOptions) error {
	ex, e := executor(c, ns, pod, container, command, opts)
	if e != nil {
		return e
	}
	return ex.StreamWithContext(ctx, opts)
}

type terminalSession struct {
	ctx    context.Context
	cancel context.CancelFunc
	in     *io.PipeWriter
	sizes  chan remotecommand.TerminalSize
}

func (s *terminalSession) Write(data []byte) error { _, e := s.in.Write(data); return e }

func (s *terminalSession) Close() error { s.cancel(); return s.in.Close() }

func (s *terminalSession) Resize(cols, rows uint16) error {
	next := remotecommand.TerminalSize{Width: cols, Height: rows}
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case s.sizes <- next:
			return nil
		default:
		}
		select {
		case <-s.sizes:
		default:
		}
	}
}

func (s *terminalSession) Next() *remotecommand.TerminalSize {
	select {
	case <-s.ctx.Done():
		return nil
	case size := <-s.sizes:
		return &size
	}
}

type terminalWriter struct{ sink port.StreamSink }

func (w terminalWriter) Write(p []byte) (int, error) {
	if !w.sink.IsOpen() {
		return 0, io.ErrClosedPipe
	}
	if e := w.sink.SendBinary(bytes.Clone(p)); e != nil {
		return 0, e
	}
	return len(p), nil
}

func (g *Gateway) Open(ctx context.Context, env *domain.Environment, ns, pod, container string, sink port.StreamSink) (port.TerminalSession, error) {
	c, e := g.direct(env)
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithCancel(ctx)
	r, w := io.Pipe()
	s := &terminalSession{ctx: ctx, cancel: cancel, in: w, sizes: make(chan remotecommand.TerminalSize, 1)}
	opts := remotecommand.StreamOptions{Stdin: r, Stdout: terminalWriter{sink}, Tty: true, TerminalSizeQueue: s}
	cmd := []string{
		"sh",
		"-c",
		"export TERM=xterm-256color; if command -v bash >/dev/null 2>&1; then exec bash; else exec /bin/sh; fi",
	}
	ex, e := executor(c, ns, pod, container, cmd, opts)
	if e != nil {
		r.Close()
		s.Close()
		c.Close()
		return nil, e
	}
	go func() {
		defer c.Close()
		defer s.Close()
		if err := ex.StreamWithContext(ctx, opts); err != nil && ctx.Err() == nil {
			sink.CloseWithError()
		} else {
			sink.Close()
		}
	}()
	return s, nil
}
