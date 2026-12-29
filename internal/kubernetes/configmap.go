package kubernetes

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	apps "k8s.io/api/apps/v1"
	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/k8smeta"
	"github.com/wellch4n/oops/internal/port"
)

const (
	mountsKey     = "oops.mounts"
	configMetaKey = "oops.config-meta"
)

type configMeta struct {
	Group   string `json:"group,omitempty"`
	Comment string `json:"comment,omitempty"`
	Order   *int   `json:"order,omitempty"`
}

func annotation[T any](m meta.ObjectMeta, key string) map[string]T {
	var v map[string]T
	if json.Unmarshal([]byte(m.Annotations[key]), &v) != nil {
		return nil
	}
	return v
}

type configEntry struct {
	port.ConfigMapItem
	order int
}

func readConfig(ctx context.Context, c *ClientBundle, ns, name string, files bool) ([]configEntry, error) {
	var out []configEntry
	add := func(m meta.ObjectMeta, data map[string]string, secret bool) {
		info := annotation[configMeta](m, configMetaKey)
		var mounts map[string]string
		if files {
			mounts = annotation[string](m, mountsKey)
		}
		for key, v := range data {
			item := info[key]
			index := math.MaxInt
			if item.Order != nil {
				index = *item.Order
			}
			out = append(out, configEntry{
				port.ConfigMapItem{
					Key:       key,
					Value:     v,
					Secret:    secret,
					Group:     item.Group,
					Comment:   item.Comment,
					MountPath: mounts[key],
					Order:     item.Order,
				},
				index,
			})
		}
	}
	cm, e := c.Kube.CoreV1().ConfigMaps(ns).Get(ctx, name, meta.GetOptions{})
	if e == nil {
		add(cm.ObjectMeta, cm.Data, false)
	} else if !apierrors.IsNotFound(e) {
		return nil, e
	}
	s, e := c.Kube.CoreV1().Secrets(ns).Get(ctx, name, meta.GetOptions{})
	if e == nil {
		d := map[string]string{}
		for k, v := range s.Data {
			d[k] = string(v)
		}
		add(s.ObjectMeta, d, true)
	} else if !apierrors.IsNotFound(e) {
		return nil, e
	}
	return out, nil
}

func (g *Gateway) GetConfigMaps(ctx context.Context, env *domain.Environment, ns, name string) ([]port.ConfigMapItem, error) {
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	entries, e := readConfig(ctx, c, ns, name, false)
	if e != nil {
		return nil, e
	}
	files, e := readConfig(ctx, c, ns, name+".files", true)
	if e != nil {
		return nil, e
	}
	entries = append(entries, files...)
	slices.SortFunc(entries, func(a, b configEntry) int {
		return cmp.Or(cmp.Compare(a.order, b.order), strings.Compare(a.Key, b.Key))
	})
	items := make([]port.ConfigMapItem, len(entries))
	for i, v := range entries {
		items[i] = v.ConfigMapItem
	}
	return items, nil
}

func owner(s *apps.StatefulSet) []meta.OwnerReference {
	if s == nil {
		return nil
	}
	return []meta.OwnerReference{*meta.NewControllerRef(s, apps.SchemeGroupVersion.WithKind("StatefulSet"))}
}

func (g *Gateway) UpdateConfigMap(ctx context.Context, env *domain.Environment, ns, name string, items []port.UpdateConfigMapCommand) error {
	c, e := g.client(env)
	if e != nil {
		return e
	}
	if e = ensureNamespace(ctx, c, ns); e != nil {
		return e
	}
	sts, e := workload(ctx, c, ns, name)
	if e != nil {
		return e
	}
	for _, file := range []bool{false, true} {
		target := name
		if file {
			target += ".files"
		}
		for _, secret := range []bool{false, true} {
			data := map[string]string{}
			mounts := map[string]string{}
			info := map[string]configMeta{}
			for i, item := range items {
				mount := strings.TrimSpace(item.MountPath)
				if secret != item.Secret || file != (mount != "") {
					continue
				}
				data[item.Key] = item.Value
				if file {
					mounts[item.Key] = mount
				}
				info[item.Key] = configMeta{strings.TrimSpace(item.Group), strings.TrimSpace(item.Comment), &i}
			}
			m := metadata(ns, target)
			m.OwnerReferences = owner(sts)
			m.Annotations = map[string]string{}
			if len(mounts) > 0 {
				m.Annotations[mountsKey] = jsonString(mounts)
			}
			if len(info) > 0 {
				m.Annotations[configMetaKey] = jsonString(info)
			}
			if secret {
				api := c.Kube.CoreV1().Secrets(ns)
				if len(data) == 0 {
					e = ignoreMissing(api.Delete(ctx, target, meta.DeleteOptions{}))
				} else {
					d := map[string][]byte{}
					for k, v := range data {
						d[k] = []byte(v)
					}
					_, e = save(ctx, api, &v1.Secret{ObjectMeta: m, Type: v1.SecretTypeOpaque, Data: d})
				}
			} else {
				api := c.Kube.CoreV1().ConfigMaps(ns)
				if file && len(data) == 0 {
					e = ignoreMissing(api.Delete(ctx, target, meta.DeleteOptions{}))
				} else {
					_, e = save(ctx, api, &v1.ConfigMap{ObjectMeta: m, Data: data})
				}
			}
			if e != nil {
				return e
			}
		}
	}
	return nil
}

func injectConfig(ctx context.Context, c *ClientBundle, ns, name string, pod *v1.PodSpec) error {
	main := &pod.Containers[0]
	ref := v1.LocalObjectReference{Name: name}
	main.EnvFrom = []v1.EnvFromSource{
		{ConfigMapRef: &v1.ConfigMapEnvSource{LocalObjectReference: ref, Optional: ptr(true)}},
		{SecretRef: &v1.SecretEnvSource{LocalObjectReference: ref, Optional: ptr(true)}},
	}
	files := name + ".files"
	items, e := readConfig(ctx, c, ns, files, true)
	if e != nil {
		return e
	}
	// Stable ordering prevents identical deploys creating new revisions.
	slices.SortFunc(items, func(a, b configEntry) int {
		if a.Secret != b.Secret {
			if a.Secret {
				return 1
			}
			return -1
		}
		return strings.Compare(a.Key, b.Key)
	})
	for _, item := range items {
		mount := strings.TrimSpace(item.MountPath)
		if mount == "" {
			continue
		}
		file := path.Base(mount)
		keys := []v1.KeyToPath{{Key: item.Key, Path: file}}
		prefix := "config"
		vol := v1.Volume{}
		if item.Secret {
			prefix = "secret"
			vol.Secret = &v1.SecretVolumeSource{SecretName: files, Items: keys}
		} else {
			vol.ConfigMap = &v1.ConfigMapVolumeSource{LocalObjectReference: v1.LocalObjectReference{Name: files}, Items: keys}
		}
		vol.Name = fmt.Sprintf("%s-%s-%d", prefix, k8smeta.SanitizeDNSLabel(item.Key, 50), len(pod.Volumes))
		pod.Volumes = append(pod.Volumes, vol)
		main.VolumeMounts = append(main.VolumeMounts, v1.VolumeMount{Name: vol.Name, MountPath: mount, SubPath: file, ReadOnly: true})
	}
	return nil
}
