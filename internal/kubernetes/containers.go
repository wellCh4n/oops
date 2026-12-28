package kubernetes

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	batch "k8s.io/api/batch/v1"
	"k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

const workspace = "/workspace"

func emptyDir(name string) v1.Volume {
	return v1.Volume{Name: name, VolumeSource: v1.VolumeSource{EmptyDir: &v1.EmptyDirVolumeSource{}}}
}

func workspaceMount() v1.VolumeMount { return v1.VolumeMount{Name: "workspace", MountPath: workspace} }

func gitVolume() v1.Volume {
	return v1.Volume{
		Name: "git-secret",
		VolumeSource: v1.VolumeSource{Secret: &v1.SecretVolumeSource{
			SecretName:  "git-credential",
			Optional:    ptr(true),
			DefaultMode: ptr(int32(0600)),
			Items:       []v1.KeyToPath{{Key: ".netrc", Path: ".netrc"}, {Key: "id_rsa", Path: "id_rsa"}},
		}},
	}
}

func gitMounts() []v1.VolumeMount {
	return []v1.VolumeMount{
		{Name: "git-secret", MountPath: "/root/.netrc", SubPath: ".netrc", ReadOnly: true},
		{Name: "git-secret", MountPath: "/root/.ssh/id_rsa", SubPath: "id_rsa", ReadOnly: true},
	}
}

func escapeExpansion(s string) string {
	// kubelet turns $$ into $ and expands $(NAME). Escape complete runs,
	// including a literal $$ already present in the supplied value.
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '$' {
			b.WriteByte(s[i])
			i++
			continue
		}
		start := i
		for i < len(s) && s[i] == '$' {
			i++
		}
		b.WriteString(s[start:i])
		if i-start > 1 || i < len(s) && s[i] == '(' {
			b.WriteString(s[start:i])
		}
	}
	return b.String()
}

func shellContainer(name, image, script string) v1.Container {
	return v1.Container{
		Name:         name,
		Image:        image,
		WorkingDir:   workspace,
		Command:      []string{"sh", "-c", escapeExpansion(script)},
		VolumeMounts: []v1.VolumeMount{workspaceMount()},
	}
}

func gitFetch(image, repo, branch string, shallow bool) (v1.Container, error) {
	if strings.TrimSpace(repo) == "" {
		return v1.Container{}, errors.New("Repository URL must not be empty")
	}
	script := "git clone --progress"
	if shallow {
		script += " --depth 1"
	}
	if strings.TrimSpace(branch) != "" {
		script += " -b " + quote(branch)
	}
	script += " -- " + quote(repo) + " /workspace && echo && (git -c safe.directory=/workspace -C /workspace --no-pager log -1 --date=iso --format='commit %H%nAuthor: %an <%ae>%nDate:   %ad%n%n    %s' || true)"
	c := shellContainer("fetch", image, script)
	c.WorkingDir = ""
	c.Env = []v1.EnvVar{{
		Name:  "GIT_SSH_COMMAND",
		Value: "ssh -i /root/.ssh/id_rsa -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR",
	}}
	c.VolumeMounts = append(c.VolumeMounts, gitMounts()...)
	return c, nil
}

func (g *Gateway) fetch(ctx context.Context, p *domain.Pipeline, b *domain.ApplicationBuildConfig) (v1.Container, error) {
	cfg := g.Config.Pipeline.Image
	pc := p.PublishConfig
	if pc == nil {
		return v1.Container{}, errors.New("Pipeline is missing its publish config")
	}
	switch cmp.Or(p.PublishType, pc.Type, b.SourceType, domain.SourceTypeGit) {
	case domain.SourceTypeGit:
		return gitFetch(cfg.Clone, pc.Repository, pc.Branch, true)
	case domain.SourceTypeZip:
		if cfg.Zip == "" {
			return v1.Container{}, errors.New("ZIP source requires oops.pipeline.image.zip to be configured")
		}
		src := pc.URL
		if pc.ObjectKey != "" {
			if g.Storage == nil {
				return v1.Container{}, errors.New("ZIP source requires object storage")
			}
			var e error
			src, e = g.Storage.ResolveDownloadURL(ctx, pc.ObjectKey)
			if e != nil {
				return v1.Container{}, e
			}
		}
		if strings.TrimSpace(src) == "" {
			return v1.Container{}, errors.New("ZIP source must have a download URL")
		}
		excludes := ""
		if len(cfg.UnzipExcludes) > 0 {
			excludes = " -x"
			for _, x := range cfg.UnzipExcludes {
				excludes += " " + quote(x)
			}
		}
		return shellContainer("fetch", cfg.Zip, fmt.Sprintf(`set -e
rm -rf /workspace/* /tmp/source-download /tmp/source.zip
mkdir -p /workspace /tmp/source-download
curl -fL --connect-timeout 30 --max-time 120 -o /tmp/source.zip -- %s
[ -s /tmp/source.zip ] || { echo "Downloaded file is empty" >&2; exit 1; }
magic=$(od -A n -t x1 -N 2 /tmp/source.zip | sed 's/ //g')
[ "$magic" = 504b ] || { echo "Downloaded file is not a valid ZIP archive" >&2; exit 1; }
unzip -o /tmp/source.zip -d /tmp/source-download%s
find /tmp/source-download -mindepth 1 -maxdepth 1 ! -name '__MACOSX' ! -name '.DS_Store' > /tmp/source-entries
first_entry="$(head -n 1 /tmp/source-entries)"
if [ "$(wc -l < /tmp/source-entries)" -eq 1 ] && [ -d "$first_entry" ]; then
 cp -a "$first_entry"/. /workspace/
else
 cp -a /tmp/source-download/. /workspace/
 rm -rf /workspace/__MACOSX /workspace/.DS_Store
fi`, quote(src), excludes)), nil
	default:
		return v1.Container{}, errors.New("Unsupported build source")
	}
}

var mirrorLocation = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]*(/[a-zA-Z0-9][a-zA-Z0-9._-]*)*$`)
var cacheName = regexp.MustCompile(`^[a-z0-9]+((\.|__?|-+|/)[a-z0-9]+)*$`)
var durationPattern = regexp.MustCompile(`^([0-9]+(ns|us|µs|μs|ms|s|m|h|d))+$`)
var days = regexp.MustCompile(`[0-9]+d`)

func registryConfig(mirrors map[string]string) string {
	var b strings.Builder
	b.WriteString("unqualified-search-registries = [\"docker.io\"]\n\n")
	for _, k := range slices.Sorted(maps.Keys(mirrors)) {
		prefix, mirror := strings.TrimSpace(k), strings.TrimSpace(mirrors[k])
		if prefix == "index.docker.io" {
			prefix = "docker.io"
		}
		if !mirrorLocation.MatchString(prefix) || !mirrorLocation.MatchString(mirror) {
			continue
		}
		fmt.Fprintf(&b, "[[registry]]\nprefix = %q\nlocation = %q\n\n[[registry.mirror]]\nlocation = %q\n\n", prefix, prefix, mirror)
	}
	return base64.StdEncoding.EncodeToString([]byte(b.String()))
}

func cacheArgs(repo string, c config.PipelineCacheConfig) ([]string, error) {
	if !c.Enabled {
		return nil, nil
	}
	name := cmp.Or(strings.Trim(strings.TrimSpace(c.Repository), "/"), "oops-build-cache")
	if !cacheName.MatchString(name) {
		return nil, fmt.Errorf("Invalid pipeline cache repository %q", name)
	}
	dest := repo + "/" + name
	args := []string{"--layers", "--cache-from", dest, "--cache-to", dest}
	if ttl := strings.TrimSpace(c.TTL); ttl != "" {
		if !durationPattern.MatchString(ttl) {
			return nil, errors.New("Invalid pipeline cache TTL")
		}
		ttl = days.ReplaceAllStringFunc(ttl, func(s string) string {
			n, e := strconv.ParseInt(s[:len(s)-1], 10, 32)
			if e != nil {
				return s
			}
			return strconv.FormatInt(n*24, 10) + "h"
		})
		d, e := time.ParseDuration(ttl)
		if e != nil || d <= 0 {
			return nil, errors.New("Pipeline cache TTL must be a positive duration")
		}
		for _, unit := range []time.Duration{time.Hour, time.Minute, time.Second, time.Millisecond, time.Microsecond, time.Nanosecond} {
			if d%unit == 0 {
				ttl = strconv.FormatInt(int64(d/unit), 10) + map[time.Duration]string{
					time.Hour:        "h",
					time.Minute:      "m",
					time.Second:      "s",
					time.Millisecond: "ms",
					time.Microsecond: "us",
					time.Nanosecond:  "ns",
				}[unit]
				break
			}
		}
		args = append(args, "--cache-ttl", ttl)
	}
	return args, nil
}

const publishScript = `artifact="$1"
dockerfile="$2"
printf '%s' "$3" | base64 -d > /tmp/registries.conf
shift 3
buildah bud --storage-driver=overlay --tls-verify=false --isolation chroot --registries-conf /tmp/registries.conf ${1+"$@"} -t "$artifact" -f "$dockerfile" /workspace
buildah push --storage-driver=overlay --tls-verify=false --registries-conf /tmp/registries.conf "$artifact"
`

func (g *Gateway) buildJob(ctx context.Context, p *domain.Pipeline, app *domain.Application, b *domain.ApplicationBuildConfig, env *domain.Environment) (*batch.Job, string, error) {
	if b == nil || env.ImageRepository == nil || env.ImageRepository.URL == "" {
		return nil, "", errors.New("Build config and image repository are required")
	}
	cfg := g.Config.Pipeline
	fetch, e := g.fetch(ctx, p, b)
	if e != nil {
		return nil, "", e
	}
	steps := []v1.Container{fetch}
	file := "Dockerfile"
	if f := b.DockerFileConfig; f != nil {
		if f.Type == domain.DockerFileTypeUser {
			encoded := base64.StdEncoding.EncodeToString([]byte(f.Content))
			script := "echo 'Writing custom Dockerfile' && printf '%s' " + quote(encoded) +
				" | base64 -d > /workspace/Dockerfile && echo 'Custom Dockerfile written' && wc -c /workspace/Dockerfile"
			steps = append(steps, shellContainer("dockerfile", cfg.Image.Clone, script))
		} else if strings.TrimSpace(f.Path) != "" {
			file = f.Path
		}
	}
	if command := b.BuildCommandOf(env.Name); command != "" && b.BuildImage != "" {
		compile := shellContainer("compile", b.BuildImage, command)
		vars := []v1.EnvVar{}
		for _, v := range p.BuildVariables() {
			vars = append(vars, v1.EnvVar{Name: v.Name, Value: escapeExpansion(v.Value)})
		}
		compile.Env = append(vars, compile.Env...)
		steps = append(steps, compile)
	}
	repo := strings.TrimRight(strings.TrimPrefix(strings.TrimPrefix(env.ImageRepository.URL, "https://"), "http://"), "/")
	artifact := repo + "/" + app.Name + ":" + p.ID
	args, e := cacheArgs(repo, cfg.Cache)
	if e != nil {
		return nil, "", e
	}
	publish := v1.Container{
		Name:       "publish",
		Image:      cfg.Image.Push,
		WorkingDir: workspace,
		Command: []string{
			"sh",
			"-eu",
			"-c",
			publishScript,
			"publish",
			artifact,
			escapeExpansion(file),
			registryConfig(cfg.Image.RegistryMirrors),
		},
		SecurityContext: &v1.SecurityContext{Privileged: ptr(true)},
		Env:             []v1.EnvVar{{Name: "REGISTRY_AUTH_FILE", Value: "/var/buildah/.docker/config.json"}},
		VolumeMounts: []v1.VolumeMount{
			workspaceMount(),
			{Name: "registry-secret", MountPath: "/var/buildah/.docker", ReadOnly: true},
			{Name: "container-storage", MountPath: "/var/lib/containers"},
		},
	}
	publish.Command = append(publish.Command, args...)
	done := v1.Container{
		Name:    "done",
		Image:   "busybox:1.36.1",
		Command: []string{"sh", "-c", `printf '%s\n' "$@"`, "done", "Build succeeded", "Artifact: " + artifact},
	}
	for _, v := range p.BuildVariables() {
		arg := v.Name + "=" + escapeExpansion(v.Value)
		publish.Command = append(publish.Command, "--build-arg", arg)
		done.Command = append(done.Command, arg)
	}
	steps = append(steps, publish)
	m := metadata(env.WorkNamespace, p.JobName())
	m.Labels = map[string]string{
		typeLabel:                        "PIPELINE",
		pipelineLabel:                    p.ID,
		"oops.pipeline.name":             m.Name,
		"oops.pipeline.application.name": app.Name,
	}
	pod := v1.PodSpec{
		InitContainers: steps,
		Containers:     []v1.Container{done},
		RestartPolicy:  v1.RestartPolicyNever,
		TopologySpreadConstraints: []v1.TopologySpreadConstraint{{
			MaxSkew:           1,
			TopologyKey:       v1.LabelHostname,
			WhenUnsatisfiable: v1.ScheduleAnyway,
			LabelSelector:     &meta.LabelSelector{MatchLabels: map[string]string{typeLabel: "PIPELINE"}},
		}},
		Volumes: []v1.Volume{
			emptyDir("workspace"),
			gitVolume(),
			emptyDir("container-storage"),
			{
				Name: "registry-secret",
				VolumeSource: v1.VolumeSource{Secret: &v1.SecretVolumeSource{
					SecretName: "dockerhub",
					Optional:   ptr(true),
					Items:      []v1.KeyToPath{{Key: v1.DockerConfigJsonKey, Path: "config.json"}},
				}},
			},
		},
	}
	job := &batch.Job{
		ObjectMeta: m,
		Spec: batch.JobSpec{
			BackoffLimit:            ptr(int32(0)),
			ActiveDeadlineSeconds:   ptr(int64(7200)),
			TTLSecondsAfterFinished: ptr(int32(259200)),
			Template:                v1.PodTemplateSpec{ObjectMeta: meta.ObjectMeta{Labels: m.Labels}, Spec: pod},
		},
	}
	return job, artifact, nil
}

// quote is for literal shell arguments in generated scripts. Pod exec paths
// use positional parameters and never pass through shell interpolation.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
