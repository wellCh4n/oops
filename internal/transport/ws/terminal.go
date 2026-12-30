package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"github.com/wellch4n/oops/internal/domain"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

const (
	pingInterval = 25 * time.Second
	writeWait    = 10 * time.Second
)

type wsSink struct {
	conn   *websocket.Conn
	mu     sync.Mutex
	closed bool
}

func (s *wsSink) IsOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed
}

func (s *wsSink) SendText(text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return s.conn.WriteMessage(websocket.TextMessage, []byte(text))
}

func (s *wsSink) SendBinary(data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return s.conn.WriteMessage(websocket.BinaryMessage, data)
}

func (s *wsSink) SendPing() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return s.conn.WriteMessage(websocket.PingMessage, nil)
}

func (s *wsSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
	_ = s.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	return s.conn.Close()
}

func (s *wsSink) CloseWithError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
	_ = s.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "terminal error"))
	return s.conn.Close()
}

type resizeMsg struct {
	Type string `json:"type"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// TerminalOpener opens an interactive container TTY session.
type TerminalOpener interface {
	Open(ctx context.Context, env *domain.Environment, namespace, podName, container string, sink domain.StreamSink) (domain.TerminalSession, error)
}

// RejectTerminal upgrades the request to a WebSocket and immediately closes it
// with ClosePolicyViolation (1008) and the given reason so clients receive a
// structured close frame instead of an empty HTTP 200.
func RejectTerminal(w http.ResponseWriter, r *http.Request, reason string) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	for len(reason) > 120 {
		_, size := utf8.DecodeLastRuneInString(reason)
		if size <= 0 {
			reason = reason[:120]
			break
		}
		reason = reason[:len(reason)-size]
	}
	_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
	_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, reason))
	_ = conn.Close()
}

// ServeTerminal upgrades the HTTP request to a WebSocket and bridges it to a Kubernetes pod TTY exec session.
func ServeTerminal(w http.ResponseWriter, r *http.Request, gw TerminalOpener, env *domain.Environment, namespace, podName, container, operator string) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Debug("WebSocket upgrade failed", "error", err)
		return
	}
	sink := &wsSink{conn: conn}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	envName := ""
	if env != nil {
		envName = env.Name
	}

	session, err := gw.Open(ctx, env, namespace, podName, container, sink)
	if err != nil {
		slog.Warn("Failed to open terminal session",
			"env", envName,
			"namespace", namespace,
			"pod", podName,
			"container", container,
			"operator", operator,
			"error", err,
		)
		_ = sink.SendText("\r\nFailed to connect to terminal: " + err.Error() + "\r\n")
		_ = sink.CloseWithError()
		return
	}
	startedAt := time.Now()
	slog.Info("Terminal session opened",
		"env", envName,
		"namespace", namespace,
		"pod", podName,
		"container", container,
		"operator", operator,
		"remoteAddr", r.RemoteAddr,
	)
	defer func() {
		_ = session.Close()
		_ = sink.Close()
		slog.Info("Terminal session closed",
			"env", envName,
			"namespace", namespace,
			"pod", podName,
			"container", container,
			"operator", operator,
			"durationMs", time.Since(startedAt).Milliseconds(),
		)
	}()

	// RFC 6455 WebSocket ping frame heartbeat (never send text "ping" to TTY!)
	go func() {
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := sink.SendPing(); err != nil {
					cancel()
					return
				}
			}
		}
	}()

	for {
		msgType, payload, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if msgType == websocket.TextMessage && len(payload) > 0 && payload[0] == '{' {
			var rm resizeMsg
			if json.Unmarshal(payload, &rm) == nil && strings.EqualFold(rm.Type, "resize") && rm.Cols > 0 && rm.Rows > 0 {
				_ = session.Resize(rm.Cols, rm.Rows)
				continue
			}
		}
		if msgType == websocket.TextMessage || msgType == websocket.BinaryMessage {
			if err := session.Write(payload); err != nil {
				return
			}
		}
	}
}
