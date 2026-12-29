package kubernetes

import (
	"cmp"
	"context"
	"log/slog"
	"reflect"
	"sync"
	"sync/atomic"

	apps "k8s.io/api/apps/v1"
	batch "k8s.io/api/batch/v1"
	"k8s.io/api/core/v1"
	events "k8s.io/api/events/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/tools/cache"

	"github.com/wellch4n/oops/internal/domain"
)

// StatefulSetSync carries only the portions that changed. A nil snapshot
// leaves that portion of the application's stored configuration untouched.
type StatefulSetSync struct {
	Environment, Namespace, ApplicationName, UID string
	Generation                                   int64
	Runtime                                      *domain.RuntimeEnvironmentConfig
	Expert                                       *ExpertSnapshot
}

// LockAcquirer acquires a named advisory lock for multi-replica sync coordination.
type LockAcquirer interface {
	TryAcquire(ctx context.Context, name string) bool
}

type StatefulSetSyncFunc func(context.Context, StatefulSetSync) error
type InformerManager struct {
	mu      sync.Mutex
	pool    *ClientPool
	bundles map[string]*informerBundle
	onSync  StatefulSetSyncFunc
	locks   LockAcquirer
	wg      sync.WaitGroup
}

func NewInformerManager(pool *ClientPool) *InformerManager {
	return &InformerManager{pool: pool, bundles: map[string]*informerBundle{}}
}

// SetOnStatefulSetSync installs a callback for live spec changes.
// Initial list events and status-only changes do not trigger writes.
func (m *InformerManager) SetOnStatefulSetSync(fn StatefulSetSyncFunc) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onSync = fn
}

func (m *InformerManager) SetLockRegistry(locks LockAcquirer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.locks = locks
}

func (m *InformerManager) InvalidateEnvironment(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b := m.bundles[name]; b != nil {
		delete(m.bundles, name)
		b.stop()
	}
}

func (m *InformerManager) Close() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	for _, b := range m.bundles {
		b.stop()
	}
	m.bundles = nil
	m.mu.Unlock()
	m.wg.Wait()
	return nil
}

func (m *InformerManager) Reconcile(envs []*domain.Environment) {
	active := map[string]bool{}
	for _, env := range envs {
		if env != nil {
			active[env.Name] = true
			m.bundle(env)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, b := range m.bundles {
		if !active[name] {
			delete(m.bundles, name)
			b.stop()
		}
	}
}

type informerBundle struct {
	ctx                                 context.Context
	stop                                context.CancelFunc
	api                                 domain.KubernetesApiServer
	work, name                          string
	sets, pods, jobs, buildPods, events *informer
	subs                                SubscriberRegistry
	// StatefulSet notifications for a bundle are serialized by client-go.
	synced map[string]stamp
}

type stamp struct {
	uid        types.UID
	generation int64
}

type informer struct {
	cache.SharedIndexInformer
	connected atomic.Bool
}

func (i *informer) live() bool {
	return i != nil && i.connected.Load() && i.HasSynced() && !i.IsStopped()
}

type resourceWatch struct {
	watch.Interface
	connected *atomic.Bool
}

func (w resourceWatch) Stop() { w.connected.Store(false); w.Interface.Stop() }

type listWatcher[L runtime.Object] interface {
	List(context.Context, meta.ListOptions) (L, error)
	Watch(context.Context, meta.ListOptions) (watch.Interface, error)
}

func observe[L runtime.Object](client any, api listWatcher[L], sample runtime.Object, selector string, idx cache.Indexers) *informer {
	i := &informer{}
	lw := &cache.ListWatch{
		ListWithContextFunc: func(ctx context.Context, o meta.ListOptions) (runtime.Object, error) {
			o.LabelSelector = selector
			return api.List(ctx, o)
		},
		WatchFuncWithContext: func(ctx context.Context, o meta.ListOptions) (watch.Interface, error) {
			o.LabelSelector = selector
			w, e := api.Watch(ctx, o)
			if e != nil {
				return nil, e
			}
			i.connected.Store(true)
			return resourceWatch{w, &i.connected}, nil
		},
	}
	i.SharedIndexInformer = cache.NewSharedIndexInformer(cache.ToListWatcherWithWatchListSemantics(lw, client), sample, 0, idx)
	i.SetTransform(trimCache)
	return i
}

func trimCache(obj any) (any, error) {
	if m, ok := obj.(meta.Object); ok {
		m.SetManagedFields(nil)
		delete(m.GetAnnotations(), "kubectl.kubernetes.io/last-applied-configuration")
	}
	switch v := obj.(type) {
	case *v1.Pod:
		v.Spec = v1.PodSpec{NodeName: v.Spec.NodeName}
	case *batch.Job:
		p := v.Spec.Template.Spec
		names := func(cs []v1.Container) []v1.Container {
			out := make([]v1.Container, len(cs))
			for i, c := range cs {
				out[i].Name = c.Name
			}
			return out
		}
		v.Spec = batch.JobSpec{Template: v1.PodTemplateSpec{Spec: v1.PodSpec{InitContainers: names(p.InitContainers), Containers: names(p.Containers)}}}
	case *apps.StatefulSet:
		p := v.Spec.Template.Spec
		minimal := v1.PodSpec{
			ServiceAccountName: cmp.Or(p.ServiceAccountName, p.DeprecatedServiceAccount),
			PriorityClassName:  p.PriorityClassName,
		}
		if a := p.Affinity; a != nil && a.NodeAffinity != nil {
			minimal.Affinity = &v1.Affinity{NodeAffinity: &v1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution}}
		}
		for _, c := range p.Containers {
			r := v1.ResourceRequirements{}
			for _, k := range []v1.ResourceName{v1.ResourceCPU, v1.ResourceMemory} {
				if q, ok := c.Resources.Requests[k]; ok {
					if r.Requests == nil {
						r.Requests = v1.ResourceList{}
					}
					r.Requests[k] = q
				}
				if q, ok := c.Resources.Limits[k]; ok {
					if r.Limits == nil {
						r.Limits = v1.ResourceList{}
					}
					r.Limits[k] = q
				}
			}
			minimal.Containers = append(minimal.Containers, v1.Container{Name: c.Name, Image: c.Image, Resources: r})
		}
		v.Spec = apps.StatefulSetSpec{
			Replicas:       v.Spec.Replicas,
			UpdateStrategy: v.Spec.UpdateStrategy,
			Template:       v1.PodTemplateSpec{Spec: minimal},
		}
	}
	return obj, nil
}

func cached[T any](i *informer, ns, name string) (T, bool) {
	var zero T
	if !i.live() {
		return zero, false
	}
	v, exists, e := i.GetStore().GetByKey(ns + "/" + name)
	if e != nil || !exists {
		return zero, e == nil
	}
	item, ok := v.(T)
	return item, ok
}

func indexLabel(label string, namespaced bool) cache.Indexers {
	return cache.Indexers{label: func(item any) ([]string, error) {
		m := item.(meta.Object)
		v := m.GetLabels()[label]
		if v == "" {
			return nil, nil
		}
		if namespaced {
			v = m.GetNamespace() + "/" + v
		}
		return []string{v}, nil
	}}
}

func (m *InformerManager) bundle(env *domain.Environment) *informerBundle {
	if m == nil || env == nil || env.Name == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.bundles == nil {
		return nil
	}
	if b := m.bundles[env.Name]; b != nil {
		if env.KubernetesApiServer != nil && b.api == *env.KubernetesApiServer && b.work == env.WorkNamespace {
			return b
		}
		b.stop()
		delete(m.bundles, env.Name)
	}
	if env.KubernetesApiServer == nil {
		return nil
	}
	c, e := m.pool.factory(env.KubernetesApiServer, 0)
	if e != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &informerBundle{
		ctx:    ctx,
		stop:   cancel,
		api:    *env.KubernetesApiServer,
		name:   env.Name,
		work:   env.WorkNamespace,
		synced: map[string]stamp{},
	}
	m.bundles[b.name] = b
	b.sets = observe(c.Kube, c.Kube.AppsV1().StatefulSets(""), &apps.StatefulSet{}, typeLabel+"=APPLICATION", nil)
	b.pods = observe(c.Kube, c.Kube.CoreV1().Pods(""), &v1.Pod{}, typeLabel+"=APPLICATION", indexLabel(appLabel, true))
	b.events = observe(c.Kube, c.Kube.EventsV1().Events(""), &events.Event{}, "", cache.Indexers{cache.NamespaceIndex: cache.MetaNamespaceIndexFunc})
	if b.work != "" {
		b.jobs = observe(c.Kube, c.Kube.BatchV1().Jobs(b.work), &batch.Job{}, typeLabel+"=PIPELINE", indexLabel(pipelineLabel, false))
		b.buildPods = observe(c.Kube, c.Kube.CoreV1().Pods(b.work), &v1.Pod{}, typeLabel+"=PIPELINE", indexLabel("job-name", false))
		b.buildPods.AddEventHandler(b.subs.handler("job-name"))
	}
	b.pods.AddEventHandler(b.subs.handler(appLabel))
	b.sets.AddEventHandler(cache.ResourceEventHandlerFuncs{
		UpdateFunc: func(old, current any) { m.syncSet(b, old.(*apps.StatefulSet), current.(*apps.StatefulSet)) },
		DeleteFunc: func(obj any) {
			if key, err := cache.DeletionHandlingMetaNamespaceKeyFunc(obj); err == nil {
				delete(b.synced, key)
			}
		},
	})
	m.wg.Go(func() {
		defer c.Close()
		var running sync.WaitGroup
		for _, i := range []*informer{b.sets, b.pods, b.jobs, b.buildPods, b.events} {
			if i != nil {
				running.Go(func() { i.RunWithContext(ctx) })
			}
		}
		running.Wait()
	})
	return b
}

func (m *InformerManager) syncSet(b *informerBundle, old, s *apps.StatefulSet) {
	m.mu.Lock()
	fn, locks := m.onSync, m.locks
	m.mu.Unlock()
	if fn == nil || b.ctx.Err() != nil {
		return
	}
	if latest, ok := cached[*apps.StatefulSet](b.sets, s.Namespace, s.Name); ok && latest != nil && latest.UID == s.UID && latest.Generation > s.Generation {
		s = latest
	}
	key := s.Namespace + "/" + s.Name
	prev := b.synced[key]
	if s.Generation > 0 && prev.uid == s.UID && prev.generation >= s.Generation {
		return
	}
	event := StatefulSetSync{
		Environment:     b.name,
		Namespace:       s.Namespace,
		ApplicationName: s.Name,
		UID:             string(s.UID),
		Generation:      s.Generation,
	}
	r := RuntimeSpecFromStatefulSet(b.name, s)
	x := ExpertConfigFromStatefulSet(b.name, s)
	if r != nil && !reflect.DeepEqual(r, RuntimeSpecFromStatefulSet(b.name, old)) && (locks == nil || locks.TryAcquire(b.ctx, "oops:sync:runtime-spec")) {
		event.Runtime = r
	}
	if !reflect.DeepEqual(x, ExpertConfigFromStatefulSet(b.name, old)) && (locks == nil || locks.TryAcquire(b.ctx, "oops:sync:expert-config")) {
		event.Expert = x
	}
	if event.Runtime == nil && event.Expert == nil {
		return
	}
	if err := fn(b.ctx, event); err != nil {
		slog.Warn("StatefulSet synchronization failed", "workload", key, "error", err)
		return
	}
	b.synced[key] = stamp{s.UID, s.Generation}
}

func (b *informerBundle) appPods(ns, name string) []*v1.Pod {
	return indexedPods(b.pods, appLabel, ns+"/"+name)
}

func indexedPods(i *informer, index, key string) []*v1.Pod {
	items, _ := i.GetIndexer().ByIndex(index, key)
	pods := make([]*v1.Pod, len(items))
	for k, v := range items {
		pods[k] = v.(*v1.Pod)
	}
	return pods
}

func (g *Gateway) events(ctx context.Context, env *domain.Environment, ns string) ([]*events.Event, error) {
	if b := g.Informers.bundle(env); b != nil && b.events.live() {
		items, e := b.events.GetIndexer().ByIndex(cache.NamespaceIndex, ns)
		if e == nil {
			out := make([]*events.Event, len(items))
			for i, obj := range items {
				out[i] = obj.(*events.Event)
			}
			return out, nil
		}
	}
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	list, e := c.Kube.EventsV1().Events(ns).List(ctx, meta.ListOptions{})
	if e != nil {
		return nil, e
	}
	out := make([]*events.Event, len(list.Items))
	for i := range list.Items {
		out[i] = &list.Items[i]
	}
	return out, nil
}
