package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSingleEmojiValidation(t *testing.T) {
	assert.True(t, IsSingleEmoji("🚀"))
	assert.True(t, IsSingleEmoji("🇨🇳"))
	assert.True(t, IsSingleEmoji("1️⃣"))
	assert.True(t, IsSingleEmoji("👨‍💻"))
	assert.False(t, IsSingleEmoji("abc"))
	assert.False(t, IsSingleEmoji("🚀🚀"))
	assert.False(t, IsSingleEmoji(""))
}

func TestBuildVariablesValidation(t *testing.T) {
	vars, err := NormalizeBuildVariables("prod", []BuildVariable{
		{Name: "NODE_ENV", Value: "production"},
		{Name: "HTTP_PROXY", Value: "http://proxy:8080"},
	})
	require.NoError(t, err)
	assert.Len(t, vars, 2)

	_, err = NormalizeBuildVariables("prod", []BuildVariable{{Name: "PATH", Value: "/tmp"}})
	assert.Error(t, err)

	_, err = NormalizeBuildVariables("prod", []BuildVariable{{Name: "LD_PRELOAD", Value: "x"}})
	assert.Error(t, err)

	_, err = NormalizeBuildVariables("prod", []BuildVariable{{Name: "1BAD", Value: "x"}})
	assert.Error(t, err)

	_, err = NormalizeBuildVariables("prod", []BuildVariable{{Name: "DUP", Value: "1"}, {Name: "DUP", Value: "2"}})
	assert.Error(t, err)
}

func TestImageSourceAndPublishPolicy(t *testing.T) {
	assert.NoError(t, ValidateBuildConfig(SourceTypeImage, "", "registry.example.com:5000/team/app", "", ""))
	assert.Error(t, ValidateBuildConfig(SourceTypeImage, "", "nginx:latest", "", ""))
	assert.Error(t, ValidateBuildConfig(SourceTypeImage, "", "nginx@sha256:123", "", ""))

	pc, err := ResolveImagePublishConfig("nginx", "1.27-alpine")
	require.NoError(t, err)
	assert.Equal(t, "nginx:1.27-alpine", pc.ImageArtifact())

	_, err = ResolveImagePublishConfig("nginx", "latest@sha256:123")
	assert.Error(t, err)
}

func TestPipelineStateMachineAndCanary(t *testing.T) {
	assert.NoError(t, EnsurePipelineTransition(PipelineStatusInitialized, PipelineStatusBuildSucceeded))
	assert.NoError(t, EnsurePipelineTransition(PipelineStatusDeploying, PipelineStatusRollingOut))
	assert.Error(t, EnsurePipelineTransition(PipelineStatusSucceeded, PipelineStatusStopped))

	p := NewPipeline("ns", "app", "prod", SourceTypeGit, DeployModeImmediate, RolloutStrategyCanary, "u1")
	p.Status = PipelineStatusDeploying
	assert.False(t, CanUserStopPipeline(p))

	baseline := &WorkloadBaseline{SpecReplicas: 4, ReadyReplicas: 4, CurrentRevision: "rev-1", UpdateRevision: "rev-1", CurrentArtifact: "img:1"}
	state := PlanRolloutState(RolloutStrategyCanary, TriggerTypeRelease, 4, baseline)
	require.NotNil(t, state)
	assert.Equal(t, 1, state.TargetReplicas)
	assert.True(t, state.IsCanaryStep())

	next, err := state.AdvanceTo(2)
	require.NoError(t, err)
	assert.Equal(t, 2, next.TargetReplicas)

	abort, err := next.AdvanceTo(0)
	require.NoError(t, err)
	assert.True(t, abort.IsAborting())

	_, err = next.AdvanceTo(1)
	assert.Error(t, err)
}

func TestDomainPolicy(t *testing.T) {
	assert.Equal(t, "example.com", NormalizeDomainHost("*.example.com"))
	assert.NoError(t, ValidateDomainHost("example.com"))
	assert.Error(t, ValidateDomainHost("Example.com"))

	d1 := &Domain{ID: "1", Host: "example.com"}
	d2 := &Domain{ID: "2", Host: "apps.example.com"}
	best := FindBestDomainMatch("api.apps.example.com", []*Domain{d1, d2})
	require.NotNil(t, best)
	assert.Equal(t, "2", best.ID)
}
