package kubernetes

import (
	"github.com/wellch4n/oops/internal/port"
)

var (
	_ port.EnvironmentGateway             = (*Gateway)(nil)
	_ port.ClusterNodeGateway             = (*Gateway)(nil)
	_ port.ServiceAccountGateway          = (*Gateway)(nil)
	_ port.ConfigMapGateway               = (*Gateway)(nil)
	_ port.ApplicationExpertConfigGateway = (*Gateway)(nil)
	_ port.ApplicationMetricsGateway      = (*Gateway)(nil)
	_ port.ApplicationRuntimeGateway      = (*Gateway)(nil)
	_ port.ArtifactDeploymentExecutor     = (*Gateway)(nil)
	_ port.PipelineBuildExecutor          = (*Gateway)(nil)
	_ port.PipelineJobGateway             = (*Gateway)(nil)
	_ port.PipelineLogStreamGateway       = (*Gateway)(nil)
	_ port.PodLogStreamGateway            = (*Gateway)(nil)
	_ port.TerminalSessionGateway         = (*Gateway)(nil)
	_ port.PodFileSystemGateway           = (*Gateway)(nil)
	_ port.IDEGateway                     = (*Gateway)(nil)
	_ port.SandboxExecutionGateway        = (*SandboxGateway)(nil)
)
