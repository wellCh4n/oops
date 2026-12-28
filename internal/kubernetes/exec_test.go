package kubernetes

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type ttySink struct{ *testSink }

func (s ttySink) SendText(msg string) error { return s.Send("text", "", msg) }

func (s ttySink) SendBinary(msg []byte) error { return s.Send("binary", "", string(msg)) }

func (s ttySink) CloseWithError() error { s.Send("failed", "", ""); return s.Close() }

func TestRemoteCommand(t *testing.T) {
	const file = "/path with space/a'b"
	upgrader := websocket.Upgrader{Subprotocols: []string{"v5.channel.k8s.io"}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/exec") {
			http.NotFound(w, r)
			return
		}
		conn, e := upgrader.Upgrade(w, r, nil)
		if e != nil {
			t.Error(e)
			return
		}
		defer conn.Close()
		conn.SetReadDeadline(time.Now().Add(4 * time.Second))
		send := func(stream byte, text string) {
			if err := conn.WriteMessage(websocket.BinaryMessage, append([]byte{stream}, text...)); err != nil {
				t.Error(err)
			}
		}
		q := r.URL.Query()
		cmd := q["command"]
		switch {
		case q.Get("tty") == "true":
			if len(cmd) != 3 || !strings.Contains(cmd[2], "TERM=xterm-256color") {
				t.Error(cmd)
			}
			received := map[byte]string{}
			for len(received) < 2 {
				_, data, err := conn.ReadMessage()
				if err != nil {
					t.Error(err)
					return
				}
				if len(data) > 0 {
					received[data[0]] = string(data[1:])
				}
			}
			if received[0] != "hello" || !strings.Contains(received[4], `"Width":100`) {
				t.Error(received)
			}
			send(1, "echo")
		case q.Get("container") == "sandbox":
			send(1, "line1\npartial")
			send(2, "error\n")
			send(3, `{"status":"Failure","reason":"NonZeroExitCode","details":{"causes":[{"reason":"ExitCode","message":"7"}]}}`)
		default:
			if !slices.Equal(cmd, []string{"sh", "-c", sizeScript, "sh", file}) {
				t.Error("incorrect path arguments", cmd)
			}
			send(1, "42\n")
		}
		conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	}))
	defer server.Close()
	pool := NewClientPool()
	defer pool.Close()
	g := &Gateway{Pool: pool}
	env := &domain.Environment{
		KubernetesApiServer: &domain.KubernetesApiServer{URL: server.URL, Token: "test"},
		WorkNamespace:       "work",
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	n, e := g.GetFileSize(ctx, env, "team", "shop-0", "shop", file)
	check(t, e)
	equal(t, n, 42)
	sink := ttySink{newSink()}
	session, e := g.Open(ctx, env, "team", "shop-0", "shop", sink)
	check(t, e)
	defer session.Close()
	check(t, session.Resize(100, 50))
	check(t, session.Write([]byte("hello")))
	take(t, sink.closed)
	equal(t, take(t, sink.messages).data, "echo")
	sb := NewSandboxGateway(g)
	result, e := sb.ExecInstance(ctx, env, "box", "command", 5)
	check(t, e)
	equal(t, result.ExitCode, 7)
	equal(t, result.Output, "line1\npartialerror\n")
	events := newSink()
	check(t, sb.StreamExecInstance(ctx, env, "box", "command", 5, events))
	lines := []string{}
	for range 3 {
		lines = append(lines, take(t, events.messages).data)
	}
	slices.Sort(lines)
	equal(t, strings.Join(lines, "/"), "error/line1/partial")
	equal(t, take(t, events.messages), message{"exit", "", "7"})
}

func TestEphemeralSandboxAPI(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/apis/batch/v1/namespaces/work/jobs":
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{"apiVersion":"batch/v1","kind":"Job","metadata":{"name":"job"}}`)
		case "/api/v1/namespaces/work/pods":
			if !strings.HasPrefix(r.URL.Query().Get("labelSelector"), "job-name=oops-sandbox-") {
				t.Error(r.URL)
			}
			io.WriteString(w, `{"apiVersion":"v1","kind":"PodList","items":[{"metadata":{"name":"box"},"status":{"containerStatuses":[{"name":"sandbox","state":{"terminated":{"exitCode":3}}}]}}]}`)
		case "/api/v1/namespaces/work/pods/box/log":
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, "a\nb\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	pool := NewClientPool()
	defer pool.Close()
	sb := NewSandboxGateway(&Gateway{Pool: pool})
	env := &domain.Environment{KubernetesApiServer: &domain.KubernetesApiServer{URL: server.URL}, WorkNamespace: "work"}
	spec := port.SandboxJobSpec{Image: "test", Command: "command", TimeoutSeconds: 3, TTLSecondsAfterFinished: 60}
	result, e := sb.Execute(t.Context(), env, spec)
	check(t, e)
	equal(t, result.Output, "a\nb\n")
	equal(t, result.ExitCode, 3)
	sink := newSink()
	check(t, sb.Stream(t.Context(), env, spec, sink))
	equal(t, take(t, sink.messages), message{"log", "", "a"})
	equal(t, take(t, sink.messages), message{"log", "", "b"})
	equal(t, take(t, sink.messages), message{"exit", "", "3"})
}
