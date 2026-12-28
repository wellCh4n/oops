package port

import (
	"time"

	"github.com/wellch4n/oops/internal/domain"
)

type ConfigMapItem struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Secret    bool   `json:"secret"`
	MountPath string `json:"mountPath,omitempty"`
	Group     string `json:"group,omitempty"`
	Comment   string `json:"comment,omitempty"`
	Order     *int   `json:"order,omitempty"`
}

type UpdateConfigMapCommand struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Secret    bool   `json:"secret"`
	MountPath string `json:"mountPath,omitempty"`
	Group     string `json:"group,omitempty"`
	Comment   string `json:"comment,omitempty"`
}

type ContainerStatus struct {
	Name         string `json:"name"`
	Image        string `json:"image"`
	Ready        *bool  `json:"ready"`
	RestartCount *int32 `json:"restartCount"`
	StartedAt    string `json:"startedAt,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

type ApplicationPodStatusView struct {
	Name       string            `json:"name"`
	Namespace  string            `json:"namespace"`
	Status     string            `json:"status"`
	PodIP      string            `json:"podIP"`
	NodeName   string            `json:"nodeName"`
	Revision   string            `json:"revision"`
	Containers []ContainerStatus `json:"containers"`
}

type ApplicationEventView struct {
	Time         *time.Time `json:"time"`
	Type         string     `json:"type"`
	ResourceKind string     `json:"resourceKind"`
	ResourceName string     `json:"resourceName"`
	Reason       string     `json:"reason"`
	Message      string     `json:"message"`
	Count        *int32     `json:"count"`
}

type ApplicationResourceView struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Data string `json:"data"`
}

type PodMetricSnapshot struct {
	PodName     string `json:"podName"`
	CPUMillis   int64  `json:"cpuMillis"`
	MemoryBytes int64  `json:"memoryBytes"`
}

type PodMetricPoint struct {
	Timestamp   int64 `json:"timestamp"`
	CPUMillis   int64 `json:"cpuMillis"`
	MemoryBytes int64 `json:"memoryBytes"`
}

type PodMetricSeries struct {
	PodName string           `json:"podName"`
	Points  []PodMetricPoint `json:"points"`
}

type PodMetricHistory struct {
	IntervalSeconds int               `json:"intervalSeconds"`
	Aggregation     string            `json:"aggregation"`
	Series          []PodMetricSeries `json:"series"`
}

type PodLogRetention struct {
	MaxFileSize *string `json:"maxFileSize"`
	MaxFiles    *int    `json:"maxFiles"`
}

type DeploymentHealth struct {
	WorkloadMissing bool
	Progress        domain.RolloutProgress
	DesiredReplicas *int32
	ReadyReplicas   *int32
	FailureReason   string
	NotReadySince   *time.Time
}

func (h *DeploymentHealth) RolloutComplete() bool {
	return h != nil && (h.Progress == domain.RolloutProgressConverged || h.Progress == domain.RolloutProgressNoChange)
}

func (h *DeploymentHealth) HasFailure() bool {
	return h != nil && h.FailureReason != ""
}

func (h *DeploymentHealth) NotReadyLongerThan(now time.Time, timeout time.Duration) bool {
	return h != nil && h.NotReadySince != nil && !h.NotReadySince.Add(timeout).After(now)
}

func (h *DeploymentHealth) ToObservation(now time.Time, timeout time.Duration) *domain.RolloutObservation {
	if h == nil {
		return nil
	}
	return &domain.RolloutObservation{
		WorkloadMissing: h.WorkloadMissing,
		HasFailure:      h.HasFailure(),
		TimedOut:        h.NotReadyLongerThan(now, timeout),
		Progress:        h.Progress,
		FailureMessage:  h.FailureReason,
	}
}

type NodeStatusView struct {
	Name                    string `json:"name"`
	Hostname                string `json:"hostname"`
	Ready                   *bool  `json:"ready"`
	Schedulable             *bool  `json:"schedulable"`
	Roles                   string `json:"roles"`
	InternalIP              string `json:"internalIP"`
	KubeletVersion          string `json:"kubeletVersion"`
	OSImage                 string `json:"osImage"`
	ContainerRuntimeVersion string `json:"containerRuntimeVersion"`
	CPU                     string `json:"cpu"`
	CPUAllocatableMillis    *int64 `json:"cpuAllocatableMillis"`
	Memory                  string `json:"memory"`
	MemoryAllocatableBytes  *int64 `json:"memoryAllocatableBytes"`
	Pods                    string `json:"pods"`
	CreationTimestamp       string `json:"creationTimestamp"`
}

type NodeMetricSnapshot struct {
	NodeName           string `json:"nodeName"`
	CPUMillis          *int64 `json:"cpuMillis"`
	MemoryBytes        *int64 `json:"memoryBytes"`
	CPURequestMillis   *int64 `json:"cpuRequestMillis"`
	CPULimitMillis     *int64 `json:"cpuLimitMillis"`
	MemoryRequestBytes *int64 `json:"memoryRequestBytes"`
	MemoryLimitBytes   *int64 `json:"memoryLimitBytes"`
}

type GitBranchView struct {
	Name          string     `json:"name"`
	CommitID      string     `json:"commitId"`
	CommitMessage *string    `json:"commitMessage"`
	CommitAuthor  *string    `json:"commitAuthor"`
	CommittedAt   *time.Time `json:"committedAt"`
}

type ObjectStorageUploadCommand struct {
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	FileSize    int64  `json:"fileSize"`
}

type ObjectStorageUploadResult struct {
	ObjectKey string            `json:"objectKey"`
	ObjectURL string            `json:"objectUrl"`
	UploadURL string            `json:"uploadUrl"`
	Headers   map[string]string `json:"headers"`
}

type AssetEntry struct {
	Type         string     `json:"type"` // "FOLDER" or "FILE"
	Name         string     `json:"name"`
	Key          string     `json:"key"`
	Size         int64      `json:"size"`
	LastModified *time.Time `json:"lastModified"`
	ContentType  *string    `json:"contentType"`
	PublicURL    *string    `json:"publicUrl"`
	SignedURL    *string    `json:"signedUrl"`
}

type IdeConfigDto struct {
	Settings   string `json:"settings"`
	Env        string `json:"env"`
	Extensions string `json:"extensions"`
}

type CreateIdeCommand struct {
	Name       string `json:"name"`
	Branch     string `json:"branch"`
	Settings   string `json:"settings"`
	Env        string `json:"env"`
	Extensions string `json:"extensions"`
}

type IdeDto struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	HTTPS     bool   `json:"https"`
	CreatedAt string `json:"createdAt"`
	Ready     bool   `json:"ready"`
}

type FeaturesView struct {
	Feishu        bool    `json:"feishu"`
	IDE           bool    `json:"ide"`
	IDEHost       *string `json:"ideHost"`
	IDEHTTPS      bool    `json:"ideHttps"`
	ObjectStorage bool    `json:"objectStorage"`
}

type ClusterDomainView struct {
	InternalDomain  string   `json:"internalDomain"`
	ExternalDomains []string `json:"externalDomains"`
}

type ServiceHostConflictView struct {
	Namespace       string `json:"namespace"`
	ApplicationName string `json:"applicationName"`
	Environment     string `json:"environment"`
}

type ApplicationResourceUsage struct {
	Namespace                 string   `json:"namespace"`
	ApplicationName           string   `json:"applicationName"`
	Description               string   `json:"description"`
	Icon                      *string  `json:"icon"`
	Owner                     string   `json:"owner"`
	OwnerName                 string   `json:"ownerName"`
	Replicas                  *int     `json:"replicas"`
	ReportedPods              int      `json:"reportedPods"`
	CPUAllocatedMillis        *int64   `json:"cpuAllocatedMillis"`
	CPURequestMillis          *int64   `json:"cpuRequestMillis"`
	CPULimitMillis            *int64   `json:"cpuLimitMillis"`
	CPUAllocatedFromLimit     bool     `json:"cpuAllocatedFromLimit"`
	CPUAvgMillis              *int64   `json:"cpuAvgMillis"`
	CPUPeakMillis             *int64   `json:"cpuPeakMillis"`
	CPUAvgUtilizationPercent  *float64 `json:"cpuAvgUtilizationPercent"`
	CPUPeakUtilizationPercent *float64 `json:"cpuPeakUtilizationPercent"`
	CPUAvgIdleMillis          *int64   `json:"cpuAvgIdleMillis"`
	CPUPeakIdleMillis         *int64   `json:"cpuPeakIdleMillis"`
	MemoryAllocatedBytes      *int64   `json:"memoryAllocatedBytes"`
	MemoryRequestBytes        *int64   `json:"memoryRequestBytes"`
	MemoryLimitBytes          *int64   `json:"memoryLimitBytes"`
	MemoryAllocatedFromLimit  bool     `json:"memoryAllocatedFromLimit"`
	MemoryAvgBytes            *int64   `json:"memoryAvgBytes"`
	MemoryPeakBytes           *int64   `json:"memoryPeakBytes"`
	MemoryAvgUtilizationPct   *float64 `json:"memoryAvgUtilizationPercent"`
	MemoryPeakUtilizationPct  *float64 `json:"memoryPeakUtilizationPercent"`
	MemoryAvgIdleBytes        *int64   `json:"memoryAvgIdleBytes"`
	MemoryPeakIdleBytes       *int64   `json:"memoryPeakIdleBytes"`
}

type EnvironmentResourceUsageReport struct {
	Environment                 string                     `json:"environment"`
	Range                       string                     `json:"range"`
	ClusterCPUAllocatableMillis *int64                     `json:"clusterCpuAllocatableMillis"`
	ClusterMemoryAllocBytes     *int64                     `json:"clusterMemoryAllocatableBytes"`
	Applications                []ApplicationResourceUsage `json:"applications"`
}

type NamespaceMigrationResult struct {
	SourceNamespace      string   `json:"sourceNamespace"`
	TargetNamespace      string   `json:"targetNamespace"`
	MigratedEnvironments []string `json:"migratedEnvironments"`
	FailedEnvironments   []string `json:"failedEnvironments"`
}

type LastSuccessfulPipelineDto struct {
	DeployMode      domain.DeployMode            `json:"deployMode"`
	RolloutStrategy domain.RolloutStrategy       `json:"rolloutStrategy"`
	PublishType     domain.ApplicationSourceType `json:"publishType"`
	PublishConfig   *domain.PublishConfig        `json:"publishConfig"`
}

type PipelineStepStatus struct {
	Name       string `json:"name"`
	State      string `json:"state"` // PENDING, RUNNING, SUCCEEDED, FAILED
	ExitCode   *int32 `json:"exitCode"`
	Reason     string `json:"reason,omitempty"`
	StartedAt  string `json:"startedAt,omitempty"`
	FinishedAt string `json:"finishedAt,omitempty"`
}

type PipelineStepsSnapshot struct {
	Phase string               `json:"phase"`
	Steps []PipelineStepStatus `json:"steps"`
}

func (s *PipelineStepsSnapshot) Finished() bool {
	return s != nil && (s.Phase == "Succeeded" || s.Phase == "Failed")
}

type TimestampedLogLine struct {
	Time string `json:"time,omitempty"`
	Text string `json:"text"`
}

type LogBatch struct {
	Lines []TimestampedLogLine `json:"lines"`
}
