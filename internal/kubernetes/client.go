package kubernetes

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	utilnet "k8s.io/apimachinery/pkg/util/net"
	"k8s.io/client-go/dynamic"
	kube "k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	metricsv "k8s.io/metrics/pkg/client/clientset/versioned"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

// ClientBundle owns one transport. Streaming clients never share connection
// pools with ordinary requests or informers.
type ClientBundle struct {
	Config    *rest.Config
	Kube      kube.Interface
	Dynamic   dynamic.Interface
	Metrics   metricsv.Interface
	transport *http.Transport
	cancel    context.CancelFunc
}

func (c *ClientBundle) Close() error {
	if c.cancel != nil {
		c.cancel()
	}
	if c.transport != nil {
		c.transport.CloseIdleConnections()
	}
	return nil
}

type translatingTransport struct {
	http.RoundTripper
	lifetime context.Context
}

type responseBody struct {
	io.ReadCloser
	done func()
}

func (b *responseBody) Close() error { defer b.done(); return b.ReadCloser.Close() }

func (t translatingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.lifetime.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(req.Context())
	stop := context.AfterFunc(t.lifetime, cancel)
	done := func() { stop(); cancel() }
	r, e := t.RoundTripper.RoundTrip(req.WithContext(ctx))
	if e != nil {
		done()
		if errors.Is(e, context.Canceled) && !errors.Is(e, context.DeadlineExceeded) {
			return nil, e
		}
		return nil, apperr.EnvironmentUnreachable("Failed to reach Kubernetes API server: "+e.Error(), e)
	}
	if translated := translateStatusError(r); translated != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
		_ = r.Body.Close()
		done()
		return nil, translated
	}
	r.Body = &responseBody{r.Body, done}
	return r, nil
}

func translateStatusError(r *http.Response) error {
	switch {
	case r.StatusCode == http.StatusUnauthorized:
		return apperr.EnvironmentUnreachable("Kubernetes API authentication failed (HTTP 401). Please verify the environment's API token.", nil)
	case r.StatusCode == http.StatusForbidden:
		return apperr.EnvironmentUnreachable("Kubernetes API access forbidden (HTTP 403). Please verify the service account RBAC permissions.", nil)
	case r.StatusCode == http.StatusTooManyRequests || r.StatusCode >= http.StatusInternalServerError:
		return apperr.EnvironmentUnreachable(fmt.Sprintf("Kubernetes API server returned HTTP %d. Please retry later.", r.StatusCode), nil)
	default:
		return nil
	}
}

func NewDirectClient(api *domain.KubernetesApiServer) (*ClientBundle, error) {
	return newClient(api, 0)
}

func newClient(api *domain.KubernetesApiServer, timeout time.Duration) (*ClientBundle, error) {
	if api == nil || strings.TrimSpace(api.URL) == "" {
		return nil, apperr.EnvironmentUnreachable("Kubernetes API server is not configured", nil)
	}
	cfg := &rest.Config{
		Host:            api.URL,
		BearerToken:     api.Token,
		TLSClientConfig: rest.TLSClientConfig{Insecure: true},
		Timeout:         timeout,
		QPS:             50,
		Burst:           100,
	}
	tr := utilnet.SetTransportDefaults(&http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		MaxIdleConns:        100,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	})
	if timeout > 0 {
		tr.ResponseHeaderTimeout = 30 * time.Second
	}
	lifetime, cancel := context.WithCancel(context.Background())
	rt, err := rest.HTTPWrappersForConfig(cfg, translatingTransport{tr, lifetime})
	defer func() {
		if err != nil {
			cancel()
		}
	}()
	if err != nil {
		return nil, err
	}
	h := &http.Client{Transport: rt, Timeout: timeout}
	c := &ClientBundle{Config: cfg, transport: tr, cancel: cancel}
	if c.Kube, err = kube.NewForConfigAndClient(cfg, h); err != nil {
		return nil, err
	}
	if c.Dynamic, err = dynamic.NewForConfigAndClient(cfg, h); err != nil {
		return nil, err
	}
	if c.Metrics, err = metricsv.NewForConfigAndClient(cfg, h); err != nil {
		return nil, err
	}
	return c, nil
}

type pooledClient struct {
	client   *ClientBundle
	lastUsed time.Time
}

type ClientPool struct {
	mu      sync.Mutex
	clients map[string]pooledClient
	stop    chan struct{}
	factory func(*domain.KubernetesApiServer, time.Duration) (*ClientBundle, error)
}

func NewClientPool() *ClientPool {
	p := &ClientPool{clients: make(map[string]pooledClient), stop: make(chan struct{}), factory: newClient}
	go func() {
		tick := time.NewTicker(time.Minute)
		defer tick.Stop()
		for {
			select {
			case <-p.stop:
				return
			case now := <-tick.C:
				p.evict(now)
			}
		}
	}()
	return p
}

const idleTTL = 10 * time.Minute

func (p *ClientPool) evict(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, item := range p.clients {
		if now.Sub(item.lastUsed) >= idleTTL {
			item.client.Close()
			delete(p.clients, key)
		}
	}
}

func (p *ClientPool) Get(api *domain.KubernetesApiServer) (*ClientBundle, error) {
	if api == nil {
		return nil, apperr.EnvironmentUnreachable("Kubernetes API server is not configured", nil)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.clients == nil {
		return nil, errors.New("Kubernetes client pool is closed")
	}
	key := api.URL + "|" + api.Token
	item, ok := p.clients[key]
	if !ok || time.Since(item.lastUsed) >= idleTTL {
		if ok {
			item.client.Close()
			delete(p.clients, key)
		}
		c, err := p.factory(api, 10*time.Second)
		if err != nil {
			return nil, err
		}
		item.client = c
	}
	item.lastUsed = time.Now()
	p.clients[key] = item
	return item.client, nil
}

func (p *ClientPool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.clients != nil {
		close(p.stop)
		for _, item := range p.clients {
			item.client.Close()
		}
		p.clients = nil
	}
	return nil
}

type ImageRepoValidator func(context.Context, *domain.ImageRepository) bool

// DownloadURLResolver resolves a ZIP source key into a downloadable URL for build pods.
type DownloadURLResolver interface {
	ResolveDownloadURL(ctx context.Context, repository string) (string, error)
}

// Gateway provides Kubernetes cluster operations for builds, deployments,
// runtime management, logs, exec terminals, pod files, and IDEs.
type Gateway struct {
	Pool              *ClientPool
	Informers         *InformerManager
	Config            config.OopsConfig
	Storage           DownloadURLResolver
	ValidateImageRepo ImageRepoValidator
}

// NewGateway starts informers lazily. Call Informers.Reconcile at startup
// to monitor changes in environments that have not served a request yet.
// The caller owns pool and closes it after closing the gateway.
func NewGateway(pool *ClientPool, cfg config.OopsConfig, storage DownloadURLResolver, validate ImageRepoValidator) *Gateway {
	return &Gateway{
		Pool:              pool,
		Informers:         NewInformerManager(pool),
		Config:            cfg,
		Storage:           storage,
		ValidateImageRepo: validate,
	}
}

func (g *Gateway) SetOnStatefulSetSync(fn StatefulSetSyncFunc) { g.Informers.SetOnStatefulSetSync(fn) }

func (g *Gateway) InvalidateEnvironment(name string) { g.Informers.InvalidateEnvironment(name) }

func (g *Gateway) Close() error { return g.Informers.Close() }

func (g *Gateway) client(env *domain.Environment) (*ClientBundle, error) {
	return g.Pool.Get(env.KubernetesApiServer)
}

func (g *Gateway) direct(env *domain.Environment) (*ClientBundle, error) {
	return g.Pool.factory(env.KubernetesApiServer, 0)
}

func ptr[T any](v T) *T { return &v }

func value[T any](p *T) T {
	if p != nil {
		return *p
	}
	var zero T
	return zero
}

func ignoreMissing(e error) error {
	if apierrors.IsNotFound(e) {
		return nil
	}
	return e
}

func metadata(ns, name string) meta.ObjectMeta { return meta.ObjectMeta{Namespace: ns, Name: name} }

const (
	appLabel       = "oops.app.name"
	typeLabel      = "oops.type"
	pipelineLabel  = "oops.pipeline.id"
	revisionLabel  = "controller-revision-hash"
	rolloutStarted = "oops.rollout.started-at"
)

func appLabels(name string) map[string]string {
	return map[string]string{appLabel: name, typeLabel: "APPLICATION"}
}

func appOptions(name string) meta.ListOptions {
	return meta.ListOptions{LabelSelector: labels.Set(appLabels(name)).String()}
}

func jsonString(v any) string { b, _ := json.Marshal(v); return string(b) }
