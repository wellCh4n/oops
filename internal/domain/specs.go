package domain

import "time"

type RuntimeSpecUpdateResult struct {
	ApplicationFound bool
	Updated          bool
	RuntimeSpec      *ApplicationRuntimeSpec
}

type ExpertConfigUpdateResult struct {
	ApplicationFound bool
	Updated          bool
	ExpertConfig     *ApplicationExpertConfig
}

type PipelineBuildSubmission struct {
	PipelineID string
	Artifact   string
}

type PipelineJobStatus string

const (
	PipelineJobStatusUnknown   PipelineJobStatus = "UNKNOWN"
	PipelineJobStatusRunning   PipelineJobStatus = "RUNNING"
	PipelineJobStatusSucceeded PipelineJobStatus = "SUCCEEDED"
	PipelineJobStatusFailed    PipelineJobStatus = "FAILED"
)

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

type ObjectSummary struct {
	Key          string
	Size         int64
	LastModified time.Time
}

type DirectoryListing struct {
	Folders []string
	Files   []ObjectSummary
}

type ApplicationKey struct {
	Namespace       string
	ApplicationName string
}

type ReplicaUsageStats struct {
	Ordinal       int
	CPUAvgMillis  *int64
	CPUPeakMillis *int64
	MemAvgBytes   *int64
	MemPeakBytes  *int64
}

func (r ReplicaUsageStats) HasAnyMetric() bool {
	return r.CPUAvgMillis != nil || r.CPUPeakMillis != nil || r.MemAvgBytes != nil || r.MemPeakBytes != nil
}
