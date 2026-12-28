package port

import (
	"context"
	"io"
	"time"

	"github.com/wellch4n/oops/internal/domain"
)

// EventStreamSink is a transport-neutral one-way named SSE event channel.
type EventStreamSink interface {
	IsOpen() bool
	Send(event, id, data string) error
	Close() error
}

// StreamSink is a transport-neutral bidirectional terminal stream output sink.
type StreamSink interface {
	IsOpen() bool
	SendText(text string) error
	SendBinary(data []byte) error
	Close() error
	CloseWithError() error
}

// TerminalSession represents an attached interactive TTY exec session.
type TerminalSession interface {
	Write(data []byte) error
	Resize(cols, rows uint16) error
	Close() error
}

type EnvironmentGateway interface {
	CanConnect(ctx context.Context, apiServer *domain.KubernetesApiServer) bool
	NamespaceExists(ctx context.Context, apiServer *domain.KubernetesApiServer, namespace string) (bool, error)
	CreateNamespace(ctx context.Context, apiServer *domain.KubernetesApiServer, namespace string) error
	IsImageRepositoryValid(ctx context.Context, repo *domain.ImageRepository) bool
	SyncImagePullSecret(ctx context.Context, env *domain.Environment) error
	SyncGitCredentialSecret(ctx context.Context, env *domain.Environment) error
}

type ClusterNodeGateway interface {
	GetNodes(ctx context.Context, env *domain.Environment) ([]NodeStatusView, error)
	GetNodeMetrics(ctx context.Context, env *domain.Environment) ([]NodeMetricSnapshot, error)
	SetSchedulable(ctx context.Context, env *domain.Environment, nodeName string, schedulable bool) error
}

type ServiceAccountGateway interface {
	ListServiceAccountNames(ctx context.Context, env *domain.Environment, namespace string) ([]string, error)
}

type ConfigMapGateway interface {
	GetConfigMaps(ctx context.Context, env *domain.Environment, namespace, appName string) ([]ConfigMapItem, error)
	UpdateConfigMap(ctx context.Context, env *domain.Environment, namespace, appName string, items []UpdateConfigMapCommand) error
}

type ApplicationExpertConfigGateway interface {
	ApplyExpertConfig(ctx context.Context, env *domain.Environment, namespace, appName string, cfg *domain.ExpertEnvironmentConfig) error
	GetApplicationResources(ctx context.Context, env *domain.Environment, namespace, appName string) ([]ApplicationResourceView, error)
}

type ApplicationMetricsGateway interface {
	GetCurrentMetrics(ctx context.Context, env *domain.Environment, namespace, appName string) ([]PodMetricSnapshot, error)
}

type ApplicationRuntimeGateway interface {
	DeleteWorkload(ctx context.Context, env *domain.Environment, namespace, appName string) error
	ApplyRuntimeSpec(ctx context.Context, env *domain.Environment, namespace, appName string, spec *domain.RuntimeEnvironmentConfig) error
	GetPodStatuses(ctx context.Context, env *domain.Environment, namespace, appName string) ([]ApplicationPodStatusView, error)
	GetEvents(ctx context.Context, env *domain.Environment, namespace, appName string, since *time.Time, limit int) ([]ApplicationEventView, error)
	WatchPodStatuses(ctx context.Context, env *domain.Environment, namespace, appName string, sink EventStreamSink) (io.Closer, error)
	RestartPod(ctx context.Context, env *domain.Environment, namespace, podName string) error
	RolloutRestart(ctx context.Context, env *domain.Environment, namespace, appName string) error
	FindInternalServiceDomain(ctx context.Context, env *domain.Environment, namespace, appName string) (string, error)
	FindCurrentImage(ctx context.Context, env *domain.Environment, namespace, appName string) (string, error)
	SnapshotDeployedImage(ctx context.Context, env *domain.Environment, namespace, appName string) (string, error)
	GetWorkloadBaseline(ctx context.Context, env *domain.Environment, namespace, appName string) (*domain.WorkloadBaseline, error)
	GetDeploymentHealth(ctx context.Context, env *domain.Environment, namespace, appName, pipelineID string, rolloutState *domain.RolloutState) (*DeploymentHealth, error)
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

type PipelineBuildSubmission struct {
	PipelineID string
	Artifact   string
}

type PipelineBuildExecutor interface {
	Submit(
		ctx context.Context,
		pipeline *domain.Pipeline,
		app *domain.Application,
		buildConfig *domain.ApplicationBuildConfig,
		env *domain.Environment,
	) (*PipelineBuildSubmission, error)
}

type PipelineJobStatus string

const (
	PipelineJobStatusUnknown   PipelineJobStatus = "UNKNOWN"
	PipelineJobStatusRunning   PipelineJobStatus = "RUNNING"
	PipelineJobStatusSucceeded PipelineJobStatus = "SUCCEEDED"
	PipelineJobStatusFailed    PipelineJobStatus = "FAILED"
)

type PipelineJobGateway interface {
	GetStatus(ctx context.Context, env *domain.Environment, jobName string) (PipelineJobStatus, error)
	GetStatuses(ctx context.Context, env *domain.Environment, pipelineIDs []string) (map[string]PipelineJobStatus, error)
	Stop(ctx context.Context, env *domain.Environment, jobName string) error
}

type PipelineLogStreamGateway interface {
	WatchSteps(ctx context.Context, pipeline *domain.Pipeline, env *domain.Environment, sink EventStreamSink) (io.Closer, error)
	StreamContainerLog(ctx context.Context, pipeline *domain.Pipeline, env *domain.Environment, container, lastEventID string, sink EventStreamSink) (io.Closer, error)
}

type PodLogStreamGateway interface {
	Stream(ctx context.Context, env *domain.Environment, namespace, podName, lastEventID string, sink EventStreamSink) (io.Closer, error)
	Download(ctx context.Context, env *domain.Environment, namespace, podName string, since, until time.Time, output io.Writer) error
	Retention(ctx context.Context, env *domain.Environment, namespace, podName string) PodLogRetention
}

type TerminalSessionGateway interface {
	Open(ctx context.Context, env *domain.Environment, namespace, podName, container string, sink StreamSink) (TerminalSession, error)
}

type PodFileType string

const (
	PodFileTypeDirectory        PodFileType = "DIRECTORY"
	PodFileTypeFile             PodFileType = "FILE"
	PodFileTypeSymlinkDirectory PodFileType = "SYMLINK_DIRECTORY"
	PodFileTypeSymlinkFile      PodFileType = "SYMLINK_FILE"
	PodFileTypeOther            PodFileType = "OTHER"
)

type PodFileEntry struct {
	Name string      `json:"name"`
	Path string      `json:"path"`
	Type PodFileType `json:"type"`
	Size *int64      `json:"size"`
}

type PodFileSystemGateway interface {
	ListDirectory(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) ([]PodFileEntry, error)
	GetFileSize(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) (int64, error)
	StreamFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string, output io.Writer) error
	UploadFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string, input io.Reader) error
	DeletePath(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) error
	RenamePath(ctx context.Context, env *domain.Environment, namespace, podName, container, fromPath, toPath string) error
	CreateDirectory(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) error
}

type IdeGateway interface {
	GetDefaultIDEConfig(ctx context.Context, env *domain.Environment) (*IdeConfigDto, error)
	Create(ctx context.Context, namespace, appName string, env *domain.Environment, app *domain.Application, buildConfig *domain.ApplicationBuildConfig, req CreateIdeCommand) (string, error)
	Delete(ctx context.Context, env *domain.Environment, name string) error
	List(ctx context.Context, env *domain.Environment, appName string) ([]IdeDto, error)
}

type SandboxExecutionResult struct {
	ExitCode int    `json:"exitCode"`
	Output   string `json:"output"`
}

type SandboxJobSpec struct {
	Image                   string
	Command                 string
	TimeoutSeconds          int
	TTLSecondsAfterFinished int
	CPURequest              string
	CPULimit                string
	MemoryRequest           string
	MemoryLimit             string
	Env                     map[string]string
	CreatedByUserID         string
}

type PersistentSandboxSpec struct {
	SandboxID           string
	Name                string
	Image               string
	CPURequest          string
	CPULimit            string
	MemoryRequest       string
	MemoryLimit         string
	Env                 map[string]string
	CreatedByUserID     string
	UseDefaultKeepalive bool
}

type SandboxExecutionGateway interface {
	Stream(ctx context.Context, env *domain.Environment, spec SandboxJobSpec, sink EventStreamSink) error
	Execute(ctx context.Context, env *domain.Environment, spec SandboxJobSpec) (*SandboxExecutionResult, error)
	CreatePersistent(ctx context.Context, env *domain.Environment, spec PersistentSandboxSpec) (*domain.SandboxInstance, error)
	ListPersistent(ctx context.Context, env *domain.Environment, createdByUserID, image string) ([]domain.SandboxInstance, error)
	FindPersistent(ctx context.Context, env *domain.Environment, sandboxID string) (*domain.SandboxInstance, error)
	DeletePersistent(ctx context.Context, env *domain.Environment, sandboxID string) error
	ExecInstance(ctx context.Context, env *domain.Environment, sandboxID, command string, timeoutSeconds int) (*SandboxExecutionResult, error)
	StreamExecInstance(ctx context.Context, env *domain.Environment, sandboxID, command string, timeoutSeconds int, sink EventStreamSink) error
}

type GitRepositoryGateway interface {
	ListRemoteBranches(ctx context.Context, env *domain.Environment, repositoryURL string) ([]GitBranchView, error)
}

type ObjectSummary struct {
	Key          string
	Size         int64
	LastModified time.Time
}

type DirectoryListing struct {
	Folders []string
	Files   []ObjectSummary
}

type ObjectStorage interface {
	IsEnabled() bool
	CreateUpload(ctx context.Context, namespace, appName string, cmd ObjectStorageUploadCommand) (*ObjectStorageUploadResult, error)
	CreateDownloadURL(ctx context.Context, objectKey string) (string, error)
	ResolveDownloadURL(ctx context.Context, repository string) (string, error)
	PresignPut(ctx context.Context, objectKey, contentType string) (*ObjectStorageUploadResult, error)
	ListDirectory(ctx context.Context, prefix string) (*DirectoryListing, error)
	ListObjects(ctx context.Context, prefix string) ([]ObjectSummary, error)
	DeleteObject(ctx context.Context, objectKey string) error
	DeleteObjects(ctx context.Context, objectKeys []string) error
	BuildPublicURL(objectKey string) string
}

type PodMetricHistoryProvider interface {
	IsEnabled() bool
	Query(ctx context.Context, env *domain.Environment, namespace, appName string, startMillis, endMillis int64, stepSeconds int, agg domain.MetricAggregation) ([]PodMetricSeries, error)
}

type ApplicationKey struct {
	Namespace       string
	ApplicationName string
}

type ReplicaUsageStats struct {
	Ordinal        int
	CPUAvgMillis   *int64
	CPUPeakMillis  *int64
	MemAvgBytes    *int64
	MemPeakBytes   *int64
}

func (r ReplicaUsageStats) HasAnyMetric() bool {
	return r.CPUAvgMillis != nil || r.CPUPeakMillis != nil || r.MemAvgBytes != nil || r.MemPeakBytes != nil
}

type EnvironmentResourceUsageProvider interface {
	IsEnabled() bool
	Query(ctx context.Context, env *domain.Environment, window time.Duration) (map[ApplicationKey][]ReplicaUsageStats, error)
}

type ResourceAlertProbe interface {
	PodsSustainedAbove(ctx context.Context, env *domain.Environment, namespace, appName string, metric domain.ResourceMetric, threshold int64, window time.Duration) ([]string, error)
}
