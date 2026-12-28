package kubernetes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	batch "k8s.io/api/batch/v1"
	"k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/cache"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type message struct{ event, id, data string }
type testSink struct {
	messages chan message
	closed   chan struct{}
	once     sync.Once
}

func newSink() *testSink {
	return &testSink{messages: make(chan message, 100), closed: make(chan struct{})}
}

func (s *testSink) Close() error { s.once.Do(func() { close(s.closed) }); return nil }

func (s *testSink) Send(event, id, data string) error {
	s.messages <- message{event, id, data}
	return nil
}

func (s *testSink) IsOpen() bool {
	select {
	case <-s.closed:
		return false
	default:
		return true
	}
}

func take[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("timeout")
	}
	var zero T
	return zero
}

func TestLogBatch(t *testing.T) {
	stamp := "2026-09-01T02:23:45.123456789Z"
	equal(t, parseLine(stamp+" a  b").Text, "a  b")
	equal(t, parseLine(stamp).Time, stamp)
	equal(t, parseLine("not stamped").Time, "")
	sink := newSink()
	since, e := time.Parse(time.RFC3339Nano, stamp)
	check(t, e)
	next := "2026-09-01T02:23:46Z"
	payload := stamp + " duplicate\r\n" + next + " first\rsecond\r\n" + strings.Repeat("short\n", 501) + strings.Repeat("你好<", 20000)
	last, e := streamLines(strings.NewReader(payload), since, sink)
	check(t, e)
	equal(t, last, next)
	var all []string
	for len(sink.messages) > 0 {
		msg := take(t, sink.messages)
		equal(t, msg.id, next)
		equal(t, msg.event, "log")
		if len(msg.data) > maxLogBytes {
			t.Fatal(len(msg.data))
		}
		var b port.LogBatch
		check(t, json.Unmarshal([]byte(msg.data), &b))
		if len(b.Lines) > 500 {
			t.Fatal(len(b.Lines))
		}
		for _, line := range b.Lines {
			all = append(all, line.Text)
			equal(t, line.Time, next)
		}
	}
	equal(t, all[0], "first")
	equal(t, all[1], "second")
	equal(t, strings.Join(all[503:], ""), strings.Repeat("你好<", 20000))
}

func TestPodLogAPI(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("authorization missing")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/namespaces/team/pods/shop-0":
			io.WriteString(w, `{"apiVersion":"v1","kind":"Pod","metadata":{"name":"shop-0"},"spec":{"nodeName":"node"}}`)
		case "/api/v1/nodes/node/proxy/configz":
			io.WriteString(w, `{"kubeletconfig":{"containerLogMaxFiles":8}}`)
		case "/api/v1/namespaces/team/pods/shop-0/log":
			q := r.URL.Query()
			if q.Get("timestamps") != "true" {
				t.Error(q)
			}
			if q.Get("follow") == "true" && q.Get("sinceTime") == "" && q.Get("tailLines") != "2000" {
				t.Error(q)
			}
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, "2026-01-01T00:00:00Z a\n2026-01-01T00:00:01Z b\n2026-01-01T00:00:02Z c\n")
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	pool := NewClientPool()
	defer pool.Close()
	g := &Gateway{Pool: pool}
	ctx := t.Context()
	env := &domain.Environment{KubernetesApiServer: &domain.KubernetesApiServer{URL: server.URL, Token: "test"}}
	retention := g.Retention(ctx, env, "team", "shop-0")
	equal(t, value(retention.MaxFileSize), "10Mi")
	equal(t, value(retention.MaxFiles), 8)
	for _, id := range []string{"", "2026-01-01T00:00:01Z"} {
		sink := newSink()
		h, e := g.Stream(ctx, env, "team", "shop-0", id, sink)
		check(t, e)
		take(t, sink.closed)
		check(t, h.Close())
		msg := take(t, sink.messages)
		equal(t, msg.event, "log")
		equal(t, msg.id, "2026-01-01T00:00:02Z")
		equal(t, strings.Contains(msg.data, `"text":"a"`), id == "")
		equal(t, take(t, sink.messages).event, "end")
	}
	var buf strings.Builder
	since := time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC)
	check(t, g.Download(ctx, env, "team", "shop-0", since, since, &buf))
	equal(t, buf.String(), "2026-01-01T00:00:01Z b\n")
}

func TestPipelineEvents(t *testing.T) {
	p := &domain.Pipeline{ID: "id", ApplicationName: "shop", Status: domain.PipelineStatusStopped}
	j := &batch.Job{ObjectMeta: metadata("work", p.JobName())}
	j.Spec.Template.Spec.InitContainers = []v1.Container{{Name: "fetch"}}
	j.Spec.Template.Spec.Containers = []v1.Container{{Name: "done"}}
	pod := &v1.Pod{ObjectMeta: metadata("work", "pod")}
	pod.Labels = map[string]string{"job-name": p.JobName()}
	pod.Status.Phase = v1.PodFailed
	g, env, c := setup(t, j, pod)
	sink := newSink()
	_, e := g.WatchSteps(t.Context(), p, env, sink)
	check(t, e)
	take(t, sink.closed)
	equal(t, take(t, sink.messages).data, `["fetch","done"]`)
	equal(t, take(t, sink.messages).event, "status")
	equal(t, take(t, sink.messages).event, "end")
	check(t, c.Kube.CoreV1().Pods("work").Delete(t.Context(), "pod", meta.DeleteOptions{}))
	sink = newSink()
	_, e = g.WatchSteps(t.Context(), p, env, sink)
	check(t, e)
	take(t, sink.closed)
	equal(t, take(t, sink.messages).event, "error")
	equal(t, take(t, sink.messages).event, "end")
}

func TestInformerLifecycle(t *testing.T) {
	s := testSet()
	g, env, c := setup(t, s, testPod(1, "v1", true), testPod(0, "v1", true))
	m := NewInformerManager(g.Pool)
	g.Informers = m
	updates := make(chan StatefulSetSync, 8)
	m.SetOnStatefulSetSync(func(ctx context.Context, event StatefulSetSync) error { updates <- event; return nil })
	b := m.bundle(env)
	equal(t, b, m.bundle(env))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if !cache.WaitForCacheSync(ctx.Done(), b.pods.live, b.sets.live, b.jobs.live, b.buildPods.live, b.events.live) {
		t.Fatal("cache did not sync")
	}
	sinks := []*testSink{newSink(), newSink()}
	for _, sink := range sinks {
		_, e := g.WatchPodStatuses(ctx, env, "team", "shop", sink)
		check(t, e)
		msg := take(t, sink.messages)
		equal(t, msg.event, "status")
		if strings.Index(msg.data, "shop-0") >= strings.Index(msg.data, "shop-1") {
			t.Fatal(msg.data)
		}
	}
	check(t, c.Kube.CoreV1().Pods("team").Delete(ctx, "shop-0", meta.DeleteOptions{}))
	for _, sink := range sinks {
		for strings.Contains(take(t, sink.messages).data, "shop-0") {
		}
	}
	s.Generation++
	s.Spec.Replicas = ptr(int32(5))
	s.Spec.Template.Spec.ServiceAccountName = "editor"
	_, e := c.Kube.AppsV1().StatefulSets("team").Update(ctx, s, meta.UpdateOptions{})
	check(t, e)
	event := take(t, updates)
	equal(t, event.ApplicationName, "shop")
	equal(t, *event.Runtime.Replicas, 5)
	equal(t, event.Expert.ServiceAccountName, "editor")
	env.KubernetesApiServer.Token = "changed"
	if m.bundle(env) == b {
		t.Fatal("did not renew bundle")
	}
	for _, sink := range sinks {
		take(t, sink.closed)
	}
	m.InvalidateEnvironment(env.Name)
	equal(t, len(m.bundles), 0)
	m.Reconcile([]*domain.Environment{env})
	equal(t, len(m.bundles), 1)
	m.Reconcile(nil)
	equal(t, len(m.bundles), 0)
	check(t, m.Close())
	equal(t, m.bundle(env), nil)
}

func TestSyncGenerationAndRetry(t *testing.T) {
	g, _, _ := setup(t)
	m := NewInformerManager(g.Pool)
	defer m.Close()
	b := &informerBundle{name: "prod", ctx: t.Context(), synced: map[string]stamp{}}
	calls := 0
	m.SetOnStatefulSetSync(func(ctx context.Context, ev StatefulSetSync) error {
		calls++
		if calls == 1 {
			return errors.New("retry")
		}
		return nil
	})
	old := testSet()
	current := old.DeepCopy()
	current.Spec.Replicas = ptr(int32(4))
	m.syncSet(b, old, current)
	m.syncSet(b, old, current)
	m.syncSet(b, old, current)
	equal(t, calls, 2)
	current.Generation--
	m.syncSet(b, old, current)
	equal(t, calls, 2)
	current.UID = "new"
	m.syncSet(b, old, current)
	equal(t, calls, 3)
}
