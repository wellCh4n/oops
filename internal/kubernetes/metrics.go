package kubernetes

import (
	"cmp"
	"context"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func (g *Gateway) GetNodes(ctx context.Context, env *domain.Environment) ([]port.NodeStatusView, error) {
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	nodes, e := c.Kube.CoreV1().Nodes().List(ctx, meta.ListOptions{})
	if e != nil {
		return nil, e
	}
	out := make([]port.NodeStatusView, 0, len(nodes.Items))
	for _, n := range nodes.Items {
		info := n.Status.NodeInfo
		v := port.NodeStatusView{
			Name:                    n.Name,
			Hostname:                cmp.Or(n.Labels[v1.LabelHostname], n.Name),
			CreationTimestamp:       timestamp(n.CreationTimestamp.Time),
			Schedulable:             ptr(!n.Spec.Unschedulable),
			KubeletVersion:          info.KubeletVersion,
			OSImage:                 info.OSImage,
			ContainerRuntimeVersion: info.ContainerRuntimeVersion,
			CPU:                     "-",
			Pods:                    "-",
			Memory:                  "-",
		}
		v.Ready = ptr(slices.ContainsFunc(n.Status.Conditions, func(cond v1.NodeCondition) bool { return cond.Type == v1.NodeReady && cond.Status == v1.ConditionTrue }))
		roles := map[string]bool{}
		for k := range n.Labels {
			if role, ok := strings.CutPrefix(k, "node-role.kubernetes.io/"); ok {
				roles[cmp.Or(role, "master")] = true
			}
		}
		v.Roles = cmp.Or(strings.Join(slices.Sorted(maps.Keys(roles)), ", "), n.Labels["kubernetes.io/role"], "-")
		for _, a := range n.Status.Addresses {
			if a.Type == v1.NodeInternalIP && a.Address != "" {
				v.InternalIP = a.Address
				break
			}
			if v.InternalIP == "" {
				v.InternalIP = a.Address
			}
		}
		v.InternalIP = cmp.Or(v.InternalIP, "-")
		alloc := n.Status.Allocatable
		if q, ok := alloc[v1.ResourceCPU]; ok {
			v.CPU = q.String()
			v.CPUAllocatableMillis = ptr(millis(alloc))
		}
		if q, ok := alloc[v1.ResourcePods]; ok {
			v.Pods = q.String()
		}
		if q, ok := alloc[v1.ResourceMemory]; ok {
			v.Memory = q.String()
			v.MemoryAllocatableBytes = ptr(memoryBytes(alloc))
			if strings.HasSuffix(v.Memory, "Ki") {
				v.Memory = strconv.FormatFloat(math.Round(q.AsApproximateFloat64()*10/(1<<20))/10, 'f', -1, 64) + " MB"
			}
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b port.NodeStatusView) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func millis(l v1.ResourceList) int64 { return int64(math.Round(l.Cpu().AsApproximateFloat64() * 1000)) }

func memoryBytes(l v1.ResourceList) int64 {
	return int64(math.Round(l.Memory().AsApproximateFloat64()))
}

type allocation [4]int64

func (a *allocation) add(b allocation) {
	for i := range a {
		a[i] += b[i]
	}
}

func allocationOf(r v1.ResourceRequirements) allocation {
	return allocation{millis(r.Requests), millis(r.Limits), memoryBytes(r.Requests), memoryBytes(r.Limits)}
}

// Scheduler accounting takes the larger of steady-state and peak init
// demand. Restartable init containers overlap all subsequent containers.
func podAllocation(p v1.PodSpec) allocation {
	var total, sidecars, peak allocation
	for _, c := range p.Containers {
		total.add(allocationOf(c.Resources))
	}
	for _, c := range p.InitContainers {
		a := allocationOf(c.Resources)
		stage := sidecars
		stage.add(a)
		if value(c.RestartPolicy) == v1.ContainerRestartPolicyAlways {
			sidecars.add(a)
			total.add(a)
		}
		for i := range peak {
			peak[i] = max(peak[i], stage[i])
		}
	}
	overhead := allocationOf(v1.ResourceRequirements{Requests: p.Overhead, Limits: p.Overhead})
	for i := range total {
		total[i] = max(total[i], peak[i])
		if total[i] > 0 {
			total[i] += overhead[i]
		}
	}
	return total
}

func (g *Gateway) GetNodeMetrics(ctx context.Context, env *domain.Environment) ([]port.NodeMetricSnapshot, error) {
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	nodes := map[string]port.NodeMetricSnapshot{}
	if c.Metrics != nil {
		list, err := c.Metrics.MetricsV1beta1().NodeMetricses().List(ctx, meta.ListOptions{})
		if err == nil {
			for _, n := range list.Items {
				nodes[n.Name] = port.NodeMetricSnapshot{
					NodeName:    n.Name,
					CPUMillis:   ptr(millis(n.Usage)),
					MemoryBytes: ptr(memoryBytes(n.Usage)),
				}
			}
		}
	}
	pods, err := c.Kube.CoreV1().Pods("").List(ctx, meta.ListOptions{FieldSelector: "status.phase!=Succeeded,status.phase!=Failed"})
	if err == nil {
		totals := map[string]allocation{}
		for _, p := range pods.Items {
			name := p.Spec.NodeName
			if terminal(&p) || name == "" {
				continue
			}
			a := totals[name]
			a.add(podAllocation(p.Spec))
			totals[name] = a
			if _, ok := nodes[name]; !ok {
				nodes[name] = port.NodeMetricSnapshot{NodeName: name}
			}
		}
		for name, n := range nodes {
			a := totals[name]
			n.CPURequestMillis = &a[0]
			n.CPULimitMillis = &a[1]
			n.MemoryRequestBytes = &a[2]
			n.MemoryLimitBytes = &a[3]
			nodes[name] = n
		}
	}
	out := make([]port.NodeMetricSnapshot, 0, len(nodes))
	for _, name := range slices.Sorted(maps.Keys(nodes)) {
		out = append(out, nodes[name])
	}
	return out, nil
}

func (g *Gateway) SetSchedulable(ctx context.Context, env *domain.Environment, name string, yes bool) error {
	c, e := g.client(env)
	if e != nil {
		return e
	}
	_, e = c.Kube.CoreV1().Nodes().Patch(ctx, name, types.MergePatchType, []byte(jsonString(object{"spec": object{"unschedulable": !yes}})), meta.PatchOptions{})
	return e
}

func (g *Gateway) GetCurrentMetrics(ctx context.Context, env *domain.Environment, ns, name string) ([]port.PodMetricSnapshot, error) {
	pods, _, e := g.pods(ctx, env, ns, name, true)
	if e != nil {
		return nil, e
	}
	out := []port.PodMetricSnapshot{}
	if len(pods) == 0 {
		return out, nil
	}
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	if c.Metrics == nil {
		return out, nil
	}
	names := map[string]bool{}
	for _, p := range pods {
		names[p.Name] = true
	}
	list, e := c.Metrics.MetricsV1beta1().PodMetricses(ns).List(ctx, meta.ListOptions{})
	if e != nil {
		return out, nil
	}
	for _, p := range list.Items {
		if !names[p.Name] {
			continue
		}
		item := port.PodMetricSnapshot{PodName: p.Name}
		for _, container := range p.Containers {
			item.CPUMillis += int64(container.Usage.Cpu().AsApproximateFloat64() * 1000)
			item.MemoryBytes += memoryBytes(container.Usage)
		}
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b port.PodMetricSnapshot) int { return strings.Compare(a.PodName, b.PodName) })
	return out, nil
}
