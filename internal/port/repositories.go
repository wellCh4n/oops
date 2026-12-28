package port

import (
	"context"
	"time"

	"github.com/wellch4n/oops/internal/domain"
)

// PageResult holds a 1-based paginated query result.
type PageResult[T any] struct {
	Total      int64 `json:"total"`
	Data       []T   `json:"data"`
	Size       int   `json:"size"`
	TotalPages int   `json:"totalPages"`
}

func NewPageResult[T any](items []T, total int64, size int) PageResult[T] {
	if items == nil {
		items = []T{}
	}
	totalPages := 0
	if size > 0 && total > 0 {
		totalPages = int((total + int64(size) - 1) / int64(size))
	}
	return PageResult[T]{
		Total:      total,
		Data:       items,
		Size:       size,
		TotalPages: totalPages,
	}
}

type UserRepository interface {
	FindByUsername(ctx context.Context, username string) (*domain.User, error)
	FindByID(ctx context.Context, id string) (*domain.User, error)
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	FindByAccessToken(ctx context.Context, accessToken string) (*domain.User, error)
	FindAllByIDs(ctx context.Context, ids []string) ([]*domain.User, error)
	FindByUsernameOrEmail(ctx context.Context, identifier string) (*domain.User, error)
	Save(ctx context.Context, user *domain.User) (*domain.User, error)
	FindAll(ctx context.Context) ([]*domain.User, error)
	FindPage(ctx context.Context, keyword string, page, size int) (PageResult[*domain.User], error)
	DeleteByID(ctx context.Context, id string) error
	ExistsByRole(ctx context.Context, role domain.UserRole) (bool, error)
	CountEnabledByRole(ctx context.Context, role domain.UserRole) (int64, error)
}

type ExternalAccountRepository interface {
	FindByProviderAndProviderUserID(ctx context.Context, provider domain.ExternalAccountProvider, providerUserID string) (*domain.ExternalAccount, error)
	FindByProviderAndUserID(ctx context.Context, provider domain.ExternalAccountProvider, userID string) (*domain.ExternalAccount, error)
	Save(ctx context.Context, account *domain.ExternalAccount) (*domain.ExternalAccount, error)
}

type NamespaceRepository interface {
	FindAll(ctx context.Context) ([]*domain.Namespace, error)
	FindByName(ctx context.Context, name string) (*domain.Namespace, error)
	Save(ctx context.Context, ns *domain.Namespace) (*domain.Namespace, error)
}

type EnvironmentRepository interface {
	FindAll(ctx context.Context) ([]*domain.Environment, error)
	FindByName(ctx context.Context, name string) (*domain.Environment, error)
	FindByID(ctx context.Context, id string) (*domain.Environment, error)
	Save(ctx context.Context, env *domain.Environment) (*domain.Environment, error)
	DeleteByID(ctx context.Context, id string) error
}

type DomainRepository interface {
	FindAll(ctx context.Context) ([]*domain.Domain, error)
	FindByID(ctx context.Context, id string) (*domain.Domain, error)
	ExistsByID(ctx context.Context, id string) (bool, error)
	ExistsByHost(ctx context.Context, host string) (bool, error)
	Save(ctx context.Context, d *domain.Domain) (*domain.Domain, error)
	DeleteByID(ctx context.Context, id string) error
}

type RuntimeSpecUpdateResult struct {
	ApplicationFound bool
	Updated          bool
	RuntimeSpec      *domain.ApplicationRuntimeSpec
}

type ExpertConfigUpdateResult struct {
	ApplicationFound bool
	Updated          bool
	ExpertConfig     *domain.ApplicationExpertConfig
}

type ApplicationRepository interface {
	FindAggregate(ctx context.Context, namespace, name string) (*domain.Application, error)
	FindByEnvironmentWithRuntimeSpec(ctx context.Context, environment string) ([]*domain.Application, error)
	FindPageByNamespaceAndKeywordOrderedByOwner(ctx context.Context, namespace, keyword, currentUserID, ownerID string, page, size int) (PageResult[*domain.Application], error)
	FindByNameContainingIgnoreCase(ctx context.Context, keyword string) ([]*domain.Application, error)
	FindByNamespacesAndNames(ctx context.Context, namespaces, names []string) ([]*domain.Application, error)
	Query(ctx context.Context, namespace, name string) ([]*domain.Application, error)
	SaveBasic(ctx context.Context, app *domain.Application) (*domain.Application, error)
	SaveAggregate(ctx context.Context, app *domain.Application) (*domain.Application, error)
	DeleteAggregate(ctx context.Context, namespace, name string) error
	MigrateNamespace(ctx context.Context, fromNamespace, toNamespace, name string) error
	FindBuildConfigs(ctx context.Context, namespaces, applicationNames []string) ([]*domain.ApplicationBuildConfig, error)
	FindServiceConfigsByHostLikeExcludingSelf(ctx context.Context, hostPattern, namespace, applicationName string) ([]*domain.ApplicationServiceConfig, error)
	FindAllServiceConfigs(ctx context.Context) ([]*domain.ApplicationServiceConfig, error)
	FindAllExpertConfigs(ctx context.Context) ([]*domain.ApplicationExpertConfig, error)
	FindAllEnvironmentsByApp(ctx context.Context, namespace, applicationName string) ([]domain.ApplicationEnvironment, error)
	UpdateRuntimeSpecLocked(ctx context.Context, namespace, name string, updater func(*domain.ApplicationRuntimeSpec) (*domain.ApplicationRuntimeSpec, error)) (RuntimeSpecUpdateResult, error)
	UpdateExpertConfigLocked(ctx context.Context, namespace, name string, updater func(*domain.ApplicationExpertConfig) (*domain.ApplicationExpertConfig, error)) (ExpertConfigUpdateResult, error)
}

type PipelineRepository interface {
	FindByNamespaceAndApplicationNameAndID(ctx context.Context, namespace, appName, id string) (*domain.Pipeline, error)
	FindByNamespaceAndApplicationName(ctx context.Context, namespace, appName string) ([]*domain.Pipeline, error)
	FindByNamespaceAndApplicationNameAndEnvironment(ctx context.Context, namespace, appName, environment string) ([]*domain.Pipeline, error)
	FindAllByStatus(ctx context.Context, status domain.PipelineStatus) ([]*domain.Pipeline, error)
	FindAllByNamespace(ctx context.Context, namespace string) ([]*domain.Pipeline, error)
	FindPage(ctx context.Context, namespace, appName, environment, operatorID string, page, size int) (PageResult[*domain.Pipeline], error)
	FindLatestByStatus(ctx context.Context, namespace, appName string, status domain.PipelineStatus) (*domain.Pipeline, error)
	ExistsByAppAndStatusIn(ctx context.Context, namespace, appName string, statuses []domain.PipelineStatus) (bool, error)
	ExistsByEnvironmentAndStatusIn(ctx context.Context, environment string, statuses []domain.PipelineStatus) (bool, error)
	FindByStatusIn(ctx context.Context, statuses []domain.PipelineStatus) ([]*domain.Pipeline, error)
	FindByNamespaceAndStatusIn(ctx context.Context, namespace string, statuses []domain.PipelineStatus) ([]*domain.Pipeline, error)
	Save(ctx context.Context, p *domain.Pipeline) (*domain.Pipeline, error)
	UpdateStatusIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, finishedTime *time.Time) (int64, error)
	UpdateStatusIfMatchAndRolloutState(ctx context.Context, id string, expected domain.PipelineStatus, expectedRollout *domain.RolloutState, target domain.PipelineStatus, finishedTime *time.Time) (int64, error)
	UpdateStatusAndMessageIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, message string, finishedTime *time.Time) (int64, error)
	UpdateStatusAndRolloutIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, rolloutState *domain.RolloutState, message *string, finishedTime *time.Time) (int64, error)
	MigrateNamespace(ctx context.Context, fromNamespace, toNamespace, appName string) (int64, error)
	Query(ctx context.Context, namespace, appName string) ([]*domain.Pipeline, error)
}

type AlertStateRepository interface {
	FindAll(ctx context.Context) ([]*domain.ApplicationAlertState, error)
	SaveAll(ctx context.Context, states []*domain.ApplicationAlertState) error
}
