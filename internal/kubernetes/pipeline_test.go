package kubernetes

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"

	batch "k8s.io/api/batch/v1"
	"k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	kt "k8s.io/client-go/testing"

	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type zipStore struct{ port.ObjectStorage }

func (zipStore) ResolveDownloadURL(ctx context.Context, key string) (string, error) {
	return "https://files/" + key + "?sig=one&two", nil
}

func TestBuildContainers(t *testing.T) {
	g, env, c := setup(t)
	ctx := t.Context()
	g.Config.Pipeline.Image.RegistryMirrors = map[string]string{"index.docker.io": "mirror.local", "bad": "not valid"}
	g.Config.Pipeline.Cache = config.PipelineCacheConfig{Enabled: true, Repository: "/shared/cache/", TTL: "7d"}
	p := &domain.Pipeline{
		ID:              "123",
		ApplicationName: "shop",
		PublishType:     domain.SourceTypeGit,
		PublishConfig:   &domain.PublishConfig{Repository: "https://git/repo.git", Branch: "feature's"},
		BuildConfig:     &domain.PipelineBuildConfig{BuildVariables: []domain.BuildVariable{{Name: "GREETING", Value: "hi $(NAME)\nnext"}, {Name: "PRICE", Value: "$$"}}},
	}
	b := &domain.ApplicationBuildConfig{
		BuildImage:         "build",
		DockerFileConfig:   &domain.DockerFileConfig{Type: domain.DockerFileTypeUser, Content: "FROM scratch"},
		EnvironmentConfigs: []domain.BuildEnvironmentConfig{{Environment: "prod", BuildCommand: "make", BuildVariables: []domain.BuildVariable{{Name: "OTHER"}}}},
	}
	app := &domain.Application{Name: "shop"}
	submission, e := g.Submit(ctx, p, app, b, env)
	check(t, e)
	equal(t, submission.Artifact, "repo.local/team/shop:123")
	j, e := c.Kube.BatchV1().Jobs("work").Get(ctx, p.JobName(), meta.GetOptions{})
	check(t, e)
	ps := j.Spec.Template.Spec
	equal(t, *j.Spec.BackoffLimit, 0)
	equal(t, *j.Spec.ActiveDeadlineSeconds, 7200)
	equal(t, len(ps.InitContainers), 4)
	for i, name := range []string{"fetch", "dockerfile", "compile", "publish"} {
		equal(t, ps.InitContainers[i].Name, name)
	}
	fetch, docker, compile, publish := ps.InitContainers[0], ps.InitContainers[1], ps.InitContainers[2], ps.InitContainers[3]
	equal(t, len(fetch.Env), 1)
	equal(t, fetch.Env[0].Name, "GIT_SSH_COMMAND")
	for _, s := range []string{"--depth 1", "&& (git -c safe.directory=/workspace", "|| true)", `'feature'\''s'`} {
		equal(t, strings.Contains(fetch.Command[2], s), true)
	}
	equal(t, strings.Contains(docker.Command[2], base64.StdEncoding.EncodeToString([]byte("FROM scratch"))), true)
	equal(t, len(compile.Env), 2)
	equal(t, compile.Env[0].Value, "hi $$(NAME)\nnext")
	equal(t, compile.Env[1].Value, "$$$$")
	equal(t, len(publish.Env), 1)
	equal(t, publish.Env[0].Name, "REGISTRY_AUTH_FILE")
	equal(t, *publish.SecurityContext.Privileged, true)
	equal(t, strings.Count(publish.Command[3], "--storage-driver=overlay"), 2)
	equal(t, strings.Contains(publish.Command[3], `${1+"$@"}`), true)
	equal(t, publish.VolumeMounts[2].MountPath, "/var/lib/containers")
	equal(t, strings.Contains(publish.Command[3], "GREETING"), false)
	equal(t, strings.Join(publish.Command[8:], " "), "--layers --cache-from repo.local/team/shared/cache --cache-to repo.local/team/shared/cache --cache-ttl 168h --build-arg GREETING=hi $$(NAME)\nnext --build-arg PRICE=$$$$")
	conf, e := base64.StdEncoding.DecodeString(publish.Command[7])
	check(t, e)
	equal(t, strings.Contains(string(conf), "mirror.local"), true)
	equal(t, strings.Contains(string(conf), "bad"), false)
	done := ps.Containers[0]
	equal(t, done.Name, "done")
	equal(t, len(done.Env), 0)
	equal(t, slices.Contains(done.Command, "PRICE=$$$$"), true)
	g.Storage = zipStore{}
	g.Config.Pipeline.Image.UnzipExcludes = []string{"node_modules/*", ".git/*"}
	p.PublishType = domain.SourceTypeZip
	p.PublishConfig = &domain.PublishConfig{ObjectKey: "key"}
	p.BuildConfig = nil
	g.Config.Pipeline.Cache.Enabled = false
	j, _, e = g.buildJob(ctx, p, app, &domain.ApplicationBuildConfig{}, env)
	check(t, e)
	init := j.Spec.Template.Spec.InitContainers
	equal(t, len(init), 2)
	equal(t, len(init[1].Command), 8)
	for _, s := range []string{"curl -fL", "'https://files/key?sig=one&two'", "-x 'node_modules/*' '.git/*'"} {
		equal(t, strings.Contains(init[0].Command[2], s), true)
	}
}

func TestEscapeExpansion(t *testing.T) {
	for input, want := range map[string]string{
		"$FOO":           "$FOO",
		"price$":         "price$",
		"$(FOO)":         "$$(FOO)",
		"$$(FOO)":        "$$$$(FOO)",
		"$$$(FOO)":       "$$$$$$(FOO)",
		"$$FOO":          "$$$$FOO",
		"a$(B)c$$(D)e$f": "a$$(B)c$$$$(D)e$f",
	} {
		equal(t, escapeExpansion(input), want)
	}
}

func TestCacheValidation(t *testing.T) {
	for _, name := range []string{"Bad", "repo:tag", "a..b", "a___b", "a//b", "registry/../x"} {
		if _, e := cacheArgs("registry", config.PipelineCacheConfig{Enabled: true, Repository: name}); e == nil {
			t.Fatal(name)
		}
	}
	for _, ttl := range []string{"0h", "-1s", "foo", "123456789000h"} {
		if _, e := cacheArgs("registry", config.PipelineCacheConfig{Enabled: true, TTL: ttl}); e == nil {
			t.Fatal(ttl)
		}
	}
	args, e := cacheArgs("registry", config.PipelineCacheConfig{Enabled: true})
	check(t, e)
	equal(t, len(args), 5)
	equal(t, args[2], "registry/oops-build-cache")
}

func TestPipelineStop(t *testing.T) {
	for _, tc := range []struct {
		state             string
		suspend, deadline bool
	}{
		{"scheduled", false, true},
		{"waiting", true, false},
		{"missing", true, false},
		{"finished", false, false},
		{"terminal", false, false},
		{"retry", true, false},
		{"rejected", true, false},
	} {
		t.Run(tc.state, func(t *testing.T) {
			job := &batch.Job{ObjectMeta: metadata("work", "job"), Spec: batch.JobSpec{BackoffLimit: ptr(int32(0))}}
			job.Labels = map[string]string{pipelineLabel: "id"}
			if tc.state == "finished" {
				job.Status.Conditions = []batch.JobCondition{{Type: batch.JobFailed, Status: v1.ConditionTrue, Reason: "DeadlineExceeded"}}
			}
			if tc.state == "retry" {
				job.Spec.BackoffLimit = ptr(int32(1))
			}
			g, env, c := setup(t, job)
			ctx := t.Context()
			api := c.Kube.CoreV1().Pods("work")
			if tc.state != "missing" {
				p := &v1.Pod{ObjectMeta: metadata("work", "pod")}
				p.Labels = map[string]string{"job-name": "job"}
				if tc.state != "waiting" {
					p.Spec.NodeName = "node"
				}
				if tc.state == "terminal" {
					p.Status.Phase = v1.PodFailed
				}
				_, e := api.Create(ctx, p, meta.CreateOptions{})
				check(t, e)
			}
			if tc.state == "rejected" {
				c.Kube.(*fake.Clientset).PrependReactor("patch", "pods", func(kt.Action) (bool, runtime.Object, error) { return true, nil, errors.New("patch denied") })
			}
			check(t, g.Stop(ctx, env, "job"))
			updated, e := g.job(ctx, env, "job")
			check(t, e)
			equal(t, value(updated.Spec.Suspend), tc.suspend)
			if tc.state != "missing" {
				pod, e := api.Get(ctx, "pod", meta.GetOptions{})
				check(t, e)
				equal(t, value(pod.Spec.ActiveDeadlineSeconds) == 1, tc.deadline)
			}
			statuses, e := g.GetStatuses(ctx, env, []string{"id", "absent"})
			check(t, e)
			equal(t, len(statuses), 1)
			if tc.state == "finished" {
				equal(t, statuses["id"], port.PipelineJobStatusFailed)
			}
		})
	}
}
