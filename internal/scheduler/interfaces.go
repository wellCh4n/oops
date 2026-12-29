package scheduler

import (
	"context"
	"time"

	"github.com/wellch4n/oops/internal/domain"
)

// NamedLockRegistry coordinates scheduled jobs across multiple backend instances.
type NamedLockRegistry interface {
	TryAcquire(ctx context.Context, name string) bool
	IsHeld(name string) bool
	HeldLocks() []string
	Release(ctx context.Context, name string)
	Close() error
}

type EnvironmentStore interface {
	FindAll(ctx context.Context) ([]*domain.Environment, error)
	FindByName(ctx context.Context, name string) (*domain.Environment, error)
}

type ApplicationStore interface {
	FindAggregate(ctx context.Context, namespace, name string) (*domain.Application, error)
	FindByEnvironmentWithRuntimeSpec(ctx context.Context, environment string) ([]*domain.Application, error)
	FindAllExpertConfigs(ctx context.Context) ([]*domain.ApplicationExpertConfig, error)
}

type PipelineStore interface {
	FindByNamespaceAndApplicationNameAndID(ctx context.Context, namespace, appName, id string) (*domain.Pipeline, error)
	FindAllByStatus(ctx context.Context, status domain.PipelineStatus) ([]*domain.Pipeline, error)
	FindByStatusIn(ctx context.Context, statuses []domain.PipelineStatus) ([]*domain.Pipeline, error)
	ExistsByAppAndStatusIn(ctx context.Context, namespace, appName string, statuses []domain.PipelineStatus) (bool, error)
	UpdateStatusIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, finishedTime *time.Time) (int64, error)
	UpdateStatusIfMatchAndRolloutState(ctx context.Context, id string, expected domain.PipelineStatus, expectedRollout *domain.RolloutState, target domain.PipelineStatus, finishedTime *time.Time) (int64, error)
	UpdateStatusAndMessageIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, message string, finishedTime *time.Time) (int64, error)
	UpdateStatusAndRolloutIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, rolloutState *domain.RolloutState, message *string, finishedTime *time.Time) (int64, error)
}

type AlertStateStore interface {
	FindAll(ctx context.Context) ([]*domain.ApplicationAlertState, error)
	SaveAll(ctx context.Context, states []*domain.ApplicationAlertState) error
}

type PipelineJobGateway interface {
	GetStatuses(ctx context.Context, env *domain.Environment, pipelineIDs []string) (map[string]domain.PipelineJobStatus, error)
}

type RuntimeGateway interface {
	RolloutRestart(ctx context.Context, env *domain.Environment, namespace, appName string) error
	GetDeploymentHealth(ctx context.Context, env *domain.Environment, namespace, appName, pipelineID string, rolloutState *domain.RolloutState) (*domain.DeploymentHealth, error)
	ApplyRolloutStep(ctx context.Context, env *domain.Environment, namespace, appName, pipelineID string, nextState *domain.RolloutState) error
}

type ResourceAlertProbe interface {
	PodsSustainedAbove(ctx context.Context, env *domain.Environment, namespace, appName string, metric domain.ResourceMetric, threshold int64, window time.Duration) ([]string, error)
}
