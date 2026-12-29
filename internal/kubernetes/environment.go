package kubernetes

import (
	"context"
	"encoding/base64"
	"slices"
	"strings"

	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/wellch4n/oops/internal/domain"
)

// Use optimistic updates for complete resources such as Secrets. A write
// must also withdraw keys that disappeared from the desired configuration.
type resourceClient[T meta.Object] interface {
	Get(context.Context, string, meta.GetOptions) (T, error)
	Create(context.Context, T, meta.CreateOptions) (T, error)
	Update(context.Context, T, meta.UpdateOptions) (T, error)
}

func save[T meta.Object](ctx context.Context, api resourceClient[T], obj T) (T, error) {
	var zero T
	var lastErr error
	for range 3 {
		old, err := api.Get(ctx, obj.GetName(), meta.GetOptions{})
		if apierrors.IsNotFound(err) {
			obj.SetResourceVersion("")
			created, createErr := api.Create(ctx, obj, meta.CreateOptions{})
			if apierrors.IsAlreadyExists(createErr) {
				lastErr = createErr
				continue
			}
			return created, createErr
		}
		if err != nil {
			return old, err
		}
		obj.SetResourceVersion(old.GetResourceVersion())
		if s, ok := any(obj).(*v1.Service); ok {
			existing := any(old).(*v1.Service)
			s.Spec.ClusterIP = existing.Spec.ClusterIP
			s.Spec.ClusterIPs = existing.Spec.ClusterIPs
			s.Spec.IPFamilies = existing.Spec.IPFamilies
			s.Spec.IPFamilyPolicy = existing.Spec.IPFamilyPolicy
		}
		updated, updateErr := api.Update(ctx, obj, meta.UpdateOptions{})
		if apierrors.IsConflict(updateErr) {
			lastErr = updateErr
			continue
		}
		return updated, updateErr
	}
	return zero, lastErr
}

func (g *Gateway) CanConnect(ctx context.Context, api *domain.KubernetesApiServer) bool {
	c, err := g.Pool.Get(api)
	if err != nil {
		return false
	}
	if ctx.Err() != nil {
		return false
	}
	if api := c.Kube.Discovery().RESTClient(); api != nil {
		return api.Get().AbsPath("/version").Do(ctx).Error() == nil
	}
	_, err = c.Kube.Discovery().ServerVersion()
	return err == nil
}

func (g *Gateway) NamespaceExists(ctx context.Context, api *domain.KubernetesApiServer, ns string) (bool, error) {
	c, e := g.Pool.Get(api)
	if e != nil {
		return false, e
	}
	_, e = c.Kube.CoreV1().Namespaces().Get(ctx, ns, meta.GetOptions{})
	return e == nil, ignoreMissing(e)
}

func (g *Gateway) CreateNamespace(ctx context.Context, api *domain.KubernetesApiServer, ns string) error {
	c, e := g.Pool.Get(api)
	if e != nil {
		return e
	}
	_, e = c.Kube.CoreV1().Namespaces().Create(ctx, &v1.Namespace{ObjectMeta: metadata("", ns)}, meta.CreateOptions{})
	return e
}

func ensureNamespace(ctx context.Context, c *ClientBundle, ns string) error {
	api := c.Kube.CoreV1().Namespaces()
	_, e := api.Get(ctx, ns, meta.GetOptions{})
	if apierrors.IsNotFound(e) {
		_, e = api.Create(ctx, &v1.Namespace{ObjectMeta: metadata("", ns)}, meta.CreateOptions{})
		if apierrors.IsAlreadyExists(e) {
			return nil
		}
	}
	return e
}

func (g *Gateway) IsImageRepositoryValid(ctx context.Context, r *domain.ImageRepository) bool {
	return r.HasCredentials() && g.ValidateImageRepo != nil && g.ValidateImageRepo(ctx, r)
}

func (g *Gateway) SyncImagePullSecret(ctx context.Context, env *domain.Environment) error {
	r := env.ImageRepository
	if env.KubernetesApiServer == nil || env.WorkNamespace == "" || !r.HasCredentials() {
		return nil
	}
	c, e := g.client(env)
	if e != nil {
		return e
	}
	auth := base64.StdEncoding.EncodeToString([]byte(r.Username + ":" + r.Password))
	raw := jsonString(map[string]any{"auths": map[string]any{r.URL: map[string]string{"username": r.Username, "password": r.Password, "auth": auth}}})
	_, e = save(ctx, c.Kube.CoreV1().Secrets(env.WorkNamespace), &v1.Secret{
		ObjectMeta: metadata(env.WorkNamespace, "dockerhub"),
		Type:       v1.SecretTypeDockerConfigJson,
		Data:       map[string][]byte{v1.DockerConfigJsonKey: []byte(raw)},
	})
	return e
}

func (g *Gateway) SyncGitCredentialSecret(ctx context.Context, env *domain.Environment) error {
	if env.KubernetesApiServer == nil || env.WorkNamespace == "" {
		return nil
	}
	c, e := g.client(env)
	if e != nil {
		return e
	}
	api := c.Kube.CoreV1().Secrets(env.WorkNamespace)
	git := env.GitCredential
	if git.IsEmpty() {
		return ignoreMissing(api.Delete(ctx, "git-credential", meta.DeleteOptions{}))
	}
	data := map[string][]byte{}
	netrc := "default"
	if strings.TrimSpace(git.Username) != "" {
		netrc += " login " + git.Username
	}
	if strings.TrimSpace(git.Password) != "" {
		netrc += " password " + git.Password
	}
	if netrc != "default" {
		data[".netrc"] = []byte(netrc + "\n")
	}
	if strings.TrimSpace(git.PrivateKey) != "" {
		data["id_rsa"] = []byte(strings.TrimSuffix(git.PrivateKey, "\n") + "\n")
	}
	_, e = save(ctx, api, &v1.Secret{ObjectMeta: metadata(env.WorkNamespace, "git-credential"), Type: v1.SecretTypeOpaque, Data: data})
	return e
}

func (g *Gateway) ListServiceAccountNames(ctx context.Context, env *domain.Environment, ns string) ([]string, error) {
	c, e := g.client(env)
	if e != nil {
		return nil, e
	}
	list, e := c.Kube.CoreV1().ServiceAccounts(ns).List(ctx, meta.ListOptions{})
	if e != nil {
		return nil, e
	}
	names := make([]string, 0, len(list.Items))
	for _, a := range list.Items {
		names = append(names, a.Name)
	}
	slices.Sort(names)
	return names, nil
}
