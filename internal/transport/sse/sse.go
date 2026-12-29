package sse

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const keepaliveInterval = 25 * time.Second

// Stream implements domain.EventStreamSink over an HTTP Server-Sent Events response,
// owning the 25s `:keepalive` heartbeat and graceful handle teardown on disconnect.
//
// Headers are written lazily on the first Send or explicit Start call so synchronous
// lookup failures before streaming starts can still respond with a normal JSON error.
type Stream struct {
	w       http.ResponseWriter
	flusher http.Flusher
	ctx     context.Context
	cancel  context.CancelFunc

	mu         sync.Mutex
	started    bool
	closed     bool
	closer     io.Closer
	done       chan struct{}
	stopCancel func() bool
}

// NewStream prepares an SSE stream without immediately flushing HTTP headers.
// Call Start() once upstream setup succeeds, or Abort() to abandon before writing.
func NewStream(w http.ResponseWriter, r *http.Request, shutdownCtx context.Context) (*Stream, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, fmt.Errorf("streaming unsupported")
	}
	ctx, cancel := context.WithCancel(r.Context())
	var stopCancel func() bool
	if shutdownCtx != nil {
		stopCancel = context.AfterFunc(shutdownCtx, cancel)
	}
	return &Stream{
		w:          w,
		flusher:    flusher,
		ctx:        ctx,
		cancel:     cancel,
		done:       make(chan struct{}),
		stopCancel: stopCancel,
	}, nil
}

// Start flushes the SSE 200 headers (if not already sent) and starts the keepalive loop.
func (s *Stream) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureStartedLocked()
}

// Started reports whether SSE headers have already been written to the response.
func (s *Stream) Started() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

// Abort releases resources for a stream that failed before writing any response headers.
func (s *Stream) Abort() {
	_ = s.Close()
}

func (s *Stream) ensureStartedLocked() {
	if s.started || s.closed {
		return
	}
	s.started = true
	s.w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	s.w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	s.w.Header().Set("Connection", "keep-alive")
	s.w.Header().Set("X-Accel-Buffering", "no")
	s.w.WriteHeader(http.StatusOK)
	s.flusher.Flush()
	go s.keepaliveLoop()
}

// Context returns a context cancelled when either the client disconnects, server shuts down, or Close is called.
func (s *Stream) Context() context.Context {
	return s.ctx
}

// Attach registers an upstream handle to be closed automatically when the stream ends.
func (s *Stream) Attach(c io.Closer) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		if c != nil {
			_ = c.Close()
		}
		return
	}
	s.closer = c
	s.mu.Unlock()
}

// Wait blocks until the stream is closed or the client disconnects, ensuring upstream cleanup.
func (s *Stream) Wait() {
	select {
	case <-s.ctx.Done():
	case <-s.done:
	}
	_ = s.Close()
}

func (s *Stream) IsOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed && s.ctx.Err() == nil
}

func (s *Stream) Send(event, id, data string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.ctx.Err() != nil {
		return io.ErrClosedPipe
	}
	s.ensureStartedLocked()
	var b strings.Builder
	if event != "" {
		b.WriteString("event:")
		b.WriteString(event)
		b.WriteByte('\n')
	}
	if id != "" {
		b.WriteString("id:")
		b.WriteString(id)
		b.WriteByte('\n')
	}
	for _, line := range strings.Split(data, "\n") {
		b.WriteString("data:")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	if _, err := io.WriteString(s.w, b.String()); err != nil {
		s.closeLocked()
		return err
	}
	s.flusher.Flush()
	return nil
}

func (s *Stream) Close() error {
	s.mu.Lock()
	c := s.closeLocked()
	s.mu.Unlock()
	if c != nil {
		return c.Close()
	}
	return nil
}

func (s *Stream) closeLocked() io.Closer {
	if s.closed {
		return nil
	}
	s.closed = true
	if s.stopCancel != nil {
		s.stopCancel()
	}
	s.cancel()
	close(s.done)
	c := s.closer
	s.closer = nil
	return c
}

func (s *Stream) keepaliveLoop() {
	ticker := time.NewTicker(keepaliveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			_ = s.Close()
			return
		case <-s.done:
			return
		case <-ticker.C:
			s.mu.Lock()
			if s.closed {
				s.mu.Unlock()
				return
			}
			_, err := io.WriteString(s.w, ":keepalive\n\n")
			if err != nil {
				c := s.closeLocked()
				s.mu.Unlock()
				if c != nil {
					_ = c.Close()
				}
				return
			}
			s.flusher.Flush()
			s.mu.Unlock()
		}
	}
}
