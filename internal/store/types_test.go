package store

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
)

func TestBitBool(t *testing.T) {
	for _, tc := range []struct {
		raw  any
		want bool
	}{
		{[]byte{1}, true}, {[]byte{0}, false}, {int64(1), true}, {int64(0), false}, {true, true}, {false, false}, {[]byte("1"), true},
	} {
		var b BitBool
		require.NoError(t, b.Scan(tc.raw))
		require.Equal(t, tc.want, bool(b))
		value, err := b.Value()
		require.NoError(t, err)
		require.Equal(t, tc.want, value)
	}
	for _, raw := range []any{nil, []byte{}, []byte{2}, int64(-1), "invalid"} {
		var b BitBool
		require.Error(t, b.Scan(raw))
	}
}

func TestNullable(t *testing.T) {
	now := time.Now()
	var got time.Time
	require.NoError(t, nullable(&got).Scan(now))
	require.Equal(t, now, got)
	require.NoError(t, nullable(&got).Scan(nil))
	require.True(t, got.IsZero())
	var status domain.PipelineStatus
	require.NoError(t, nullable(&status).Scan([]byte("PAUSED")))
	require.Equal(t, domain.PipelineStatusPaused, status)
}

func jsonRoundTrip[T any](t *testing.T, item T, want string) {
	t.Helper()
	data, err := blob(&item).Value()
	require.NoError(t, err)
	require.Equal(t, want, data)
	var read T
	require.NoError(t, blob(&read).Scan([]byte(want)))
	require.Equal(t, item, read)
}

func TestJacksonDocuments(t *testing.T) {
	jsonRoundTrip(t, domain.NewImageSourceConfig("nginx"), `{"type":"IMAGE","image":"nginx"}`)
	jsonRoundTrip(t, domain.NewGitSourceConfig("repo"), `{"type":"GIT","repository":"repo"}`)
	jsonRoundTrip(t, domain.NewZipSourceConfig(), `{"type":"ZIP"}`)
	jsonRoundTrip(t, &domain.PublishConfig{Type: domain.SourceTypeImage, Image: "repo", Tag: "v1"}, `{"type":"IMAGE","repository":"repo","tag":"v1"}`)
	jsonRoundTrip(t, &domain.PublishConfig{Type: domain.SourceTypeGit, Repository: "repo", Branch: "main"}, `{"type":"GIT","repository":"repo","branch":"main"}`)
	jsonRoundTrip(t, &domain.RolloutState{TotalReplicas: 3, TargetReplicas: 1, PreviousRevision: "old", PreviousArtifact: "a&b"}, `{"totalReplicas":3,"targetReplicas":1,"previousRevision":"old","previousArtifact":"a&b"}`)
	jsonRoundTrip(t, []int{80, 8080}, `[80,8080]`)
	jsonRoundTrip(t, []domain.ServiceEnvironmentConfig{{Environment: "prod", Host: "example.org", HTTPS: new(true)}}, `[{"environment":"prod","host":"example.org","https":true}]`)
	jsonRoundTrip(t, &domain.DockerFileConfig{Type: domain.DockerFileTypeUser, Content: "FROM a"}, `{"type":"USER","content":"FROM a"}`)
}

func TestLegacyDocuments(t *testing.T) {
	var configs []domain.ServiceEnvironmentConfig
	require.NoError(t, blob(&configs).Scan(`[{"environmentName":"old","host":"web","basicAuthUsername":"who","basicAuthPassword":"no"}]`))
	require.Len(t, configs, 1)
	require.Empty(t, configs[0].Environment)
	require.Equal(t, "who", configs[0].BasicAuthUsername)
	require.Empty(t, configs[0].BasicAuthPasswordHash)
	var health *domain.HealthCheck
	require.NoError(t, blob(&health).Scan(`{"liveness":{"path":"/ok"}}`))
	require.Equal(t, "/ok", health.Liveness.Path)
	require.Equal(t, 30, *health.Liveness.InitialDelaySeconds)
	require.Equal(t, domain.DefaultProbe(), *health.Readiness)
	var build *domain.PipelineBuildConfig
	require.NoError(t, blob(&build).Scan(`{"obsolete":1,"buildVariables":[null,{"name":"X","value":"x","old":true}]}`))
	require.Equal(t, []domain.BuildVariable{{Name: "X", Value: "x"}}, build.BuildVariables)
	require.NoError(t, blob(&build).Scan("{}"))
	require.Equal(t, []domain.BuildVariable{}, build.BuildVariables)
	require.Error(t, blob(&build).Scan("{bad"))
	for _, raw := range []any{nil, "", "  ", "null", []byte(" ")} {
		build = &domain.PipelineBuildConfig{}
		require.NoError(t, blob(&build).Scan(raw))
		require.Nil(t, build)
		value, err := blob(&build).Value()
		require.NoError(t, err)
		require.Nil(t, value)
	}
	var ports []int
	val, err := blob(&ports).Value()
	require.NoError(t, err)
	require.Nil(t, val)
	jsonRoundTrip(t, []int{}, "[]")
}

func TestEncryptedColumns(t *testing.T) {
	cipher, err := crypto.NewCipher("unit-test")
	require.NoError(t, err)
	value := new("secret")
	field := secretText{&value, cipher}
	raw, err := field.Value()
	require.NoError(t, err)
	require.NotEqual(t, *value, raw)
	require.NoError(t, field.Scan(raw))
	require.Equal(t, "secret", *value)
	require.NoError(t, field.Scan("plaintext"))
	require.Equal(t, "plaintext", *value)
	require.NoError(t, field.Scan(nil))
	require.Nil(t, value)
	raw, err = field.Value()
	require.NoError(t, err)
	require.Nil(t, raw)

	git := &domain.GitCredential{PrivateKey: "key", Username: "git"}
	doc := jsonColumn[*domain.GitCredential]{&git, cipher}
	raw, err = doc.Value()
	require.NoError(t, err)
	plain, err := cipher.Decrypt(raw.(string))
	require.NoError(t, err)
	require.JSONEq(t, `{"username":"git","privateKey":"key"}`, plain)
	require.NoError(t, doc.Scan(raw))
	require.Equal(t, "key", git.PrivateKey)
	require.Error(t, doc.Scan("corrupt"))
	doc.cipher, err = crypto.NewCipher("")
	require.NoError(t, err)
	require.NoError(t, doc.Scan(plain))
	require.Equal(t, "git", git.Username)
	raw, err = doc.Value()
	require.NoError(t, err)
	require.Equal(t, plain, raw)
}
