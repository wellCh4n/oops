package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type memLockRegistry struct {
	mu   sync.Mutex
	held map[string]bool
}

func newMemLockRegistry() *memLockRegistry {
	return &memLockRegistry{held: map[string]bool{}}
}

func (m *memLockRegistry) TryAcquire(_ context.Context, name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held[name] = true
	return true
}
func (m *memLockRegistry) IsHeld(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.held[name]
}
func (m *memLockRegistry) HeldLocks() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.held))
	for k := range m.held {
		out = append(out, k)
	}
	return out
}
func (m *memLockRegistry) Release(_ context.Context, name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.held, name)
}
func (m *memLockRegistry) Close() error { return nil }

func TestReleaseLocksOfInactivePipelines(t *testing.T) {
	locks := newMemLockRegistry()
	ctx := context.Background()
	locks.TryAcquire(ctx, PipelineLockPrefix+"p-active")
	locks.TryAcquire(ctx, PipelineLockPrefix+"p-stopped")
	locks.TryAcquire(ctx, ScheduledRestartLockName)

	job := &PipelineScanJob{locks: locks}
	locksBefore := locks.HeldLocks()
	active := []*domain.Pipeline{{ID: "p-active", Status: domain.PipelineStatusRollingOut}}

	job.releaseLocksOfInactivePipelines(ctx, locksBefore, active)

	assert.True(t, locks.IsHeld(PipelineLockPrefix+"p-active"))
	assert.False(t, locks.IsHeld(PipelineLockPrefix+"p-stopped"))
	assert.True(t, locks.IsHeld(ScheduledRestartLockName))
}

func TestFailureMessageOf(t *testing.T) {
	assert.Contains(t, failureMessageOf(&port.DeploymentHealth{WorkloadMissing: true}), "StatefulSet")
	assert.Contains(t, failureMessageOf(&port.DeploymentHealth{FailureReason: "ImagePullBackOff"}), "ImagePullBackOff")
	assert.Contains(t, failureMessageOf(&port.DeploymentHealth{}), "超时")
	_ = time.Second
}
