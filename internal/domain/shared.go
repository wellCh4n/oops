package domain

type UserRole string

const (
	UserRoleAdmin UserRole = "ADMIN"
	UserRoleUser  UserRole = "USER"
)

type ApplicationSourceType string

const (
	SourceTypeGit   ApplicationSourceType = "GIT"
	SourceTypeZip   ApplicationSourceType = "ZIP"
	SourceTypeImage ApplicationSourceType = "IMAGE"
)

type DeployMode string

const (
	DeployModeImmediate DeployMode = "IMMEDIATE"
	DeployModeManual    DeployMode = "MANUAL"
)

type DockerFileType string

const (
	DockerFileTypeBuiltin DockerFileType = "BUILTIN"
	DockerFileTypeUser    DockerFileType = "USER"
)

type DomainCertMode string

const (
	DomainCertModeAuto     DomainCertMode = "AUTO"
	DomainCertModeUploaded DomainCertMode = "UPLOADED"
)

type ExternalAccountProvider string

const (
	ProviderFeishu ExternalAccountProvider = "FEISHU"
)

type PipelineStatus string

const (
	PipelineStatusInitialized    PipelineStatus = "INITIALIZED"
	PipelineStatusRunning        PipelineStatus = "RUNNING"
	PipelineStatusBuildSucceeded PipelineStatus = "BUILD_SUCCEEDED"
	PipelineStatusDeploying      PipelineStatus = "DEPLOYING"
	PipelineStatusRollingOut     PipelineStatus = "ROLLING_OUT"
	PipelineStatusPaused         PipelineStatus = "PAUSED"
	PipelineStatusStopped        PipelineStatus = "STOPPED"
	PipelineStatusSucceeded      PipelineStatus = "SUCCEEDED"
	PipelineStatusError          PipelineStatus = "ERROR"
)

type PipelineTriggerType string

const (
	TriggerTypeRelease  PipelineTriggerType = "RELEASE"
	TriggerTypeRollback PipelineTriggerType = "ROLLBACK"
)

type RolloutStrategy string

const (
	RolloutStrategyFull   RolloutStrategy = "FULL"
	RolloutStrategyCanary RolloutStrategy = "CANARY"
)

type BuildVariable struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Operator is the minimal view of the user performing an operation for access checks.
type Operator struct {
	UserID  string
	Role    UserRole
	Enabled bool
}

func (o Operator) IsAdmin() bool {
	return o.Role == UserRoleAdmin
}

type ResourceMetric string

const (
	ResourceMetricCPU    ResourceMetric = "CPU"
	ResourceMetricMemory ResourceMetric = "MEMORY"
)

type MetricAggregation string

const (
	MetricAggregationSum MetricAggregation = "SUM"
	MetricAggregationAvg MetricAggregation = "AVG"
	MetricAggregationMax MetricAggregation = "MAX"
)
