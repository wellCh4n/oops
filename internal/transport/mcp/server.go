package mcpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

const (
	defaultPodLogLines = 200
	maxPodLogLines     = 1000
	maxPodLogBytes     = 64 * 1024
	defaultEventsLimit = 50
	maxEventsLimit     = 200
)

// UploadStorage is the minimal object storage surface needed by MCP upload tools.
type UploadStorage interface {
	IsEnabled() bool
	CreateUpload(ctx context.Context, namespace, appName string, cmd domain.ObjectStorageUploadCommand) (*domain.ObjectStorageUploadResult, error)
}

type Deps struct {
	Namespaces        *service.NamespaceService
	Environments      *service.EnvironmentService
	Domains           *service.DomainService
	Applications      *service.ApplicationService
	ConfigMaps        *service.ConfigMapService
	Deployments       *service.DeploymentService
	Pipelines         *service.PipelineService
	ObjectStorage     UploadStorage
	AgentPrompt       string
	UserIDFromContext func(context.Context) (string, bool)
}

// NewHandler constructs an authenticated MCP Streamable HTTP handler exposing all OOPS tools.
func NewHandler(deps Deps) http.Handler {
	server := NewServer(deps)
	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		DisableLocalhostProtection: true,
	})
}

// NewServer constructs the configured *mcp.Server with all OOPS MCP tools registered.
func NewServer(deps Deps) *mcp.Server {
	instructions := strings.Join([]string{
		"OOPS Kubernetes PaaS MCP server. Call get_platform_context first to discover namespaces, environments, and domains.",
		"Always confirm with the user before making write or deployment changes.",
		"When configuring runtime resources, CPU values are in cores (e.g. '0.5', '1') and memory values are in Mi without suffix (e.g. '512', '1024'); set replicas >= 1 to start pods.",
		"For ZIP applications, call prepare_zip_upload first, upload the local archive via HTTP PUT, then call deploy_application with sourceType='ZIP' and the returned objectKey.",
		"Application and environment deletion are intentionally not exposed via MCP.",
	}, "\n")
	if trimmed := strings.TrimSpace(deps.AgentPrompt); trimmed != "" {
		instructions = instructions + "\n\n" + trimmed
	}
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "oops-mcp-server",
		Version: "3.0.0",
	}, &mcp.ServerOptions{
		Instructions: instructions,
	})
	server.AddReceivingMiddleware(mcpToolLoggingMiddleware(deps.UserIDFromContext))

	registerDiscoveryTools(server, deps)
	registerApplicationTools(server, deps)
	registerConfigMapTools(server, deps)
	registerDeploymentTools(server, deps)
	registerPipelineTools(server, deps)
	return server
}

func mcpToolLoggingMiddleware(userIDFromContext func(context.Context) (string, bool)) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method != "tools/call" {
				return next(ctx, method, req)
			}
			toolName := ""
			if params, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok && params != nil {
				toolName = params.Name
			}
			operator := ""
			if userIDFromContext != nil {
				operator, _ = userIDFromContext(ctx)
			}
			startedAt := time.Now()
			res, err := next(ctx, method, req)
			durationMs := time.Since(startedAt).Milliseconds()
			if err != nil {
				slog.Warn("MCP tool call failed",
					"tool", toolName,
					"operator", operator,
					"durationMs", durationMs,
					"error", err,
				)
				return res, err
			}
			isErr := false
			if ctr, ok := res.(*mcp.CallToolResult); ok && ctr != nil {
				isErr = ctr.IsError
			}
			if isErr {
				slog.Warn("MCP tool call returned error",
					"tool", toolName,
					"operator", operator,
					"durationMs", durationMs,
				)
			} else {
				slog.Info("MCP tool call completed",
					"tool", toolName,
					"operator", operator,
					"durationMs", durationMs,
				)
			}
			return res, nil
		}
	}
}

func boolPtr(v bool) *bool { return &v }

func readOnlyToolAnnotations(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    true,
		DestructiveHint: boolPtr(false),
		IdempotentHint:  true,
		OpenWorldHint:   boolPtr(false),
	}
}

func writeToolAnnotations(title string, idempotent bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    false,
		DestructiveHint: boolPtr(false),
		IdempotentHint:  idempotent,
		OpenWorldHint:   boolPtr(false),
	}
}

func jsonTextResult(v any) (*mcp.CallToolResult, any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(raw)},
		},
	}, nil, nil
}

func requireUserID(ctx context.Context, deps Deps) (string, error) {
	if deps.UserIDFromContext != nil {
		if uid, ok := deps.UserIDFromContext(ctx); ok && strings.TrimSpace(uid) != "" {
			return uid, nil
		}
	}
	return "", apperr.New("Unauthenticated MCP request")
}

func jsonResult(v any) (*mcp.CallToolResult, any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(raw)},
		},
	}, v, nil
}

func clampInt(v *int, def, minVal, maxVal int) int {
	if v == nil {
		return def
	}
	if *v < minVal {
		return minVal
	}
	if *v > maxVal {
		return maxVal
	}
	return *v
}

// --- Discovery Tools ---

func registerDiscoveryTools(s *mcp.Server, deps Deps) {
	type emptyIn struct{}
	type redactedEnv struct {
		ID                string `json:"id"`
		Name              string `json:"name"`
		WorkNamespace     string `json:"workNamespace"`
		BuildStorageClass string `json:"buildStorageClass"`
	}
	type domainSummary struct {
		ID          string                 `json:"id"`
		Host        string                 `json:"host"`
		Description string                 `json:"description"`
		HTTPS       bool                   `json:"https"`
		CertMode    *domain.DomainCertMode `json:"certMode"`
		Environment string                 `json:"environment"`
	}
	type platformContextOut struct {
		Namespaces   []*domain.Namespace `json:"namespaces"`
		Environments []redactedEnv       `json:"environments"`
		Domains      []domainSummary     `json:"domains"`
		Prompt       string              `json:"prompt,omitempty"`
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_platform_context",
		Description: "List available OOPS namespaces, Kubernetes environments (credentials redacted), and managed domains with their bound environments, plus any operator-configured prompt instructions.",
		Annotations: readOnlyToolAnnotations("Get Platform Context"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, any, error) {
		namespaces, err := deps.Namespaces.GetNamespaces(ctx)
		if err != nil {
			return nil, nil, err
		}
		envs, err := deps.Environments.GetEnvironments(ctx)
		if err != nil {
			return nil, nil, err
		}
		doms, err := deps.Domains.List(ctx)
		if err != nil {
			return nil, nil, err
		}
		redacted := make([]redactedEnv, 0, len(envs))
		for _, e := range envs {
			redacted = append(redacted, redactedEnv{
				ID: e.ID, Name: e.Name, WorkNamespace: e.WorkNamespace, BuildStorageClass: e.BuildStorageClass,
			})
		}
		domList := make([]domainSummary, 0, len(doms))
		for _, d := range doms {
			domList = append(domList, domainSummary{
				ID: d.ID, Host: d.Host, Description: d.Description, HTTPS: d.HTTPS, CertMode: d.CertMode, Environment: d.Environment,
			})
		}
		return jsonResult(platformContextOut{
			Namespaces:   namespaces,
			Environments: redacted,
			Domains:      domList,
			Prompt:       strings.TrimSpace(deps.AgentPrompt),
		})
	})
}

// --- Application Tools ---

func registerApplicationTools(s *mcp.Server, deps Deps) {
	type listAppsIn struct {
		Namespace string `json:"namespace,omitempty" jsonschema:"Namespace name or 'all' (default 'all')"`
		Keyword   string `json:"keyword,omitempty" jsonschema:"Optional search keyword"`
		OwnerOnly bool   `json:"ownerOnly,omitempty" jsonschema:"Only return applications owned by the current user"`
		Page      *int   `json:"page,omitempty" jsonschema:"1-based page number (default 1)"`
		Size      *int   `json:"size,omitempty" jsonschema:"Page size 1..50 (default 20)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_applications",
		Description: "List applications in a namespace (or pass namespace='all' for all namespaces).",
		Annotations: readOnlyToolAnnotations("List Applications"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listAppsIn) (*mcp.CallToolResult, any, error) {
		uid, err := requireUserID(ctx, deps)
		if err != nil {
			return nil, nil, err
		}
		ns := strings.TrimSpace(in.Namespace)
		if ns == "" {
			ns = "all"
		}
		page := clampInt(in.Page, 1, 1, 1000)
		size := clampInt(in.Size, 20, 1, 50)
		res, err := deps.Applications.GetApplicationsPage(ctx, ns, in.Keyword, page, size, uid, in.OwnerOnly)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res)
	})

	type appKeyIn struct {
		Namespace       string `json:"namespace" jsonschema:"Application namespace"`
		ApplicationName string `json:"applicationName" jsonschema:"Application name"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_application_overview",
		Description: "Get the complete configuration summary of an application in one call: profile, build config, bound environments, service exposure, runtime spec, and last successful pipeline.",
		Annotations: readOnlyToolAnnotations("Get Application Overview"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in appKeyIn) (*mcp.CallToolResult, any, error) {
		profile, err := deps.Applications.GetApplicationView(ctx, in.Namespace, in.ApplicationName)
		if err != nil {
			return nil, nil, err
		}
		if profile == nil {
			return nil, nil, apperr.New("Application not found")
		}
		bc, err := deps.Applications.GetBuildConfig(ctx, in.Namespace, in.ApplicationName)
		if err != nil {
			return nil, nil, err
		}
		envs, err := deps.Applications.GetEnvironments(ctx, in.Namespace, in.ApplicationName)
		if err != nil {
			return nil, nil, err
		}
		sc, err := deps.Applications.GetServiceConfig(ctx, in.Namespace, in.ApplicationName)
		if err != nil {
			return nil, nil, err
		}
		rt, err := deps.Applications.GetRuntimeSpec(ctx, in.Namespace, in.ApplicationName)
		if err != nil {
			return nil, nil, err
		}
		last, err := deps.Pipelines.GetLastSuccessfulPipeline(ctx, in.Namespace, in.ApplicationName)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{
			"profile":                profile,
			"buildConfig":            toBuildConfigView(bc),
			"environments":           toEnvironmentBindingsView(envs),
			"serviceConfig":          toServiceConfigView(sc),
			"runtimeSpec":            toRuntimeSpecView(rt),
			"lastSuccessfulPipeline": last,
		})
	})

	type createAppIn struct {
		Namespace       string  `json:"namespace" jsonschema:"Target namespace"`
		ApplicationName string  `json:"applicationName" jsonschema:"Application name (lowercase letters, digits, hyphens)"`
		Description     string  `json:"description,omitempty" jsonschema:"Optional description"`
		Icon            *string `json:"icon,omitempty" jsonschema:"Optional single emoji icon"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_application",
		Description: "Create a new OOPS application in a namespace.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createAppIn) (*mcp.CallToolResult, any, error) {
		uid, err := requireUserID(ctx, deps)
		if err != nil {
			return nil, nil, err
		}
		id, err := deps.Applications.CreateApplication(ctx, in.Namespace, service.ApplicationProfileCommand{
			Name:        in.ApplicationName,
			Description: in.Description,
			Icon:        in.Icon,
			Namespace:   in.Namespace,
		}, uid)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"id": id, "namespace": in.Namespace, "applicationName": in.ApplicationName})
	})

	type mcpBuildEnvIn struct {
		Environment    string                  `json:"environment" jsonschema:"Target environment name"`
		BuildCommand   string                  `json:"buildCommand,omitempty" jsonschema:"Compile command for this environment"`
		BuildVariables *[]domain.BuildVariable `json:"buildVariables,omitempty" jsonschema:"Build variables for this environment. Omit to preserve existing variables; pass [] to clear them. Plaintext, not secrets."`
	}
	type updateBuildIn struct {
		Namespace          string           `json:"namespace"`
		ApplicationName    string           `json:"applicationName"`
		SourceType         string           `json:"sourceType" jsonschema:"GIT, ZIP, or IMAGE"`
		Repository         string           `json:"repository,omitempty"`
		Image              string           `json:"image,omitempty"`
		DockerfileType     string           `json:"dockerfileType,omitempty"`
		DockerfilePath     string           `json:"dockerfilePath,omitempty"`
		DockerfileContent  string           `json:"dockerfileContent,omitempty"`
		BuildImage         string           `json:"buildImage,omitempty"`
		EnvironmentConfigs *[]mcpBuildEnvIn `json:"environmentConfigs,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_application_build",
		Description: "Configure how an application is built or sourced (GIT, ZIP, or IMAGE). Omit buildVariables on an environment to preserve existing variables; pass [] to clear them.",
		Annotations: writeToolAnnotations("Update Application Build", true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateBuildIn) (*mcp.CallToolResult, any, error) {
		rawSource := strings.ToUpper(strings.TrimSpace(in.SourceType))
		if rawSource == "" {
			return nil, nil, apperr.New("Missing required parameter: sourceType")
		}
		st := domain.ApplicationSourceType(rawSource)
		if st != domain.SourceTypeGit && st != domain.SourceTypeZip && st != domain.SourceTypeImage {
			return nil, nil, apperr.Newf("Invalid sourceType: %s", in.SourceType)
		}
		var df *domain.DockerFileConfig
		if in.DockerfileType != "" || in.DockerfilePath != "" || in.DockerfileContent != "" {
			dfType := domain.DockerFileType(strings.ToUpper(strings.TrimSpace(in.DockerfileType)))
			if dfType == "" {
				dfType = domain.DockerFileTypeBuiltin
			}
			df = &domain.DockerFileConfig{Type: dfType, Path: in.DockerfilePath, Content: in.DockerfileContent}
		}
		var envCfgs *[]domain.BuildEnvironmentConfig
		if in.EnvironmentConfigs != nil {
			converted := make([]domain.BuildEnvironmentConfig, 0, len(*in.EnvironmentConfigs))
			for _, item := range *in.EnvironmentConfigs {
				var vars []domain.BuildVariable
				if item.BuildVariables != nil {
					vars = *item.BuildVariables
				}
				converted = append(converted, domain.BuildEnvironmentConfig{
					Environment:    item.Environment,
					BuildCommand:   item.BuildCommand,
					BuildVariables: vars,
				})
			}
			envCfgs = &converted
		}
		if err := deps.Applications.UpdateBuildConfig(ctx, in.Namespace, in.ApplicationName, service.BuildConfigInput{
			SourceType:         st,
			Repository:         in.Repository,
			Image:              in.Image,
			DockerFileConfig:   df,
			BuildImage:         in.BuildImage,
			EnvironmentConfigs: envCfgs,
		}); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"updated": true})
	})

	type updateEnvsIn struct {
		Namespace       string    `json:"namespace"`
		ApplicationName string    `json:"applicationName"`
		Environments    *[]string `json:"environments"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_application_environments",
		Description: "Set the full list of environments bound to an application.",
		Annotations: writeToolAnnotations("Update Application Environments", true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateEnvsIn) (*mcp.CallToolResult, any, error) {
		if in.Environments == nil {
			return nil, nil, apperr.New("Missing required parameter: environments")
		}
		bindings := make([]service.EnvironmentBindingInput, 0, len(*in.Environments))
		for _, e := range *in.Environments {
			bindings = append(bindings, service.EnvironmentBindingInput{Environment: e})
		}
		if err := deps.Applications.UpdateEnvironments(ctx, in.Namespace, in.ApplicationName, bindings); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"updated": true})
	})

	type mcpServiceEnvIn struct {
		Environment       string `json:"environment"`
		Host              string `json:"host,omitempty"`
		HTTPS             *bool  `json:"https,omitempty"`
		BasicAuthEnabled  *bool  `json:"basicAuthEnabled,omitempty"`
		BasicAuthUsername string `json:"basicAuthUsername,omitempty"`
		BasicAuthPassword string `json:"basicAuthPassword,omitempty"`
	}
	type updateServiceIn struct {
		Namespace          string             `json:"namespace"`
		ApplicationName    string             `json:"applicationName"`
		Port               *int               `json:"port,omitempty"`
		InternalPorts      []int              `json:"internalPorts,omitempty"`
		EnvironmentConfigs *[]mcpServiceEnvIn `json:"environmentConfigs,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_application_service",
		Description: "Replace the full service exposure configuration (container port, internal ports, and per-environment external domains).",
		Annotations: writeToolAnnotations("Update Application Service", true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateServiceIn) (*mcp.CallToolResult, any, error) {
		var envCfgs *[]service.ServiceEnvironmentInput
		if in.EnvironmentConfigs != nil {
			converted := make([]service.ServiceEnvironmentInput, 0, len(*in.EnvironmentConfigs))
			for _, item := range *in.EnvironmentConfigs {
				converted = append(converted, service.ServiceEnvironmentInput{
					Environment:       item.Environment,
					Host:              item.Host,
					HTTPS:             item.HTTPS,
					BasicAuthEnabled:  item.BasicAuthEnabled,
					BasicAuthUsername: item.BasicAuthUsername,
					BasicAuthPassword: item.BasicAuthPassword,
				})
			}
			envCfgs = &converted
		}
		if err := deps.Applications.UpdateServiceConfig(ctx, in.Namespace, in.ApplicationName, service.ServiceConfigInput{
			Port:               in.Port,
			InternalPorts:      in.InternalPorts,
			EnvironmentConfigs: envCfgs,
		}); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"updated": true})
	})

	type mcpRuntimeEnvIn struct {
		Environment   string `json:"environment"`
		CPURequest    string `json:"cpuRequest,omitempty" jsonschema:"CPU request in cores (e.g. '0.5', '1')"`
		CPULimit      string `json:"cpuLimit,omitempty" jsonschema:"CPU limit in cores (e.g. '1', '2')"`
		MemoryRequest string `json:"memoryRequest,omitempty" jsonschema:"Memory request in Mi without suffix (e.g. '512')"`
		MemoryLimit   string `json:"memoryLimit,omitempty" jsonschema:"Memory limit in Mi without suffix (e.g. '1024')"`
		Replicas      *int   `json:"replicas,omitempty" jsonschema:"Replica count (>= 1 to run pods)"`
	}
	type mcpProbeIn struct {
		Enabled             *bool  `json:"enabled,omitempty"`
		Path                string `json:"path,omitempty"`
		InitialDelaySeconds *int   `json:"initialDelaySeconds,omitempty"`
		PeriodSeconds       *int   `json:"periodSeconds,omitempty"`
		TimeoutSeconds      *int   `json:"timeoutSeconds,omitempty"`
		FailureThreshold    *int   `json:"failureThreshold,omitempty"`
	}
	type updateRuntimeIn struct {
		Namespace          string             `json:"namespace"`
		ApplicationName    string             `json:"applicationName"`
		EnvironmentConfigs *[]mcpRuntimeEnvIn `json:"environmentConfigs"`
		Liveness           *mcpProbeIn        `json:"liveness,omitempty"`
		Readiness          *mcpProbeIn        `json:"readiness,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_application_runtime",
		Description: "Configure per-environment CPU (cores) / memory (Mi without suffix) requests/limits, replica counts, and health checks. Always include the full environmentConfigs list.",
		Annotations: writeToolAnnotations("Update Application Runtime", true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateRuntimeIn) (*mcp.CallToolResult, any, error) {
		if in.EnvironmentConfigs == nil {
			return nil, nil, apperr.New("Missing required parameter: environmentConfigs")
		}
		envCfgs := make([]domain.RuntimeEnvironmentConfig, 0, len(*in.EnvironmentConfigs))
		for _, item := range *in.EnvironmentConfigs {
			envCfgs = append(envCfgs, domain.RuntimeEnvironmentConfig{
				Environment:   item.Environment,
				CPURequest:    item.CPURequest,
				CPULimit:      item.CPULimit,
				MemoryRequest: item.MemoryRequest,
				MemoryLimit:   item.MemoryLimit,
				Replicas:      item.Replicas,
			})
		}
		var hc *domain.HealthCheck
		if in.Liveness != nil || in.Readiness != nil {
			toProbe := func(p *mcpProbeIn) *domain.Probe {
				if p == nil {
					return nil
				}
				return &domain.Probe{
					Enabled:             p.Enabled,
					Path:                p.Path,
					InitialDelaySeconds: p.InitialDelaySeconds,
					PeriodSeconds:       p.PeriodSeconds,
					TimeoutSeconds:      p.TimeoutSeconds,
					FailureThreshold:    p.FailureThreshold,
				}
			}
			hc = &domain.HealthCheck{Liveness: toProbe(in.Liveness), Readiness: toProbe(in.Readiness)}
		}
		if err := deps.Applications.UpdateRuntimeSpec(ctx, in.Namespace, in.ApplicationName, service.RuntimeSpecInput{
			EnvironmentConfigs: envCfgs,
			HealthCheck:        hc,
		}); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"updated": true})
	})

	type appStatusIn struct {
		Namespace       string `json:"namespace"`
		ApplicationName string `json:"applicationName"`
		Environment     string `json:"environment"`
		EventsLimit     *int   `json:"eventsLimit,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_application_status",
		Description: "Inspect live Kubernetes pod statuses, currently deployed image, and recent Kubernetes events for an application in an environment.",
		Annotations: readOnlyToolAnnotations("Get Application Status"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in appStatusIn) (*mcp.CallToolResult, any, error) {
		limit := clampInt(in.EventsLimit, defaultEventsLimit, 1, maxEventsLimit)
		img, err := deps.Applications.GetCurrentImage(ctx, in.Namespace, in.ApplicationName, in.Environment)
		if err != nil {
			return nil, nil, err
		}
		pods, err := deps.Applications.GetApplicationStatus(ctx, in.Namespace, in.ApplicationName, in.Environment)
		if err != nil {
			return nil, nil, err
		}
		events, err := deps.Applications.GetApplicationEvents(ctx, in.Namespace, in.ApplicationName, in.Environment, nil, limit)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{
			"currentImage": img,
			"pods":         pods,
			"events":       events,
		})
	})

	type podLogsIn struct {
		Namespace       string `json:"namespace"`
		ApplicationName string `json:"applicationName"`
		Environment     string `json:"environment"`
		PodName         string `json:"podName"`
		MaxLines        *int   `json:"maxLines,omitempty"`
		Since           string `json:"since,omitempty"`
		Until           string `json:"until,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_pod_logs",
		Description: "Read the trailing log lines from a pod (capped at 64 KB to keep context bounded).",
		Annotations: readOnlyToolAnnotations("Get Pod Logs"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in podLogsIn) (*mcp.CallToolResult, any, error) {
		lines := clampInt(in.MaxLines, defaultPodLogLines, 1, maxPodLogLines)
		var sinceTime, untilTime time.Time
		if strings.TrimSpace(in.Since) != "" {
			t, err := time.Parse(time.RFC3339, strings.TrimSpace(in.Since))
			if err != nil {
				return nil, nil, apperr.Newf("Invalid timestamp for since: %s", in.Since)
			}
			sinceTime = t
		}
		if strings.TrimSpace(in.Until) != "" {
			t, err := time.Parse(time.RFC3339, strings.TrimSpace(in.Until))
			if err != nil {
				return nil, nil, apperr.Newf("Invalid timestamp for until: %s", in.Until)
			}
			untilTime = t
		}
		capture := newTailLogCapture(maxPodLogBytes)
		if err := deps.Applications.DownloadPodLog(ctx, in.Namespace, in.PodName, in.Environment, sinceTime, untilTime, capture); err != nil {
			return nil, nil, err
		}
		raw := capture.Bytes()
		totalBytes := capture.TotalBytes()
		truncated := capture.Truncated()
		allLines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
		if len(allLines) > lines {
			allLines = allLines[len(allLines)-lines:]
			truncated = true
		}
		return jsonResult(map[string]any{
			"namespace":       in.Namespace,
			"applicationName": in.ApplicationName,
			"environment":     in.Environment,
			"podName":         in.PodName,
			"truncated":       truncated,
			"totalBytes":      totalBytes,
			"logs":            strings.Join(allLines, "\n"),
		})
	})
}

// --- ConfigMap Tools ---

func registerConfigMapTools(s *mcp.Server, deps Deps) {
	type getCMIn struct {
		Namespace       string `json:"namespace"`
		ApplicationName string `json:"applicationName"`
		Environment     string `json:"environment"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_application_config_items",
		Description: "Read ConfigMap and Secret environment variables and mounted config files for an application in an environment.",
		Annotations: readOnlyToolAnnotations("Get Application Config Items"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getCMIn) (*mcp.CallToolResult, any, error) {
		items, err := deps.ConfigMaps.GetConfigMaps(ctx, in.Namespace, in.ApplicationName, in.Environment)
		if err != nil {
			return nil, nil, err
		}
		return jsonTextResult(items)
	})

	type updateCMIn struct {
		Namespace       string                           `json:"namespace"`
		ApplicationName string                           `json:"applicationName"`
		Environment     string                           `json:"environment"`
		Items           *[]domain.UpdateConfigMapCommand `json:"items"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_application_config_items",
		Description: "Replace all ConfigMap/Secret env vars and mounted config files for an application in an environment. Always call get_application_config_items first and include existing entries to keep.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateCMIn) (*mcp.CallToolResult, any, error) {
		if in.Items == nil {
			return nil, nil, apperr.New("Missing required parameter: items")
		}
		if err := deps.ConfigMaps.UpdateConfigMap(ctx, in.Namespace, in.ApplicationName, in.Environment, *in.Items); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"updated": true})
	})
}

// --- Deployment Tools ---

func registerDeploymentTools(s *mcp.Server, deps Deps) {
	type prepareZipIn struct {
		Namespace       string `json:"namespace"`
		ApplicationName string `json:"applicationName"`
		FileName        string `json:"fileName"`
		FileSize        int64  `json:"fileSize"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "prepare_zip_upload",
		Description: "Create a one-time presigned S3 PUT URL for uploading a local ZIP archive before deploying a ZIP application.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in prepareZipIn) (*mcp.CallToolResult, any, error) {
		res, err := deps.ObjectStorage.CreateUpload(ctx, in.Namespace, in.ApplicationName, domain.ObjectStorageUploadCommand{
			FileName:    in.FileName,
			ContentType: "application/zip",
			FileSize:    in.FileSize,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{
			"objectKey":    res.ObjectKey,
			"uploadUrl":    res.UploadURL,
			"headers":      res.Headers,
			"curlTemplate": buildCurlTemplate(res),
			"nextStep":     "Upload your local ZIP archive to uploadUrl with HTTP PUT, then call deploy_application with sourceType='ZIP' and objectKey='" + res.ObjectKey + "'.",
		})
	})

	type deployIn struct {
		Namespace       string `json:"namespace"`
		ApplicationName string `json:"applicationName"`
		Environment     string `json:"environment"`
		SourceType      string `json:"sourceType"`
		Branch          string `json:"branch,omitempty"`
		ObjectKey       string `json:"objectKey,omitempty"`
		URL             string `json:"url,omitempty"`
		Tag             string `json:"tag,omitempty"`
		DeployMode      string `json:"deployMode,omitempty"`
		RolloutStrategy string `json:"rolloutStrategy,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "deploy_application",
		Description: "Trigger a new deployment pipeline for an application (GIT, ZIP, or IMAGE).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deployIn) (*mcp.CallToolResult, any, error) {
		uid, err := requireUserID(ctx, deps)
		if err != nil {
			return nil, nil, err
		}
		rawSource := strings.ToUpper(strings.TrimSpace(in.SourceType))
		if rawSource == "" {
			return nil, nil, apperr.New("Missing required parameter: sourceType")
		}
		st := domain.ApplicationSourceType(rawSource)
		if st != domain.SourceTypeGit && st != domain.SourceTypeZip && st != domain.SourceTypeImage {
			return nil, nil, apperr.Newf("Invalid sourceType: %s", in.SourceType)
		}
		dm, err := domain.ParseDeployMode(domain.DeployMode(strings.ToUpper(strings.TrimSpace(in.DeployMode))))
		if err != nil {
			return nil, nil, err
		}
		rs, err := domain.ParseRolloutStrategy(domain.RolloutStrategy(strings.ToUpper(strings.TrimSpace(in.RolloutStrategy))))
		if err != nil {
			return nil, nil, err
		}
		tag := strings.TrimSpace(in.Tag)
		if st == domain.SourceTypeImage && tag == "" {
			tag = "latest"
		}
		pipelineID, err := deps.Deployments.DeployApplication(ctx, in.Namespace, in.ApplicationName, service.DeployCommand{
			Environment:     in.Environment,
			DeployMode:      dm,
			RolloutStrategy: rs,
			Strategy: &service.DeployStrategyInput{
				Type:      st,
				Branch:    in.Branch,
				ObjectKey: in.ObjectKey,
				URL:       in.URL,
				Tag:       tag,
			},
		}, uid)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{
			"pipelineId":      pipelineID,
			"namespace":       in.Namespace,
			"applicationName": in.ApplicationName,
			"environment":     in.Environment,
			"sourceType":      string(st),
			"deployMode":      string(dm),
			"rolloutStrategy": string(rs),
		})
	})
}

// --- Pipeline Tools ---

func registerPipelineTools(s *mcp.Server, deps Deps) {
	type listPipelinesIn struct {
		Namespace       string `json:"namespace,omitempty"`
		ApplicationName string `json:"applicationName,omitempty"`
		Environment     string `json:"environment,omitempty"`
		Mine            bool   `json:"mine,omitempty"`
		Page            *int   `json:"page,omitempty"`
		Size            *int   `json:"size,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_pipelines",
		Description: "List deployment pipelines. Pass namespace='all' and/or applicationName='all' to query across scopes.",
		Annotations: readOnlyToolAnnotations("List Pipelines"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listPipelinesIn) (*mcp.CallToolResult, any, error) {
		ns := strings.TrimSpace(in.Namespace)
		if ns == "" {
			ns = "all"
		}
		appName := strings.TrimSpace(in.ApplicationName)
		if appName == "" {
			appName = "all"
		}
		var operatorID string
		if in.Mine {
			uid, err := requireUserID(ctx, deps)
			if err != nil {
				return nil, nil, err
			}
			operatorID = uid
		}
		res, err := deps.Pipelines.GetPipelinesPage(ctx, ns, appName, in.Environment, operatorID, clampInt(in.Page, 1, 1, 1000), clampInt(in.Size, 10, 1, 50))
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res)
	})

	type pipelineKeyIn struct {
		Namespace       string `json:"namespace"`
		ApplicationName string `json:"applicationName"`
		PipelineID      string `json:"pipelineId"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_pipeline",
		Description: "Get details of a single deployment pipeline.",
		Annotations: readOnlyToolAnnotations("Get Pipeline"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pipelineKeyIn) (*mcp.CallToolResult, any, error) {
		p, err := deps.Pipelines.GetPipelineDetail(ctx, in.Namespace, in.ApplicationName, in.PipelineID)
		if err != nil {
			return nil, nil, err
		}
		if p == nil {
			return nil, nil, apperr.New("Pipeline not found")
		}
		return jsonResult(p)
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "deploy_pipeline",
		Description: "Trigger deployment for a pipeline parked in BUILD_SUCCEEDED (manual deploy mode).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pipelineKeyIn) (*mcp.CallToolResult, any, error) {
		uid, err := requireUserID(ctx, deps)
		if err != nil {
			return nil, nil, err
		}
		if err := deps.Pipelines.DeployPipeline(ctx, in.Namespace, in.ApplicationName, in.PipelineID, uid); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"deployed": true, "pipelineId": in.PipelineID})
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "rollback_pipeline",
		Description: "Roll back an application by creating a new rollback pipeline that redeploys the artifact from a previous successful pipeline.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pipelineKeyIn) (*mcp.CallToolResult, any, error) {
		uid, err := requireUserID(ctx, deps)
		if err != nil {
			return nil, nil, err
		}
		newID, err := deps.Pipelines.Rollback(ctx, in.Namespace, in.ApplicationName, in.PipelineID, uid)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"pipelineId": newID})
	})

	type adjustRolloutIn struct {
		Namespace       string `json:"namespace"`
		ApplicationName string `json:"applicationName"`
		PipelineID      string `json:"pipelineId"`
		TargetReplicas  int    `json:"targetReplicas"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "adjust_pipeline_rollout",
		Description: "Adjust a canary pipeline's target new-version replica count (0..totalReplicas).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in adjustRolloutIn) (*mcp.CallToolResult, any, error) {
		uid, err := requireUserID(ctx, deps)
		if err != nil {
			return nil, nil, err
		}
		res, err := deps.Pipelines.AdjustRollout(ctx, in.Namespace, in.ApplicationName, in.PipelineID, in.TargetReplicas, uid)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res)
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "stop_pipeline",
		Description: "Stop an active pipeline.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pipelineKeyIn) (*mcp.CallToolResult, any, error) {
		uid, err := requireUserID(ctx, deps)
		if err != nil {
			return nil, nil, err
		}
		if err := deps.Pipelines.StopPipeline(ctx, in.Namespace, in.ApplicationName, in.PipelineID, uid); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"stopped": true, "pipelineId": in.PipelineID})
	})
}

// --- MCP wire views & bounded log helper ---

type buildConfigView struct {
	ID                 string                          `json:"id"`
	CreatedTime        time.Time                       `json:"createdTime"`
	Namespace          string                          `json:"namespace"`
	ApplicationName    string                          `json:"applicationName"`
	SourceType         domain.ApplicationSourceType    `json:"sourceType"`
	Repository         string                          `json:"repository"`
	Image              string                          `json:"image"`
	DockerFileConfig   *domain.DockerFileConfig        `json:"dockerFileConfig"`
	BuildImage         string                          `json:"buildImage"`
	EnvironmentConfigs []domain.BuildEnvironmentConfig `json:"environmentConfigs"`
}

func toBuildConfigView(cfg *domain.ApplicationBuildConfig) *buildConfigView {
	if cfg == nil {
		return nil
	}
	st := cfg.SourceType
	if st == "" {
		st = domain.SourceTypeGit
	}
	return &buildConfigView{
		ID:                 cfg.ID,
		CreatedTime:        cfg.CreatedTime,
		Namespace:          cfg.Namespace,
		ApplicationName:    cfg.ApplicationName,
		SourceType:         st,
		Repository:         cfg.Repository(),
		Image:              cfg.Image(),
		DockerFileConfig:   cfg.DockerFileConfig,
		BuildImage:         cfg.BuildImage,
		EnvironmentConfigs: cfg.EnvironmentConfigs,
	}
}

type environmentBindingView struct {
	ID              string    `json:"id"`
	CreatedTime     time.Time `json:"createdTime"`
	Namespace       string    `json:"namespace"`
	ApplicationName string    `json:"applicationName"`
	Environment     string    `json:"environment"`
}

func toEnvironmentBindingsView(bindings []domain.ApplicationEnvironment) []environmentBindingView {
	out := make([]environmentBindingView, 0, len(bindings))
	for _, b := range bindings {
		out = append(out, environmentBindingView{
			ID:              b.ID,
			CreatedTime:     b.CreatedTime,
			Namespace:       b.Namespace,
			ApplicationName: b.ApplicationName,
			Environment:     b.Environment,
		})
	}
	return out
}

type serviceEnvironmentView struct {
	Environment          string  `json:"environment"`
	Host                 string  `json:"host"`
	HTTPS                *bool   `json:"https"`
	BasicAuthEnabled     *bool   `json:"basicAuthEnabled"`
	BasicAuthUsername    string  `json:"basicAuthUsername"`
	BasicAuthPassword    *string `json:"basicAuthPassword"`
	BasicAuthPasswordSet bool    `json:"basicAuthPasswordSet"`
}

type serviceConfigView struct {
	ID                 string                   `json:"id"`
	CreatedTime        time.Time                `json:"createdTime"`
	Namespace          string                   `json:"namespace"`
	ApplicationName    string                   `json:"applicationName"`
	Port               *int                     `json:"port"`
	InternalPorts      []int                    `json:"internalPorts"`
	EnvironmentConfigs []serviceEnvironmentView `json:"environmentConfigs"`
}

func toServiceConfigView(cfg *domain.ApplicationServiceConfig) *serviceConfigView {
	if cfg == nil {
		return nil
	}
	envs := make([]serviceEnvironmentView, 0, len(cfg.EnvironmentConfigs))
	for _, item := range cfg.EnvironmentConfigs {
		envs = append(envs, serviceEnvironmentView{
			Environment:          item.Environment,
			Host:                 item.Host,
			HTTPS:                item.HTTPS,
			BasicAuthEnabled:     item.BasicAuthEnabled,
			BasicAuthUsername:    item.BasicAuthUsername,
			BasicAuthPassword:    nil,
			BasicAuthPasswordSet: strings.TrimSpace(item.BasicAuthPasswordHash) != "",
		})
	}
	return &serviceConfigView{
		ID:                 cfg.ID,
		CreatedTime:        cfg.CreatedTime,
		Namespace:          cfg.Namespace,
		ApplicationName:    cfg.ApplicationName,
		Port:               cfg.Port,
		InternalPorts:      cfg.InternalPorts,
		EnvironmentConfigs: envs,
	}
}

type runtimeSpecView struct {
	ID                 string                            `json:"id"`
	CreatedTime        time.Time                         `json:"createdTime"`
	Namespace          string                            `json:"namespace"`
	ApplicationName    string                            `json:"applicationName"`
	EnvironmentConfigs []domain.RuntimeEnvironmentConfig `json:"environmentConfigs"`
	HealthCheck        *domain.HealthCheck               `json:"healthCheck"`
}

func toRuntimeSpecView(spec *domain.ApplicationRuntimeSpec) *runtimeSpecView {
	if spec == nil {
		return nil
	}
	return &runtimeSpecView{
		ID:                 spec.ID,
		CreatedTime:        spec.CreatedTime,
		Namespace:          spec.Namespace,
		ApplicationName:    spec.ApplicationName,
		EnvironmentConfigs: spec.EnvironmentConfigs,
		HealthCheck:        spec.HealthCheck,
	}
}

func buildCurlTemplate(upload *domain.ObjectStorageUploadResult) string {
	var b strings.Builder
	b.WriteString("curl -fsSL -X PUT")
	if len(upload.Headers) > 0 {
		keys := make([]string, 0, len(upload.Headers))
		for k := range upload.Headers {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteString(" -H '")
			b.WriteString(k)
			b.WriteString(": ")
			b.WriteString(upload.Headers[k])
			b.WriteString("'")
		}
	}
	b.WriteString(" --data-binary @<path-to-zip> '")
	b.WriteString(upload.UploadURL)
	b.WriteString("'")
	return b.String()
}

type tailLogCapture struct {
	limit      int
	buf        []byte
	totalBytes int64
	truncated  bool
}

func newTailLogCapture(limit int) *tailLogCapture {
	return &tailLogCapture{limit: limit}
}

func (c *tailLogCapture) Write(p []byte) (int, error) {
	n := len(p)
	c.totalBytes += int64(n)
	if n == 0 || c.limit <= 0 {
		return n, nil
	}
	if n >= c.limit {
		if len(c.buf) > 0 || n > c.limit {
			c.truncated = true
		}
		c.buf = append(c.buf[:0], p[n-c.limit:]...)
		return n, nil
	}
	if len(c.buf)+n > c.limit {
		c.truncated = true
		drop := len(c.buf) + n - c.limit
		copy(c.buf, c.buf[drop:])
		c.buf = c.buf[:len(c.buf)-drop]
	}
	c.buf = append(c.buf, p...)
	return n, nil
}

func (c *tailLogCapture) Bytes() []byte     { return c.buf }
func (c *tailLogCapture) TotalBytes() int64 { return c.totalBytes }
func (c *tailLogCapture) Truncated() bool   { return c.truncated }
