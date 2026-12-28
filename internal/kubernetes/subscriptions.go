package kubernetes

import (
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"sync"

	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/tools/cache"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

// Notify readers to fetch the latest snapshot. Multiple changes coalesce
// without blocking informer dispatch on a slow SSE client.
type SubscriberRegistry struct {
	mu          sync.Mutex
	subscribers map[string]map[chan struct{}]bool
}

func (r *SubscriberRegistry) subscribe(key string) (<-chan struct{}, func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.subscribers == nil {
		r.subscribers = map[string]map[chan struct{}]bool{}
	}
	if r.subscribers[key] == nil {
		r.subscribers[key] = map[chan struct{}]bool{}
	}
	ch := make(chan struct{}, 1)
	r.subscribers[key][ch] = true
	return ch, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.subscribers[key], ch)
		if len(r.subscribers[key]) == 0 {
			delete(r.subscribers, key)
		}
	}
}

func (r *SubscriberRegistry) handler(label string) cache.ResourceEventHandler {
	notify := func(obj any) {
		if tomb, ok := obj.(cache.DeletedFinalStateUnknown); ok {
			obj = tomb.Obj
		}
		p, ok := obj.(*v1.Pod)
		if !ok {
			return
		}
		key := label + "/" + p.Namespace + "/" + p.Labels[label]
		r.mu.Lock()
		defer r.mu.Unlock()
		for ch := range r.subscribers[key] {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
	return cache.ResourceEventHandlerFuncs{
		AddFunc: notify,
		UpdateFunc: func(old, obj any) {
			if old.(*v1.Pod).Labels[label] != obj.(*v1.Pod).Labels[label] {
				notify(old)
			}
			notify(obj)
		},
		DeleteFunc: notify,
	}
}

type cancelHandle struct{ cancel context.CancelFunc }

func (h cancelHandle) Close() error { h.cancel(); return nil }

func runStream(parent context.Context, sink port.EventStreamSink, end bool, fn func(context.Context) error) io.Closer {
	ctx, cancel := context.WithCancel(parent)
	go func() {
		defer cancel()
		defer sink.Close()
		err := fn(ctx)
		if ctx.Err() != nil || !sink.IsOpen() || errors.Is(err, context.Canceled) {
			return
		}
		if err != nil {
			sink.Send("error", "", jsonString(err.Error()))
		}
		if end {
			sink.Send("end", "", "{}")
		}
	}()
	return cancelHandle{cancel}
}

func (g *Gateway) WatchPodStatuses(ctx context.Context, env *domain.Environment, ns, name string, sink port.EventStreamSink) (io.Closer, error) {
	return runStream(ctx, sink, false, func(ctx context.Context) error {
		return g.watchPods(ctx, env, ns, appLabel, name, func(pods []*v1.Pod) (bool, error) {
			if !sink.IsOpen() {
				return true, nil
			}
			return false, sink.Send("status", "", jsonString(podViews(pods)))
		})
	}), nil
}

type podObserver func([]*v1.Pod) (bool, error)

func (g *Gateway) watchPods(ctx context.Context, env *domain.Environment, ns, label, name string, visit podObserver) error {
	if b := g.Informers.bundle(env); b != nil {
		i, key := b.pods, ns+"/"+name
		if label == "job-name" {
			i, key = b.buildPods, name
		}
		if i.live() {
			changes, unsubscribe := b.subs.subscribe(label + "/" + ns + "/" + name)
			defer unsubscribe()
			for {
				if done, e := visit(indexedPods(i, label, key)); done || e != nil {
					return e
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-b.ctx.Done():
					return context.Canceled
				case <-changes:
				}
			}
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(b.ctx, cancel)
		defer stop()
	}
	c, e := g.direct(env)
	if e != nil {
		return e
	}
	defer c.Close()
	api := c.Kube.CoreV1().Pods(ns)
	opts := meta.ListOptions{LabelSelector: label + "=" + name}
	if label == appLabel {
		opts = appOptions(name)
	}
	list, e := api.List(ctx, opts)
	if e != nil {
		return e
	}
	state := map[string]*v1.Pod{}
	for i := range list.Items {
		p := &list.Items[i]
		state[p.Name] = p
	}
	if done, e := visit(slices.Collect(maps.Values(state))); done || e != nil {
		return e
	}
	opts.ResourceVersion = list.ResourceVersion
	w, e := api.Watch(ctx, opts)
	if e != nil {
		return e
	}
	defer w.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev, ok := <-w.ResultChan():
			if !ok {
				return context.Canceled
			}
			if ev.Type == watch.Error {
				return apierrors.FromObject(ev.Object)
			}
			p, ok := ev.Object.(*v1.Pod)
			if !ok {
				continue
			}
			switch ev.Type {
			case watch.Added, watch.Modified:
				state[p.Name] = p
			case watch.Deleted:
				delete(state, p.Name)
			default:
				continue
			}
			if done, e := visit(slices.Collect(maps.Values(state))); done || e != nil {
				return e
			}
		}
	}
}
