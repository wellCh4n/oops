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
type Stream struct {
	w       http.ResponseWriter
	flusher http.Flusher
	ctx     context.Context
	cancel  context.CancelFunc

	mu     sync.Mutex
	closed bool
	closer io.Closer
	done   chan struct{}
}

// NewStream initializes an SSE response with the required headers and starts the keepalive goroutine.
func NewStream(w http.ResponseWriter, r *http.Request) (*Stream, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, fmt.Errorf("streaming unsupported")
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ctx, cancel := context.WithCancel(r.Context())
	s := &Stream{
		w:       w,
		flusher: flusher,
		ctx:     ctx,
		cancel:  cancel,
		done:    make(chan struct{}),
	}
	go s.keepaliveLoop()
	return s, nil
}

// Context returns a context cancelled when either the client disconnects or Close is called.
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
