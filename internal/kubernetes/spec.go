package kubernetes

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	apps "k8s.io/api/apps/v1"
	"k8s.io/api/core/v1"
	scheduling "k8s.io/api/scheduling/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func applicationContainer(s *apps.StatefulSet) *v1.Container {
	if s == nil {
		return nil
	}
	cs := s.Spec.Template.Spec.Containers
	for i := range cs {
		if cs[i].Name == s.Name || len(cs) == 1 {
			return &cs[i]
		}
	}
	return nil
}

func containerImage(s *apps.StatefulSet) string {
	if c := applicationContainer(s); c != nil {
		return c.Image
	}
	if s != nil && len(s.Spec.Template.Spec.Containers) > 0 {
		return s.Spec.Template.Spec.Containers[0].Image
	}
	return ""
}

var number = regexp.MustCompile(`^\d+(\.\d+)?$`)

func mergeResources(old v1.ResourceRequirements, s domain.RuntimeEnvironmentConfig) (v1.ResourceRequirements, error) {
	r := old.DeepCopy()
	for _, field := range []struct {
		list *v1.ResourceList
		key  v1.ResourceName
		raw  string
	}{
		{&r.Requests, v1.ResourceCPU, s.CPURequest},
		{&r.Requests, v1.ResourceMemory, s.MemoryRequest},
		{&r.Limits, v1.ResourceCPU, s.CPULimit},
		{&r.Limits, v1.ResourceMemory, s.MemoryLimit},
	} {
		raw := strings.TrimSpace(field.raw)
		if raw == "" {
			delete(*field.list, field.key)
			if len(*field.list) == 0 {
				*field.list = nil
			}
			continue
		}
		if field.key == v1.ResourceMemory && number.MatchString(raw) {
			raw += "Mi"
		}
		q, e := resource.ParseQuantity(raw)
		if e != nil {
			return old, fmt.Errorf("invalid %s quantity %q: %w", field.key, raw, e)
		}
		if *field.list == nil {
			*field.list = v1.ResourceList{}
		}
		(*field.list)[field.key] = q
	}
	return *r, nil
}

func cpuCores(l v1.ResourceList) string {
	q, ok := l[v1.ResourceCPU]
	if !ok {
		return ""
	}
	s := q.DeepCopy()
	raw := s.AsDec().String()
	if strings.Contains(raw, ".") {
		raw = strings.TrimRight(strings.TrimRight(raw, "0"), ".")
	}
	return raw
}

func memoryMi(l v1.ResourceList) string {
	q, ok := l[v1.ResourceMemory]
	if !ok {
		return ""
	}
	if q.Sign() <= 0 {
		return "0"
	}
	return strconv.FormatInt(max(1, int64(math.Round(q.AsApproximateFloat64()/(1<<20)))), 10)
}

func RuntimeSpecFromStatefulSet(env string, s *apps.StatefulSet) *domain.RuntimeEnvironmentConfig {
	c := applicationContainer(s)
	if c == nil {
		return nil
	}
	r := c.Resources
	result := &domain.RuntimeEnvironmentConfig{
		Environment:   env,
		CPURequest:    cpuCores(r.Requests),
		CPULimit:      cpuCores(r.Limits),
		MemoryRequest: memoryMi(r.Requests),
		MemoryLimit:   memoryMi(r.Limits),
	}
	if s.Spec.Replicas != nil {
		result.Replicas = ptr(int(*s.Spec.Replicas))
	}
	return result
}

type ExpertSnapshot struct {
	domain.ExpertEnvironmentConfig
	PriorityManaged  bool
	NodeNamesManaged bool
}

func ExpertConfigFromStatefulSet(env string, s *apps.StatefulSet) *ExpertSnapshot {
	if s == nil {
		return nil
	}
	p := s.Spec.Template.Spec
	priority, managed := domain.PriorityFromClassName(p.PriorityClassName)
	nodes, known := requiredNodes(p.Affinity)
	sa := cmp.Or(strings.TrimSpace(p.ServiceAccountName), p.DeprecatedServiceAccount)
	return &ExpertSnapshot{
		domain.ExpertEnvironmentConfig{
			Environment:        env,
			ServiceAccountName: domain.NormalizeServiceAccountName(sa),
			Priority:           string(priority),
			NodeNames:          nodes,
		},
		managed,
		known,
	}
}

func requiredNodes(a *v1.Affinity) ([]string, bool) {
	if a == nil || a.NodeAffinity == nil || a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution == nil {
		return []string{}, true
	}
	terms := a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
	if len(terms) == 0 {
		return []string{}, true
	}
	if len(terms) != 1 || len(terms[0].MatchFields) != 0 {
		return nil, false
	}
	expr := terms[0].MatchExpressions
	if len(expr) == 0 {
		return []string{}, true
	}
	if len(expr) != 1 || expr[0].Key != v1.LabelHostname || expr[0].Operator != v1.NodeSelectorOpIn {
		return nil, false
	}
	return domain.NormalizeNodeNames(expr[0].Values), true
}

func applyExpert(ctx context.Context, c *ClientBundle, p *v1.PodSpec, cfg domain.ExpertEnvironmentConfig) error {
	priority := domain.ParseApplicationPriority(cfg.Priority)
	name := priority.PriorityClassName()
	if name != "" {
		api := c.Kube.SchedulingV1().PriorityClasses()
		_, e := api.Get(ctx, name, meta.GetOptions{})
		if apierrors.IsNotFound(e) {
			_, e = api.Create(ctx, &scheduling.PriorityClass{
				ObjectMeta:  metadata("", name),
				Value:       priority.DefaultValue(),
				Description: "Managed by OOPS",
			}, meta.CreateOptions{})
			if apierrors.IsAlreadyExists(e) {
				e = nil
			}
		}
		if e != nil {
			return e
		}
	}
	p.ServiceAccountName = strings.TrimSpace(cfg.ServiceAccountName)
	p.DeprecatedServiceAccount = ""
	p.PriorityClassName = name
	p.Affinity = nil
	if names := domain.NormalizeNodeNames(cfg.NodeNames); len(names) > 0 {
		expr := v1.NodeSelectorRequirement{Key: v1.LabelHostname, Operator: v1.NodeSelectorOpIn, Values: names}
		selector := &v1.NodeSelector{NodeSelectorTerms: []v1.NodeSelectorTerm{{MatchExpressions: []v1.NodeSelectorRequirement{expr}}}}
		p.Affinity = &v1.Affinity{NodeAffinity: &v1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: selector}}
	}
	return nil
}

func (g *Gateway) ApplyExpertConfig(ctx context.Context, env *domain.Environment, ns, name string, cfg *domain.ExpertEnvironmentConfig) error {
	if cfg == nil {
		return nil
	}
	c, e := g.client(env)
	if e != nil {
		return e
	}
	return editWorkload(ctx, c, ns, name, false, func(s *apps.StatefulSet) error {
		setPartition(s, 0)
		x := *cfg
		x.ServiceAccountName = cmp.Or(strings.TrimSpace(x.ServiceAccountName), domain.DefaultServiceAccount)
		return applyExpert(ctx, c, &s.Spec.Template.Spec, x)
	})
}

func (g *Gateway) GetApplicationResources(ctx context.Context, env *domain.Environment, ns, name string) ([]port.ApplicationResourceView, error) {
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	out := []port.ApplicationResourceView{}
	appendView := func(kind string, obj meta.Object) error {
		obj.SetManagedFields(nil)
		data, e := yaml.Marshal(obj)
		if e != nil {
			return e
		}
		out = append(out, port.ApplicationResourceView{Kind: kind, Name: obj.GetName(), Data: string(data)})
		return nil
	}
	s, e := workload(ctx, c, ns, name)
	if e != nil {
		return nil, e
	}
	if s != nil {
		s.TypeMeta = meta.TypeMeta{Kind: "StatefulSet", APIVersion: "apps/v1"}
		if e = appendView(s.Kind, s); e != nil {
			return nil, e
		}
	}
	opts := meta.ListOptions{LabelSelector: appLabel + "=" + name}
	services, e := c.Kube.CoreV1().Services(ns).List(ctx, opts)
	if e != nil {
		return nil, e
	}
	for i := range services.Items {
		svc := &services.Items[i]
		svc.TypeMeta = meta.TypeMeta{Kind: "Service", APIVersion: "v1"}
		if e = appendView(svc.Kind, svc); e != nil {
			return nil, e
		}
	}
	if ok, _, _ := traefik(c); ok {
		routes, err := c.Dynamic.Resource(ingressRoutes).Namespace(ns).List(ctx, opts)
		if err == nil {
			for i := range routes.Items {
				if e = appendView("IngressRoute", &routes.Items[i]); e != nil {
					return nil, e
				}
			}
		}
	}
	return out, nil
}
