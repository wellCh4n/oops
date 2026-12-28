package kubernetes

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	batch "k8s.io/api/batch/v1"
	"k8s.io/api/core/v1"
	events "k8s.io/api/events/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/cache"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func TestInformerReadConsistency(t *testing.T) {
	// The informer is connected to a lagging replica. Make the live API
	// deliberately disagree with its snapshots.
	live := testSet()
	live.Annotations = map[string]string{pipelineLabel: "release"}
	g, env, c := setup(t, live, testPod(2, "v2", true))
	stale := live.DeepCopy()
	stale.Annotations[pipelineLabel] = "old"
	stale.Status.UpdatedReplicas = 3
	stale.Status.ReadyReplicas = 3
	applicationContainer(stale).Image = "img:old"
	j := &batch.Job{ObjectMeta: metadata("work", "cached")}
	j.Labels = map[string]string{typeLabel: "PIPELINE", pipelineLabel: "cached"}
	j.Status.Succeeded = 1
	_, _, lagging := setup(t, stale, testPod(2, "v2", false), j)
	pool := NewClientPool()
	defer pool.Close()
	pool.factory = func(*domain.KubernetesApiServer, time.Duration) (*ClientBundle, error) { return lagging, nil }
	m := NewInformerManager(pool)
	defer m.Close()
	g.Informers = m
	b := m.bundle(env)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if !cache.WaitForCacheSync(ctx.Done(), b.pods.live, b.sets.live, b.jobs.live) {
		t.Fatal("initial sync")
	}
	current, e := g.FindCurrentImage(ctx, env, "team", "shop")
	check(t, e)
	equal(t, current, "img:old")
	snapshot, e := g.SnapshotDeployedImage(ctx, env, "team", "shop")
	check(t, e)
	equal(t, snapshot, "img:v2")
	h, e := g.GetDeploymentHealth(ctx, env, "team", "shop", "release", nil)
	check(t, e)
	equal(t, h.RolloutComplete(), false)
	equal(t, h.HasFailure(), false)
	stale = live.DeepCopy()
	check(t, b.sets.GetStore().Update(stale))
	h, e = g.GetDeploymentHealth(ctx, env, "team", "shop", "release", nil)
	check(t, e)
	equal(t, h.HasFailure(), false)
	check(t, b.sets.GetStore().Delete(stale))
	h, e = g.GetDeploymentHealth(ctx, env, "team", "shop", "release", nil)
	check(t, e)
	equal(t, h.WorkloadMissing, false)
	fresh := &batch.Job{ObjectMeta: metadata("work", "fresh")}
	fresh.Labels = map[string]string{pipelineLabel: "fresh"}
	_, e = c.Kube.BatchV1().Jobs("work").Create(ctx, fresh, meta.CreateOptions{})
	check(t, e)
	statuses, e := g.GetStatuses(ctx, env, []string{"cached", "fresh"})
	check(t, e)
	equal(t, statuses["cached"], port.PipelineJobStatusSucceeded)
	equal(t, statuses["fresh"], port.PipelineJobStatusRunning)
}
func TestApplicationEvents(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	ev := func(name, app string, at time.Time) *events.Event {
		return &events.Event{ObjectMeta: metadata("team", name), Regarding: v1.ObjectReference{Kind: "StatefulSet", Name: app}, EventTime: meta.NewMicroTime(at), Note: name}
	}
	newer := ev("new", "shop", now.Add(-2*time.Hour))
	newer.Series = &events.EventSeries{Count: 4, LastObservedTime: meta.NewMicroTime(now)}
	g, env, _ := setup(t, newer, ev("old", "shop", now.Add(-time.Minute)), ev("other", "shop2", now))
	items, e := g.GetEvents(t.Context(), env, "team", "shop", ptr(now.Add(-time.Hour)), 1)
	check(t, e)
	equal(t, len(items), 1)
	equal(t, items[0].Message, "new")
	equal(t, *items[0].Count, 4)
}
func TestDirectStatusWatchUsesListVersion(t *testing.T) {
	watched := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("watch") != "true" {
			io.WriteString(w, `{"kind":"PodList","apiVersion":"v1","metadata":{"resourceVersion":"42"},"items":[{"metadata":{"name":"shop-0","namespace":"team"}}]}`)
			return
		}
		if r.URL.Query().Get("resourceVersion") != "42" {
			t.Error(r.URL)
		}
		io.WriteString(w, `{"type":"DELETED","object":{"apiVersion":"v1","kind":"Pod","metadata":{"name":"shop-0","namespace":"team"}}}`+"\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(watched)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g := &Gateway{Pool: NewClientPool()}
	defer g.Pool.Close()
	env := &domain.Environment{KubernetesApiServer: &domain.KubernetesApiServer{URL: server.URL}}
	sink := newSink()
	handle, e := g.WatchPodStatuses(ctx, env, "team", "shop", sink)
	check(t, e)
	defer handle.Close()
	equal(t, strings.Contains(take(t, sink.messages).data, "shop-0"), true)
	equal(t, take(t, sink.messages).data, "[]")
	check(t, handle.Close())
	take(t, watched)
	take(t, sink.closed)
}
func TestPipelineLogResume(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/apis/batch/v1/namespaces/work/jobs/shop-pipeline-id":
			io.WriteString(w, `{"apiVersion":"batch/v1","kind":"Job","spec":{"template":{"spec":{"initContainers":[{"name":"fetch"}],"containers":[{"name":"done"}]}}}}`)
		case "/api/v1/namespaces/work/pods":
			io.WriteString(w, `{"apiVersion":"v1","kind":"PodList","items":[{"metadata":{"name":"build"},"status":{"initContainerStatuses":[{"name":"fetch","state":{"terminated":{"exitCode":0}}}]}}]}`)
		case "/api/v1/namespaces/work/pods/build/log":
			q := r.URL.Query()
			if q.Get("container") != "fetch" || q.Get("sinceTime") == "" || q.Has("tailLines") {
				t.Error(q)
			}
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, "2026-01-01T00:00:00.123Z seen\n2026-01-01T00:00:00.124Z new\n")
		default:
			t.Error(r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	g := &Gateway{Pool: NewClientPool()}
	defer g.Pool.Close()
	env := &domain.Environment{KubernetesApiServer: &domain.KubernetesApiServer{URL: server.URL}, WorkNamespace: "work"}
	sink := newSink()
	p := &domain.Pipeline{ID: "id", ApplicationName: "shop"}
	handle, e := g.StreamContainerLog(t.Context(), p, env, "fetch", "2026-01-01T00:00:00.123Z", sink)
	check(t, e)
	defer handle.Close()
	take(t, sink.closed)
	log := take(t, sink.messages)
	equal(t, log.event, "log")
	equal(t, log.id, "2026-01-01T00:00:00.124Z")
	equal(t, strings.Contains(log.data, "seen"), false)
	equal(t, take(t, sink.messages).event, "end")
}
