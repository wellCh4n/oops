package service

import (
	"context"
	"io"
	"time"

	"github.com/wellch4n/oops/internal/domain"
)

// --- Persistence repositories ---

type UserRepository interface {
	FindByUsername(ctx context.Context, username string) (*domain.User, error)
	FindByID(ctx context.Context, id string) (*domain.User, error)
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	FindByAccessToken(ctx context.Context, accessToken string) (*domain.User, error)
	FindAllByIDs(ctx context.Context, ids []string) ([]*domain.User, error)
	FindByUsernameOrEmail(ctx context.Context, identifier string) (*domain.User, error)
	Save(ctx context.Context, user *domain.User) (*domain.User, error)
	FindAll(ctx context.Context) ([]*domain.User, error)
	FindPage(ctx context.Context, keyword string, page, size int) (domain.PageResult[*domain.User], error)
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

type ApplicationRepository interface {
	FindAggregate(ctx context.Context, namespace, name string) (*domain.Application, error)
	FindByEnvironmentWithRuntimeSpec(ctx context.Context, environment string) ([]*domain.Application, error)
	FindPageByNamespaceAndKeywordOrderedByOwner(ctx context.Context, namespace, keyword, currentUserID, ownerID string, page, size int) (domain.PageResult[*domain.Application], error)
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
	UpdateRuntimeSpecLocked(ctx context.Context, namespace, name string, updater func(*domain.ApplicationRuntimeSpec) (*domain.ApplicationRuntimeSpec, error)) (domain.RuntimeSpecUpdateResult, error)
	UpdateExpertConfigLocked(ctx context.Context, namespace, name string, updater func(*domain.ApplicationExpertConfig) (*domain.ApplicationExpertConfig, error)) (domain.ExpertConfigUpdateResult, error)
}

type PipelineRepository interface {
	FindByNamespaceAndApplicationNameAndID(ctx context.Context, namespace, appName, id string) (*domain.Pipeline, error)
	FindByNamespaceAndApplicationName(ctx context.Context, namespace, appName string) ([]*domain.Pipeline, error)
	FindByNamespaceAndApplicationNameAndEnvironment(ctx context.Context, namespace, appName, environment string) ([]*domain.Pipeline, error)
	FindAllByStatus(ctx context.Context, status domain.PipelineStatus) ([]*domain.Pipeline, error)
	FindAllByNamespace(ctx context.Context, namespace string) ([]*domain.Pipeline, error)
	FindPage(ctx context.Context, namespace, appName, environment, operatorID string, page, size int) (domain.PageResult[*domain.Pipeline], error)
	FindLatestByStatus(ctx context.Context, namespace, appName string, status domain.PipelineStatus) (*domain.Pipeline, error)
	ExistsByAppAndStatusIn(ctx context.Context, namespace, appName string, statuses []domain.PipelineStatus) (bool, error)
	ExistsByEnvironmentAndStatusIn(ctx context.Context, environment string, statuses []domain.PipelineStatus) (bool, error)
	FindByStatusIn(ctx context.Context, statuses []domain.PipelineStatus) ([]*domain.Pipeline, error)
	FindByNamespaceAndStatusIn(ctx context.Context, namespace string, statuses []domain.PipelineStatus) ([]*domain.Pipeline, error)
	Save(ctx context.Context, p *domain.Pipeline) (*domain.Pipeline, error)
	UpdateStatusIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, finishedTime *time.Time) (int64, error)
	UpdateStatusIfMatchAndRolloutState(ctx context.Context, id string, expected domain.PipelineStatus, expectedRollout *domain.RolloutState, target domain.PipelineStatus, finishedTime *time.Time) (int64, error)
	UpdateStatusAndMessageIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, message string, finishedTime *time.Time) (int64, error)
	UpdateStatusAndArtifactIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, artifact string) (int64, error)
	UpdateStatusAndRolloutIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, rolloutState *domain.RolloutState, message *string, finishedTime *time.Time) (int64, error)
	MigrateNamespace(ctx context.Context, fromNamespace, toNamespace, appName string) (int64, error)
	Query(ctx context.Context, namespace, appName string) ([]*domain.Pipeline, error)
}

// --- Cluster & external gateways ---

type EnvironmentGateway interface {
	CanConnect(ctx context.Context, apiServer *domain.KubernetesApiServer) bool
	NamespaceExists(ctx context.Context, apiServer *domain.KubernetesApiServer, namespace string) (bool, error)
	CreateNamespace(ctx context.Context, apiServer *domain.KubernetesApiServer, namespace string) error
	IsImageRepositoryValid(ctx context.Context, repo *domain.ImageRepository) bool
	SyncImagePullSecret(ctx context.Context, env *domain.Environment) error
	SyncGitCredentialSecret(ctx context.Context, env *domain.Environment) error
}

type ClusterNodeGateway interface {
	GetNodes(ctx context.Context, env *domain.Environment) ([]domain.NodeStatusView, error)
	GetNodeMetrics(ctx context.Context, env *domain.Environment) ([]domain.NodeMetricSnapshot, error)
	SetSchedulable(ctx context.Context, env *domain.Environment, nodeName string, schedulable bool) error
}

type ServiceAccountGateway interface {
	ListServiceAccountNames(ctx context.Context, env *domain.Environment, namespace string) ([]string, error)
}

type ConfigMapGateway interface {
	GetConfigMaps(ctx context.Context, env *domain.Environment, namespace, appName string) ([]domain.ConfigMapItem, error)
	UpdateConfigMap(ctx context.Context, env *domain.Environment, namespace, appName string, items []domain.UpdateConfigMapCommand) error
}

type ApplicationExpertConfigGateway interface {
	ApplyExpertConfig(ctx context.Context, env *domain.Environment, namespace, appName string, cfg *domain.ExpertEnvironmentConfig) error
	GetApplicationResources(ctx context.Context, env *domain.Environment, namespace, appName string) ([]domain.ApplicationResourceView, error)
}

type ApplicationMetricsGateway interface {
	GetCurrentMetrics(ctx context.Context, env *domain.Environment, namespace, appName string) ([]domain.PodMetricSnapshot, error)
}

type ApplicationRuntimeGateway interface {
	DeleteWorkload(ctx context.Context, env *domain.Environment, namespace, appName string) error
	ApplyRuntimeSpec(ctx context.Context, env *domain.Environment, namespace, appName string, spec *domain.RuntimeEnvironmentConfig) error
	GetPodStatuses(ctx context.Context, env *domain.Environment, namespace, appName string) ([]domain.ApplicationPodStatusView, error)
	GetEvents(ctx context.Context, env *domain.Environment, namespace, appName string, since *time.Time, limit int) ([]domain.ApplicationEventView, error)
	WatchPodStatuses(ctx context.Context, env *domain.Environment, namespace, appName string, sink domain.EventStreamSink) (io.Closer, error)
	RestartPod(ctx context.Context, env *domain.Environment, namespace, podName string) error
	RolloutRestart(ctx context.Context, env *domain.Environment, namespace, appName string) error
	FindInternalServiceDomain(ctx context.Context, env *domain.Environment, namespace, appName string) (string, error)
	FindCurrentImage(ctx context.Context, env *domain.Environment, namespace, appName string) (string, error)
	SnapshotDeployedImage(ctx context.Context, env *domain.Environment, namespace, appName string) (string, error)
	GetWorkloadBaseline(ctx context.Context, env *domain.Environment, namespace, appName string) (*domain.WorkloadBaseline, error)
	GetDeploymentHealth(ctx context.Context, env *domain.Environment, namespace, appName, pipelineID string, rolloutState *domain.RolloutState) (*domain.DeploymentHealth, error)
	ApplyRolloutStep(ctx context.Context, env *domain.Environment, namespace, appName, pipelineID string, nextState *domain.RolloutState) error
}

type ArtifactDeploymentExecutor interface {
	Deploy(
		ctx context.Context,
		pipeline *domain.Pipeline,
		app *domain.Application,
		env *domain.Environment,
		runtimeSpec *domain.RuntimeEnvironmentConfig,
		healthCheck *domain.HealthCheck,
		serviceConfig *domain.ApplicationServiceConfig,
		expertConfig *domain.ExpertEnvironmentConfig,
		rolloutState *domain.RolloutState,
		domains []*domain.Domain,
	) error
}

type PipelineBuildExecutor interface {
	Submit(
		ctx context.Context,
		pipeline *domain.Pipeline,
		app *domain.Application,
		buildConfig *domain.ApplicationBuildConfig,
		env *domain.Environment,
	) (*domain.PipelineBuildSubmission, error)
}

type PipelineJobGateway interface {
	GetStatus(ctx context.Context, env *domain.Environment, jobName string) (domain.PipelineJobStatus, error)
	GetStatuses(ctx context.Context, env *domain.Environment, pipelineIDs []string) (map[string]domain.PipelineJobStatus, error)
	Stop(ctx context.Context, env *domain.Environment, jobName string) error
}

type PipelineLogStreamGateway interface {
	WatchSteps(ctx context.Context, pipeline *domain.Pipeline, env *domain.Environment, sink domain.EventStreamSink) (io.Closer, error)
	StreamContainerLog(ctx context.Context, pipeline *domain.Pipeline, env *domain.Environment, container, lastEventID string, sink domain.EventStreamSink) (io.Closer, error)
}

type PodLogStreamGateway interface {
	Stream(ctx context.Context, env *domain.Environment, namespace, podName, lastEventID string, sink domain.EventStreamSink) (io.Closer, error)
	Download(ctx context.Context, env *domain.Environment, namespace, podName string, since, until time.Time, output io.Writer) error
	Retention(ctx context.Context, env *domain.Environment, namespace, podName string) domain.PodLogRetention
}

type PodFileSystemGateway interface {
	ListDirectory(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) ([]domain.PodFileEntry, error)
	GetFileSize(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) (int64, error)
	StreamFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string, output io.Writer) error
	UploadFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string, input io.Reader) error
	DeletePath(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) error
	RenamePath(ctx context.Context, env *domain.Environment, namespace, podName, container, fromPath, toPath string) error
	CreateDirectory(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) error
}

type IDEGateway interface {
	GetDefaultIDEConfig(ctx context.Context, env *domain.Environment) (*domain.IDEConfig, error)
	Create(ctx context.Context, namespace, appName string, env *domain.Environment, app *domain.Application, buildConfig *domain.ApplicationBuildConfig, req domain.CreateIDECommand) (string, error)
	Delete(ctx context.Context, env *domain.Environment, name string) error
	List(ctx context.Context, env *domain.Environment, appName string) ([]domain.IDEView, error)
}

type SandboxExecutionGateway interface {
	Stream(ctx context.Context, env *domain.Environment, spec domain.SandboxJobSpec, sink domain.EventStreamSink) error
	Execute(ctx context.Context, env *domain.Environment, spec domain.SandboxJobSpec) (*domain.SandboxExecutionResult, error)
	CreatePersistent(ctx context.Context, env *domain.Environment, spec domain.PersistentSandboxSpec) (*domain.SandboxInstance, error)
	ListPersistent(ctx context.Context, env *domain.Environment, createdByUserID, image string) ([]domain.SandboxInstance, error)
	FindPersistent(ctx context.Context, env *domain.Environment, sandboxID string) (*domain.SandboxInstance, error)
	DeletePersistent(ctx context.Context, env *domain.Environment, sandboxID string) error
	ExecInstance(ctx context.Context, env *domain.Environment, sandboxID, command string, timeoutSeconds int) (*domain.SandboxExecutionResult, error)
	StreamExecInstance(ctx context.Context, env *domain.Environment, sandboxID, command string, timeoutSeconds int, sink domain.EventStreamSink) error
}

type GitRepositoryGateway interface {
	ListRemoteBranches(ctx context.Context, env *domain.Environment, repositoryURL, commitBranch string) ([]domain.GitBranchView, error)
	GetRemoteBranchCommit(ctx context.Context, env *domain.Environment, repositoryURL, branch string) (*domain.GitBranchView, error)
}

type ObjectStorage interface {
	IsEnabled() bool
	CreateUpload(ctx context.Context, namespace, appName string, cmd domain.ObjectStorageUploadCommand) (*domain.ObjectStorageUploadResult, error)
	CreateDownloadURL(ctx context.Context, objectKey string) (string, error)
	ResolveDownloadURL(ctx context.Context, repository string) (string, error)
	PresignPut(ctx context.Context, objectKey, contentType string) (*domain.ObjectStorageUploadResult, error)
	ListDirectory(ctx context.Context, prefix string) (*domain.DirectoryListing, error)
	ListObjects(ctx context.Context, prefix string) ([]domain.ObjectSummary, error)
	DeleteObject(ctx context.Context, objectKey string) error
	DeleteObjects(ctx context.Context, objectKeys []string) error
	BuildPublicURL(objectKey string) string
}

type PodMetricHistoryProvider interface {
	IsEnabled() bool
	Query(ctx context.Context, env *domain.Environment, namespace, appName string, startMillis, endMillis int64, stepSeconds int, agg domain.MetricAggregation) ([]domain.PodMetricSeries, error)
}

type EnvironmentResourceUsageProvider interface {
	IsEnabled() bool
	Query(ctx context.Context, env *domain.Environment, window time.Duration) (map[domain.ApplicationKey][]domain.ReplicaUsageStats, error)
}

type ExternalAuthStrategy interface {
	Provider() domain.ExternalAccountProvider
	IsEnabled() bool
	LoginURL() string
	Authenticate(ctx context.Context, code string) (string, error)
}

type ExternalMessageStrategy interface {
	Provider() domain.ExternalAccountProvider
	IsEnabled() bool
	SendToUser(ctx context.Context, userID string, msg domain.ExternalUserMessage) error
}
