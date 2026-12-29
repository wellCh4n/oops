package k8smeta

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResourceNameChecks(t *testing.T) {
	assert.NoError(t, CheckResourceName("my-app-1"))
	assert.Error(t, CheckResourceName("UPPERCASE"))
	assert.Error(t, CheckResourceName("-leading"))
	assert.Error(t, CheckResourceName("trailing-"))
	assert.Error(t, CheckResourceName("dots.not.ok"))
	assert.Error(t, CheckResourceName("abcdefghijklmnopqrstuvwxyz")) // > 24 chars

	assert.NoError(t, CheckEnvironmentName("Prod-1"))
	assert.Error(t, CheckEnvironmentName("1-start-digit"))
}

func TestResourceQuantities(t *testing.T) {
	m, ok := ToMillicores("500m")
	assert.True(t, ok)
	assert.Equal(t, int64(500), m)

	m, ok = ToMillicores("2")
	assert.True(t, ok)
	assert.Equal(t, int64(2000), m)

	assert.True(t, SameCPU("500m", "0.5"))
	assert.False(t, SameCPU("500m", "1"))

	mib, ok := ToMemoryMiB("1Gi")
	assert.True(t, ok)
	assert.Equal(t, int64(1024), mib)

	assert.True(t, SameMemoryMiB("1024", "1Gi"))
	assert.True(t, SameMemoryMiB("512", "512Mi"))
	assert.False(t, SameMemoryMiB("512", "1Gi"))
}
