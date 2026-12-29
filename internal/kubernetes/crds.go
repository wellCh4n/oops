package kubernetes

import (
	"context"
	"errors"
	"strings"

	apps "k8s.io/api/apps/v1"
	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/wellch4n/oops/internal/domain"
)

var (
	traefikVersion = schema.GroupVersion{Group: "traefik.io", Version: "v1alpha1"}
	ingressRoutes  = traefikVersion.WithResource("ingressroutes")
	middlewares    = traefikVersion.WithResource("middlewares")
)

const redirectName = "oops-redirect-https"

type object = map[string]any

func traefik(c *ClientBundle) (routes, middleware bool, err error) {
	resources, e := c.Kube.Discovery().ServerResourcesForGroupVersion(traefikVersion.String())
	if e != nil {
		return false, false, ignoreMissing(e)
	}
	if resources != nil {
		for _, v := range resources.APIResources {
			switch v.Name {
			case ingressRoutes.Resource:
				routes = true
			case middlewares.Resource:
				middleware = true
			}
		}
	}
	return
}

func crd(m meta.ObjectMeta, kind string, spec object) *unstructured.Unstructured {
	o := &unstructured.Unstructured{Object: object{"apiVersion": traefikVersion.String(), "kind": kind, "spec": spec}}
	o.SetName(m.Name)
	o.SetNamespace(m.Namespace)
	o.SetLabels(m.Labels)
	o.SetOwnerReferences(m.OwnerReferences)
	return o
}

func route(m meta.ObjectMeta, host, target, entry string, portNumber int64, tlsConfig object, mw []string, ide bool) *unstructured.Unstructured {
	rule := object{
		"kind":     "Rule",
		"match":    "Host(\x60" + host + "\x60)",
		"services": []any{object{"name": target, "port": portNumber}},
	}
	if ide {
		rule["syntax"] = "v3"
		rule["match"] = "Host(\x60" + host + "\x60) || HostRegexp(\x60^[0-9]+-" + strings.ReplaceAll(host, ".", "\\.") + "$\x60)"
	}
	if len(mw) > 0 {
		refs := []any{}
		for _, name := range mw {
			refs = append(refs, object{"name": name})
		}
		rule["middlewares"] = refs
	}
	spec := object{"entryPoints": []any{entry}, "routes": []any{rule}}
	if tlsConfig != nil {
		spec["tls"] = tlsConfig
	}
	return crd(m, "IngressRoute", spec)
}

func saveCRD(ctx context.Context, api dynamic.ResourceInterface, obj *unstructured.Unstructured) error {
	current, e := api.Get(ctx, obj.GetName(), meta.GetOptions{})
	if apierrors.IsNotFound(e) {
		_, e = api.Create(ctx, obj, meta.CreateOptions{})
		return e
	}
	if e != nil {
		return e
	}
	obj.SetResourceVersion(current.GetResourceVersion())
	_, e = api.Update(ctx, obj, meta.UpdateOptions{})
	return e
}

func (g *Gateway) tlsConfig(ctx context.Context, c *ClientBundle, ns, host string, domains []*domain.Domain) (object, error) {
	d := domain.FindBestDomainMatch(host, domains)
	if d == nil || value(d.CertMode) != domain.DomainCertModeUploaded || strings.TrimSpace(value(d.CertPEM)) == "" || strings.TrimSpace(value(d.KeyPEM)) == "" {
		return object{"certResolver": g.Config.Ingress.CertResolver}, nil
	}
	name := "domain-" + strings.ReplaceAll(d.Host, ".", "-")
	data := map[string][]byte{v1.TLSCertKey: []byte(*d.CertPEM), v1.TLSPrivateKeyKey: []byte(*d.KeyPEM)}
	var err error
	for range 3 {
		_, err = save(ctx, c.Kube.CoreV1().Secrets(ns), &v1.Secret{ObjectMeta: metadata(ns, name), Type: v1.SecretTypeTLS, Data: data})
		if err == nil {
			return object{"secretName": name}, nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, err
}

func prune(ctx context.Context, api dynamic.ResourceInterface, opts meta.ListOptions, keep map[string]bool) error {
	list, e := api.List(ctx, opts)
	if e != nil {
		return e
	}
	for _, item := range list.Items {
		if name := item.GetName(); !keep[name] {
			if e = ignoreMissing(api.Delete(ctx, name, meta.DeleteOptions{})); e != nil {
				return e
			}
		}
	}
	return nil
}

func (g *Gateway) applyRoutes(ctx context.Context, c *ClientBundle, s *apps.StatefulSet, hosts []domain.ServiceEnvironmentConfig, domains []*domain.Domain) error {
	ok, hasMW, e := traefik(c)
	if e != nil || !ok {
		return e
	}
	ns, name := s.Namespace, s.Name
	routes := c.Dynamic.Resource(ingressRoutes).Namespace(ns)
	mw := c.Dynamic.Resource(middlewares).Namespace(ns)
	secrets := c.Kube.CoreV1().Secrets(ns)
	keep, auth := map[string]bool{}, map[string]bool{}
	for _, h := range hosts {
		if h.Host == "" {
			continue
		}
		suffix := strings.ReplaceAll(h.Host, ".", "-")
		m := metadata(ns, name+"-http-"+suffix)
		m.Labels = appLabels(name)
		m.OwnerReferences = owner(s)
		var serve []string
		if h.BasicAuthConfigured() {
			if !hasMW {
				return errors.New("Traefik Middleware CRD is required for basic authentication")
			}
			a := m
			a.Name = name + "-basic-auth-" + suffix
			a.Labels = appLabels(name)
			a.Labels["oops.resource"] = "basic-auth"
			_, e = save(ctx, secrets, &v1.Secret{
				ObjectMeta: a,
				Type:       v1.SecretTypeOpaque,
				Data:       map[string][]byte{"users": []byte(h.BasicAuthUsername + ":" + h.BasicAuthPasswordHash)},
			})
			if e != nil {
				return e
			}
			if e = saveCRD(ctx, mw, crd(a, "Middleware", object{"basicAuth": object{"secret": a.Name}})); e != nil {
				return e
			}
			auth[a.Name] = true
			serve = []string{a.Name}
		}
		web := serve
		if h.IsHTTPS() {
			if !hasMW {
				return errors.New("Traefik Middleware CRD is required for HTTPS redirect")
			}
			if _, e = mw.Get(ctx, redirectName, meta.GetOptions{}); apierrors.IsNotFound(e) {
				_, e = mw.Create(ctx, crd(metadata(ns, redirectName), "Middleware", object{"redirectScheme": object{"scheme": "https", "permanent": true}}), meta.CreateOptions{})
				if apierrors.IsAlreadyExists(e) {
					e = nil
				}
			}
			if e != nil {
				return e
			}
			web = []string{redirectName}
			secure := m
			secure.Name = name + "-https-" + suffix
			tlsConfig, err := g.tlsConfig(ctx, c, ns, h.Host, domains)
			if err != nil {
				return err
			}
			if e = saveCRD(ctx, routes, route(secure, h.Host, name, "websecure", 80, tlsConfig, serve, false)); e != nil {
				return e
			}
			keep[secure.Name] = true
		}
		if e = saveCRD(ctx, routes, route(m, h.Host, name, "web", 80, nil, web, false)); e != nil {
			return e
		}
		keep[m.Name] = true
	}
	opts := meta.ListOptions{LabelSelector: appLabel + "=" + name}
	if e = prune(ctx, routes, opts, keep); e != nil {
		return e
	}
	opts.LabelSelector += ",oops.resource=basic-auth"
	if hasMW {
		if e = prune(ctx, mw, opts, auth); e != nil {
			return e
		}
	}
	list, e := secrets.List(ctx, opts)
	if e != nil {
		return e
	}
	for _, a := range list.Items {
		if !auth[a.Name] {
			if e = ignoreMissing(secrets.Delete(ctx, a.Name, meta.DeleteOptions{})); e != nil {
				return e
			}
		}
	}
	return nil
}
