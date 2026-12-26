package com.github.wellch4n.oops.interfaces.mcp;

import com.github.wellch4n.oops.application.dto.ApplicationConfigDto;
import com.github.wellch4n.oops.application.dto.ApplicationDto;
import com.github.wellch4n.oops.application.dto.ApplicationEventView;
import com.github.wellch4n.oops.application.dto.ApplicationPodStatusView;
import com.github.wellch4n.oops.application.dto.LastSuccessfulPipelineDto;
import com.github.wellch4n.oops.application.dto.Page;
import com.github.wellch4n.oops.application.service.ApplicationService;
import com.github.wellch4n.oops.application.service.PipelineService;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.BuildVariable;
import com.github.wellch4n.oops.domain.shared.DockerFileType;
import com.github.wellch4n.oops.shared.exception.BizException;
import com.github.wellch4n.oops.shared.util.ResourceNameChecker;
import java.io.IOException;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import org.apache.commons.lang3.StringUtils;
import org.springframework.ai.mcp.annotation.McpTool;
import org.springframework.ai.mcp.annotation.McpToolParam;
import org.springframework.stereotype.Component;

@Component
public class ApplicationMcpTools {

    private static final String FIELD_NAMESPACE = "namespace";
    private static final String FIELD_APPLICATION_NAME = "applicationName";
    private static final String FIELD_ENVIRONMENT = "environment";
    private static final String KEY_UPDATED = "updated";
    private static final int DEFAULT_POD_LOG_LINES = 200;
    private static final int MAX_POD_LOG_LINES = 1000;
    private static final int MAX_POD_LOG_BYTES = 64 * 1024;
    private static final int DEFAULT_EVENTS_LIMIT = 50;
    private static final int MAX_EVENTS_LIMIT = 200;

    private final ApplicationService applicationService;
    private final PipelineService pipelineService;

    public ApplicationMcpTools(ApplicationService applicationService,
                               PipelineService pipelineService) {
        this.applicationService = applicationService;
        this.pipelineService = pipelineService;
    }

    public record BuildEnvironmentInput(
            String environment,
            @McpToolParam(description = "Compile command for this environment", required = false)
            String buildCommand,
            @McpToolParam(description = "Build variables for this environment. Omit to preserve existing "
                    + "variables; pass [] to clear them. Plaintext, not secrets.", required = false)
            List<BuildVariable> buildVariables
    ) {
    }

    public record ServiceEnvironmentInput(
            String environment,
            String host,
            Boolean https,
            Boolean basicAuthEnabled,
            String basicAuthUsername,
            String basicAuthPassword
    ) {
    }

    public record RuntimeEnvironmentInput(
            String environment,
            String cpuRequest,
            String cpuLimit,
            String memoryRequest,
            String memoryLimit,
            Integer replicas
    ) {
    }

    public record ProbeInput(
            Boolean enabled,
            String path,
            Integer initialDelaySeconds,
            Integer periodSeconds,
            Integer timeoutSeconds,
            Integer failureThreshold
    ) {
    }

    public record CreateApplicationResult(String id, String namespace, String applicationName) {
    }

    public record ApplicationOverviewResult(
            ApplicationDto profile,
            ApplicationConfigDto.BuildConfig buildConfig,
            List<ApplicationConfigDto.EnvironmentBinding> environments,
            ApplicationConfigDto.ServiceConfig serviceConfig,
            ApplicationConfigDto.RuntimeSpec runtimeSpec,
            LastSuccessfulPipelineDto lastSuccessfulPipeline
    ) {
    }

    public record ApplicationStatusResult(
            String currentImage,
            List<ApplicationPodStatusView> pods,
            List<ApplicationEventView> events
    ) {
    }

    public record PodLogsResult(
            String namespace,
            String applicationName,
            String environment,
            String podName,
            boolean truncated,
            long totalBytes,
            String logs
    ) {
    }

    @McpTool(
            name = "list_applications",
            description = "List applications in a namespace (or pass namespace='all' for all namespaces).",
            annotations = @McpTool.McpAnnotations(
                    title = "List Applications",
                    readOnlyHint = true,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public Page<ApplicationDto> listApplications(
            @McpToolParam(description = "Namespace name, or 'all' (default 'all')", required = false)
            String namespace,
            @McpToolParam(description = "Optional application name substring filter", required = false)
            String keyword,
            @McpToolParam(description = "Only return applications owned by the current user", required = false)
            Boolean ownerOnly,
            @McpToolParam(description = "1-based page number (default 1)", required = false)
            Integer page,
            @McpToolParam(description = "Page size, 1..50 (default 20)", required = false)
            Integer size
    ) {
        String resolvedNamespace = StringUtils.defaultIfBlank(namespace, "all");
        int resolvedPage = McpToolContext.clamp(page, 1, 1, 1000);
        int resolvedSize = McpToolContext.clamp(size, 20, 1, 50);
        return applicationService.getApplications(
                resolvedNamespace, keyword, resolvedPage, resolvedSize,
                McpToolContext.currentUserId(), Boolean.TRUE.equals(ownerOnly));
    }

    @McpTool(
            name = "get_application_overview",
            description = "Get the complete configuration summary of an application in one call: profile, build config, "
                    + "bound environments, service exposure, runtime spec, and last successful pipeline.",
            annotations = @McpTool.McpAnnotations(
                    title = "Get Application Overview",
                    readOnlyHint = true,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public ApplicationOverviewResult getApplicationOverview(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        ApplicationDto profile = applicationService.getApplicationResponse(validNamespace, validAppName);
        if (profile == null) {
            throw new BizException("Application not found");
        }
        return new ApplicationOverviewResult(
                profile,
                applicationService.getApplicationBuildConfig(validNamespace, validAppName),
                applicationService.getApplicationEnvironments(validNamespace, validAppName),
                applicationService.getApplicationServiceConfig(validNamespace, validAppName),
                applicationService.getApplicationRuntimeSpec(validNamespace, validAppName),
                pipelineService.getLastSuccessfulPipeline(validNamespace, validAppName)
        );
    }

    @McpTool(
            name = "create_application",
            description = "Create a new OOPS application in a namespace. Application names must follow Kubernetes naming "
                    + "(lowercase letters, digits, hyphens).",
            annotations = @McpTool.McpAnnotations(
                    title = "Create Application",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = false,
                    openWorldHint = false
            )
    )
    public CreateApplicationResult createApplication(
            @McpToolParam(description = "Target namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Short description of the application", required = false) String description
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        ResourceNameChecker.check(validAppName);

        ApplicationConfigDto.Profile profile = new ApplicationConfigDto.Profile(
                null, null, validAppName, description, null, validNamespace, null, null, null
        );
        String applicationId = applicationService.createApplication(validNamespace, profile, McpToolContext.currentUserId());
        return new CreateApplicationResult(applicationId, validNamespace, validAppName);
    }

    @McpTool(
            name = "update_application_build",
            description = "Configure how an application is built or sourced. Supports GIT, ZIP, and IMAGE. "
                    + "For dockerfileType='USER', dockerfileContent is required. "
                    + "For sourceType='IMAGE', pass image without a tag (Dockerfile/buildImage/buildCommands are dropped). "
                    + "Passing environmentConfigs replaces the full list of per-environment build configs: "
                    + "include every environment to keep, or omit the field to leave the stored list unchanged. "
                    + "Inside an environment entry, omitting buildVariables preserves that environment's existing "
                    + "variables, whereas an explicit empty array [] clears them. "
                    + "Build variables are plaintext, not secrets: they are passed to the image build as --build-arg "
                    + "and remain readable in the image history.",
            annotations = @McpTool.McpAnnotations(
                    title = "Update Application Build Config",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public Map<String, Object> updateApplicationBuild(
            @McpToolParam(description = "Target namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Build source type: GIT, ZIP, or IMAGE") String sourceType,
            @McpToolParam(description = "Git repository URL (required when sourceType=GIT)", required = false)
            String repository,
            @McpToolParam(description = "Prebuilt image name without tag (required when sourceType=IMAGE)", required = false)
            String image,
            @McpToolParam(description = "Optional container image used for compile commands", required = false)
            String buildImage,
            @McpToolParam(description = "Dockerfile mode for GIT/ZIP: BUILTIN or USER", required = false)
            String dockerfileType,
            @McpToolParam(description = "Dockerfile path in source (for BUILTIN, e.g. 'Dockerfile')", required = false)
            String dockerfilePath,
            @McpToolParam(description = "Inline Dockerfile text (required when dockerfileType=USER)", required = false)
            String dockerfileContent,
            @McpToolParam(description = "Per-environment compile commands and build variables. Passing this list "
                    + "replaces the full stored list (include every environment to keep); omit the field to leave "
                    + "existing configs unchanged. Inside an entry, omit buildVariables to preserve existing "
                    + "variables, or pass [] to clear them. Build variables are plaintext, not secrets, and are "
                    + "exposed in image history as --build-arg.", required = false)
            List<BuildEnvironmentInput> environmentConfigs
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        ApplicationSourceType resolvedSourceType =
                McpToolContext.parseEnum(McpToolContext.requireNonBlank(sourceType, "sourceType"),
                        ApplicationSourceType.class, "sourceType");
        DockerFileType resolvedDockerFileType =
                McpToolContext.parseEnum(dockerfileType, DockerFileType.class, "dockerfileType");

        ApplicationConfigDto.DockerFileConfig dockerFileConfig = null;
        if (resolvedSourceType != ApplicationSourceType.IMAGE
                && (resolvedDockerFileType != null || dockerfilePath != null || dockerfileContent != null)) {
            dockerFileConfig = new ApplicationConfigDto.DockerFileConfig(
                    resolvedDockerFileType != null ? resolvedDockerFileType : DockerFileType.BUILTIN,
                    dockerfilePath,
                    dockerfileContent
            );
        }

        List<ApplicationConfigDto.BuildEnvironmentConfig> envConfigs = environmentConfigs == null
                ? null
                : environmentConfigs.stream()
                        .filter(entry -> entry != null)
                        .map(entry -> new ApplicationConfigDto.BuildEnvironmentConfig(
                                entry.environment(), entry.buildCommand(), entry.buildVariables()))
                        .toList();

        ApplicationConfigDto.BuildConfig config = new ApplicationConfigDto.BuildConfig(
                null, null, validNamespace, validAppName, resolvedSourceType,
                repository, image, dockerFileConfig, buildImage, envConfigs
        );
        return Map.of(KEY_UPDATED, applicationService.updateApplicationBuildConfig(validNamespace, validAppName, config));
    }

    @McpTool(
            name = "update_application_environments",
            description = "Set the full list of environments bound to an application. An application must be bound to "
                    + "an environment before it can be deployed there.",
            annotations = @McpTool.McpAnnotations(
                    title = "Update Application Environments",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public Map<String, Object> updateApplicationEnvironments(
            @McpToolParam(description = "Target namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Environment names to bind") List<String> environments
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        if (environments == null) {
            throw new BizException("Missing required parameter: environments");
        }
        List<ApplicationConfigDto.EnvironmentBinding> bindings = environments.stream()
                .map(environmentName -> new ApplicationConfigDto.EnvironmentBinding(
                        null, null, validNamespace, validAppName,
                        McpToolContext.requireNonBlank(environmentName, "environments[]")))
                .toList();
        boolean updated = applicationService.updateApplicationEnvironments(validNamespace, validAppName, bindings);
        return Map.of(KEY_UPDATED, updated, "environments", environments);
    }

    @McpTool(
            name = "update_application_service",
            description = "Configure container port, internal ports, and per-environment external hostnames/HTTPS. "
                    + "Note: replaces the full service config; include all environment hosts you want to keep.",
            annotations = @McpTool.McpAnnotations(
                    title = "Update Application Service Config",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public Map<String, Object> updateApplicationService(
            @McpToolParam(description = "Target namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Primary container port (e.g. 8080)") int port,
            @McpToolParam(description = "Optional extra cluster-internal ports", required = false)
            List<Integer> internalPorts,
            @McpToolParam(description = "Per-environment external host configurations", required = false)
            List<ServiceEnvironmentInput> environmentConfigs
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        List<ApplicationConfigDto.ServiceEnvironmentConfig> envConfigs = environmentConfigs == null
                ? List.of()
                : environmentConfigs.stream()
                        .map(entry -> new ApplicationConfigDto.ServiceEnvironmentConfig(
                                entry.environment(),
                                entry.host(),
                                Boolean.TRUE.equals(entry.https()),
                                entry.basicAuthEnabled(),
                                entry.basicAuthUsername(),
                                entry.basicAuthPassword(),
                                null))
                        .toList();
        ApplicationConfigDto.ServiceConfig config = new ApplicationConfigDto.ServiceConfig(
                null, null, validNamespace, validAppName, port, internalPorts, envConfigs
        );
        return Map.of(KEY_UPDATED, applicationService.updateApplicationServiceConfig(validNamespace, validAppName, config));
    }

    @McpTool(
            name = "update_application_runtime",
            description = "Configure per-environment CPU/memory/replicas and optional liveness/readiness probes. "
                    + "CPU is in cores without suffix (e.g. '0.5', '1'); memory is in Mi without suffix (e.g. '128'). "
                    + "Remember: replicas default to 0 until configured here.",
            annotations = @McpTool.McpAnnotations(
                    title = "Update Application Runtime Spec",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public Map<String, Object> updateApplicationRuntime(
            @McpToolParam(description = "Target namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Per-environment resource & replica settings")
            List<RuntimeEnvironmentInput> environmentConfigs,
            @McpToolParam(description = "Optional HTTP liveness probe configuration", required = false)
            ProbeInput liveness,
            @McpToolParam(description = "Optional HTTP readiness probe configuration", required = false)
            ProbeInput readiness
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        if (environmentConfigs == null) {
            throw new BizException("Missing required parameter: environmentConfigs");
        }
        List<ApplicationConfigDto.RuntimeEnvironmentConfig> envConfigs = environmentConfigs.stream()
                .map(entry -> new ApplicationConfigDto.RuntimeEnvironmentConfig(
                        entry.environment(),
                        entry.cpuRequest(),
                        entry.cpuLimit(),
                        entry.memoryRequest(),
                        entry.memoryLimit(),
                        entry.replicas()))
                .toList();
        ApplicationConfigDto.HealthCheck healthCheck = (liveness == null && readiness == null)
                ? null
                : new ApplicationConfigDto.HealthCheck(toProbeDto(liveness), toProbeDto(readiness));

        ApplicationConfigDto.RuntimeSpec spec = new ApplicationConfigDto.RuntimeSpec(
                null, null, validNamespace, validAppName, envConfigs, healthCheck
        );
        return Map.of(KEY_UPDATED, applicationService.updateApplicationRuntimeSpec(validNamespace, validAppName, spec));
    }

    @McpTool(
            name = "get_application_status",
            description = "Inspect live Kubernetes pod statuses, currently deployed image, and recent Kubernetes events "
                    + "for an application in an environment.",
            annotations = @McpTool.McpAnnotations(
                    title = "Get Application Status",
                    readOnlyHint = true,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public ApplicationStatusResult getApplicationStatus(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Target environment name") String environment,
            @McpToolParam(description = "Max recent events to return, 1..200 (default 50)", required = false)
            Integer eventsLimit
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        String validEnv = McpToolContext.requireNonBlank(environment, FIELD_ENVIRONMENT);
        int limit = McpToolContext.clamp(eventsLimit, DEFAULT_EVENTS_LIMIT, 1, MAX_EVENTS_LIMIT);

        return new ApplicationStatusResult(
                applicationService.getCurrentImage(validNamespace, validAppName, validEnv),
                applicationService.getApplicationStatus(validNamespace, validAppName, validEnv),
                applicationService.getApplicationEvents(validNamespace, validAppName, validEnv, null, limit)
        );
    }

    @McpTool(
            name = "get_pod_logs",
            description = "Read the trailing log lines from a pod (capped at 64 KB to keep context bounded). "
                    + "Call get_application_status first to obtain pod names.",
            annotations = @McpTool.McpAnnotations(
                    title = "Get Pod Logs",
                    readOnlyHint = true,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public PodLogsResult getPodLogs(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Target environment name") String environment,
            @McpToolParam(description = "Pod name from get_application_status") String podName,
            @McpToolParam(description = "Maximum trailing lines, 1..1000 (default 200)", required = false)
            Integer maxLines,
            @McpToolParam(description = "Optional RFC3339 start timestamp", required = false)
            String since,
            @McpToolParam(description = "Optional RFC3339 end timestamp", required = false)
            String until
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        String validEnv = McpToolContext.requireNonBlank(environment, FIELD_ENVIRONMENT);
        String validPod = McpToolContext.requireNonBlank(podName, "podName");
        int lines = McpToolContext.clamp(maxLines, DEFAULT_POD_LOG_LINES, 1, MAX_POD_LOG_LINES);
        Instant sinceInstant = McpToolContext.parseInstant(since, "since");
        Instant untilInstant = McpToolContext.parseInstant(until, "until");

        McpToolContext.TailLogCapture capture = McpToolContext.tailCapture(MAX_POD_LOG_BYTES);
        try {
            applicationService.downloadPodLog(validNamespace, validPod, validEnv, sinceInstant, untilInstant, capture);
        } catch (IOException exception) {
            throw new BizException("Failed to read pod logs: " + exception.getMessage());
        }
        return new PodLogsResult(
                validNamespace, validAppName, validEnv, validPod,
                capture.isTruncated(), capture.totalBytes(), capture.tailText(lines)
        );
    }

    private static ApplicationConfigDto.Probe toProbeDto(ProbeInput probe) {
        if (probe == null) {
            return null;
        }
        return new ApplicationConfigDto.Probe(
                probe.enabled(),
                probe.path(),
                probe.initialDelaySeconds(),
                probe.periodSeconds(),
                probe.timeoutSeconds(),
                probe.failureThreshold()
        );
    }
}
