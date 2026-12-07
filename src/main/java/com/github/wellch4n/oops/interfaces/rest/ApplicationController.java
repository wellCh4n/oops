package com.github.wellch4n.oops.interfaces.rest;

import com.github.wellch4n.oops.interfaces.dto.AuthUserPrincipal;
import com.github.wellch4n.oops.application.dto.ActiveDeploymentDto;
import com.github.wellch4n.oops.application.dto.ApplicationConfigDto;
import com.github.wellch4n.oops.application.dto.ApplicationEventView;
import com.github.wellch4n.oops.application.dto.ApplicationPodStatusView;
import com.github.wellch4n.oops.application.dto.ApplicationDto;
import com.github.wellch4n.oops.application.dto.ClusterDomainView;
import com.github.wellch4n.oops.application.dto.LastSuccessfulPipelineDto;
import com.github.wellch4n.oops.application.dto.ApplicationResourceView;
import com.github.wellch4n.oops.application.dto.PodLogRetention;
import com.github.wellch4n.oops.application.dto.PodMetricHistory;
import com.github.wellch4n.oops.application.dto.PodMetricSnapshot;
import com.github.wellch4n.oops.application.dto.NamespaceMigrationCommand;
import com.github.wellch4n.oops.application.dto.NamespaceMigrationResult;
import com.github.wellch4n.oops.application.dto.Page;
import com.github.wellch4n.oops.interfaces.dto.Result;
import com.github.wellch4n.oops.application.dto.ServiceHostConflictView;
import com.github.wellch4n.oops.application.dto.GitBranchView;
import com.github.wellch4n.oops.application.service.ApplicationService;
import com.github.wellch4n.oops.application.service.GitBranchService;
import com.github.wellch4n.oops.application.service.NamespaceMigrationService;
import com.github.wellch4n.oops.application.service.PipelineService;
import com.github.wellch4n.oops.application.service.PodMetricHistoryService;
import com.github.wellch4n.oops.interfaces.sse.SseEventStream;
import com.github.wellch4n.oops.shared.util.ResourceNameChecker;
import jakarta.servlet.http.HttpServletResponse;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;
import org.springframework.http.ContentDisposition;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import java.util.List;

import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.servlet.mvc.method.annotation.SseEmitter;

/**
 * @author wellCh4n
 * @date 2025/7/4
 */

@RestController
@RequestMapping({
        "/api/namespaces/{namespace}/applications",
        "/openapi/namespaces/{namespace}/applications"
})
public class ApplicationController {

    private final ApplicationService applicationService;
    private final PipelineService pipelineService;
    private final NamespaceMigrationService namespaceMigrationService;
    private final PodMetricHistoryService podMetricHistoryService;
    private final GitBranchService gitBranchService;

    public ApplicationController(ApplicationService applicationService,
                                 PipelineService pipelineService,
                                 NamespaceMigrationService namespaceMigrationService,
                                 PodMetricHistoryService podMetricHistoryService,
                                 GitBranchService gitBranchService) {
        this.applicationService = applicationService;
        this.pipelineService = pipelineService;
        this.namespaceMigrationService = namespaceMigrationService;
        this.podMetricHistoryService = podMetricHistoryService;
        this.gitBranchService = gitBranchService;
    }

    @GetMapping("/{name}")
    public Result<ApplicationDto> getApplication(@PathVariable String namespace, @PathVariable String name) {
        return Result.success(applicationService.getApplicationResponse(namespace, name));
    }

    /**
     * The "deploying" marks on the application list. Kept apart from the list endpoint because the
     * list polls this alone — a poll must not re-run the paging, owner-name and build-config
     * lookups that building a page of applications costs.
     */
    @GetMapping("/active-deployments")
    public Result<List<ActiveDeploymentDto>> getActiveDeployments(@PathVariable String namespace) {
        return Result.success(pipelineService.getActiveDeployments(namespace));
    }

    @GetMapping
    public Result<Page<ApplicationDto>> getApplications(@PathVariable String namespace,
                                                             @RequestParam(required = false) String keyword,
                                                             @RequestParam(defaultValue = "1") int page,
                                                             @RequestParam(defaultValue = "10") int size,
                                                             @RequestParam(defaultValue = "false") boolean ownerOnly,
                                                             Authentication authentication) {
        AuthUserPrincipal principal = (AuthUserPrincipal) authentication.getPrincipal();
        return Result.success(applicationService.getApplications(namespace, keyword, page, size, principal.userId(), ownerOnly));
    }

    @PostMapping
    @PreAuthorize("isAuthenticated()")
    public Result<String> createApplication(@PathVariable String namespace,
                                            @RequestBody ApplicationConfigDto.Profile application,
                                            Authentication authentication) {
        ResourceNameChecker.check(application.name());
        AuthUserPrincipal principal = (AuthUserPrincipal) authentication.getPrincipal();
        return Result.success(applicationService.createApplication(namespace, application, principal.userId()));
    }

    @PutMapping("/{name}")
    @PreAuthorize("isAuthenticated()")
    public Result<Boolean> updateApplication(@PathVariable String namespace,
                                             @PathVariable String name,
                                             @RequestBody ApplicationConfigDto.Profile application) {
        return Result.success(applicationService.updateApplication(namespace, name, application));
    }

    @DeleteMapping("/{name}")
    @OpenApiHidden
    @PreAuthorize("isAuthenticated()")
    public Result<Boolean> deleteApplication(@PathVariable String namespace, @PathVariable String name,
                                             Authentication authentication) {
        AuthUserPrincipal principal = (AuthUserPrincipal) authentication.getPrincipal();
        return Result.success(applicationService.deleteApplication(namespace, name, principal.userId()));
    }

    @PostMapping("/{name}/namespace-migration")
    @OpenApiHidden
    @PreAuthorize("isAuthenticated()")
    public Result<NamespaceMigrationResult> migrateNamespace(@PathVariable String namespace,
                                                             @PathVariable String name,
                                                             @RequestBody NamespaceMigrationCommand command,
                                                             Authentication authentication) {
        AuthUserPrincipal principal = (AuthUserPrincipal) authentication.getPrincipal();
        return Result.success(namespaceMigrationService.migrateNamespace(
                namespace, name, command.targetNamespace(), principal.userId()));
    }

    @GetMapping("/{name}/build/config")
    public Result<ApplicationConfigDto.BuildConfig> getApplicationBuildConfig(@PathVariable String namespace,
                                                                              @PathVariable String name) {
        return Result.success(applicationService.getApplicationBuildConfig(namespace, name));
    }

    @GetMapping("/{name}/branches")
    public Result<List<GitBranchView>> getApplicationBranches(@PathVariable String namespace,
                                                       @PathVariable String name,
                                                       @RequestParam String environment) {
        return Result.success(gitBranchService.listBranches(namespace, name, environment));
    }

    @PutMapping("/{name}/build/config")
    @PreAuthorize("isAuthenticated()")
    public Result<Boolean> updateApplicationBuildConfig(@PathVariable String namespace,
                                                        @PathVariable String name,
                                                        @RequestBody ApplicationConfigDto.BuildConfig request) {
        return Result.success(applicationService.updateApplicationBuildConfig(namespace, name, request));
    }

    @GetMapping("/{name}/runtime-spec")
    public Result<ApplicationConfigDto.RuntimeSpec> getApplicationRuntimeSpec(@PathVariable String namespace,
                                                                             @PathVariable String name) {
        return Result.success(applicationService.getApplicationRuntimeSpec(namespace, name));
    }

    @PutMapping("/{name}/runtime-spec")
    @PreAuthorize("isAuthenticated()")
    public Result<Boolean> updateApplicationRuntimeSpec(@PathVariable String namespace,
                                                        @PathVariable String name,
                                                        @RequestBody ApplicationConfigDto.RuntimeSpec request) {
        return Result.success(applicationService.updateApplicationRuntimeSpec(namespace, name, request));
    }

    @GetMapping("/{name}/expert-config")
    public Result<ApplicationConfigDto.ExpertConfig> getApplicationExpertConfig(@PathVariable String namespace,
                                                                                @PathVariable String name) {
        return Result.success(applicationService.getApplicationExpertConfig(namespace, name));
    }

    @PutMapping("/{name}/expert-config")
    @PreAuthorize("isAuthenticated()")
    public Result<Boolean> updateApplicationExpertConfig(@PathVariable String namespace,
                                                         @PathVariable String name,
                                                         @RequestBody ApplicationConfigDto.ExpertConfig request) {
        return Result.success(applicationService.updateApplicationExpertConfig(namespace, name, request));
    }

    @GetMapping("/{name}/resources")
    public Result<List<ApplicationResourceView>> getApplicationResources(@PathVariable String namespace,
                                                                         @PathVariable String name,
                                                                         @RequestParam String environment) {
        return Result.success(applicationService.getApplicationResources(namespace, name, environment));
    }

    @GetMapping("/{name}/metrics")
    public Result<List<PodMetricSnapshot>> getApplicationMetrics(@PathVariable String namespace,
                                                                 @PathVariable String name,
                                                                 @RequestParam String environment) {
        return Result.success(applicationService.getApplicationMetrics(namespace, name, environment));
    }

    @GetMapping("/{name}/metrics/history")
    public Result<PodMetricHistory> getApplicationMetricsHistory(
            @PathVariable String namespace,
            @PathVariable String name,
            @RequestParam String environment,
            @RequestParam(required = false, defaultValue = "1h") String range,
            @RequestParam(required = false, defaultValue = "avg") String agg) {
        return Result.success(podMetricHistoryService.getHistory(namespace, name, environment, range, agg));
    }

    @GetMapping("/{name}/environments")
    public Result<List<ApplicationConfigDto.EnvironmentBinding>> getApplicationEnvironments(
            @PathVariable String namespace,
            @PathVariable String name
    ) {
        return Result.success(applicationService.getApplicationEnvironments(namespace, name));
    }

    @GetMapping("/{name}/last-successful-pipeline")
    public Result<LastSuccessfulPipelineDto> getLastSuccessfulPipeline(@PathVariable String namespace,
                                                                            @PathVariable String name) {
        LastSuccessfulPipelineDto lastPipeline = pipelineService.getLastSuccessfulPipeline(namespace, name);
        return Result.success(lastPipeline);
    }

    @PutMapping("/{name}/environments")
    @PreAuthorize("isAuthenticated()")
    public Result<Boolean> updateApplicationEnvironments(@PathVariable String namespace,
                                                         @PathVariable String name,
                                                         @RequestBody List<ApplicationConfigDto.EnvironmentBinding> configs) {
        return Result.success(applicationService.updateApplicationEnvironments(namespace, name, configs));
    }

    @GetMapping("/{name}/service")
    public Result<ApplicationConfigDto.ServiceConfig> getService(@PathVariable String namespace, @PathVariable String name) {
        return Result.success(applicationService.getApplicationServiceConfig(namespace, name));
    }

    @PutMapping("/{name}/service")
    @PreAuthorize("isAuthenticated()")
    public Result<Boolean> updateService(
            @PathVariable String namespace,
            @PathVariable String name,
            @RequestBody ApplicationConfigDto.ServiceConfig config
    ) {
        return Result.success(applicationService.updateApplicationServiceConfig(namespace, name, config));
    }

    @GetMapping("/{name}/service/host-check")
    public Result<ServiceHostConflictView> checkServiceHost(@PathVariable String namespace, @PathVariable String name,
                                                                @RequestParam String host) {
        return Result.success(applicationService.findHostConflictApplication(namespace, name, host));
    }

    @GetMapping("/{name}/service/cluster-domain")
    public Result<ClusterDomainView> getClusterDomain(@PathVariable String namespace, @PathVariable String name,
                                                          @RequestParam String environment) {
        return Result.success(applicationService.getClusterDomain(namespace, name, environment));
    }

    @GetMapping("/{name}/status")
    public Result<List<ApplicationPodStatusView>> getApplicationStatus(@PathVariable String namespace,
                                                                            @PathVariable String name,
                                                                            @RequestParam String environment) {
        return Result.success(applicationService.getApplicationStatus(namespace, name, environment));
    }

    @GetMapping("/{name}/events")
    public Result<List<ApplicationEventView>> getApplicationEvents(@PathVariable String namespace,
                                                                   @PathVariable String name,
                                                                   @RequestParam String environment,
                                                                   @RequestParam(required = false) Instant since,
                                                                   @RequestParam(required = false) Integer limit) {
        return Result.success(applicationService.getApplicationEvents(namespace, name, environment, since, limit));
    }

    @GetMapping("/{name}/current-image")
    public Result<String> getCurrentImage(@PathVariable String namespace,
                                          @PathVariable String name,
                                          @RequestParam String environment) {
        return Result.success(applicationService.getCurrentImage(namespace, name, environment));
    }

    @GetMapping("/{name}/status/watch")
    public SseEmitter watchApplicationStatus(@PathVariable String namespace,
                                              @PathVariable String name,
                                              @RequestParam String environment) {
        SseEventStream stream = new SseEventStream();
        stream.attach(applicationService.watchApplicationStatus(namespace, name, environment, stream));
        return stream.emitter();
    }

    /**
     * Server-sent {@code log} batches for one pod, tailed and then followed until the container's
     * output ends. The browser's own reconnect sends the last event id back as {@code Last-Event-ID},
     * and the stream resumes after that line.
     */
    @GetMapping("/{name}/pods/{pod}/log")
    public SseEmitter streamPodLog(@PathVariable String namespace,
                                   @PathVariable String name,
                                   @PathVariable String pod,
                                   @RequestParam String environment,
                                   @RequestHeader(value = "Last-Event-ID", required = false) String lastEventId) {
        SseEventStream stream = new SseEventStream();
        stream.attach(applicationService.streamPodLog(namespace, pod, environment, lastEventId, stream));
        return stream.emitter();
    }

    /**
     * The lines one pod logged between {@code since} and {@code until} (RFC3339 instants, either
     * optional) as a plain-text attachment, each line keeping the kubelet's own timestamp in front.
     */
    @GetMapping("/{name}/pods/{pod}/log/download")
    public void downloadPodLog(@PathVariable String namespace,
                               @PathVariable String name,
                               @PathVariable String pod,
                               @RequestParam String environment,
                               @RequestParam(required = false) Instant since,
                               @RequestParam(required = false) Instant until,
                               HttpServletResponse response) throws Exception {
        String fileName = pod + "_" + stampForFileName(since) + "_" + stampForFileName(until) + ".log";
        ContentDisposition disposition = ContentDisposition.attachment()
                .filename(fileName, StandardCharsets.UTF_8)
                .build();
        response.setContentType(MediaType.TEXT_PLAIN_VALUE + ";charset=UTF-8");
        response.setHeader(HttpHeaders.CONTENT_DISPOSITION, disposition.toString());
        applicationService.downloadPodLog(namespace, pod, environment, since, until, response.getOutputStream());
    }

    /** UTC, since the server has no idea what wall clock the caller lives in; the browser renames in its own. */
    private static final DateTimeFormatter FILE_NAME_STAMP = DateTimeFormatter.ofPattern("yyyyMMdd-HHmm'Z'").withZone(ZoneOffset.UTC);

    private static String stampForFileName(Instant instant) {
        if (instant == null) {
            return "any";
        }
        return FILE_NAME_STAMP.format(instant);
    }

    /** The node's kubelet log rotation for this pod, so the download dialog can say how far back a download can reach. */
    @GetMapping("/{name}/pods/{pod}/log/retention")
    public Result<PodLogRetention> getPodLogRetention(@PathVariable String namespace,
                                                      @PathVariable String name,
                                                      @PathVariable String pod,
                                                      @RequestParam String environment) {
        return Result.success(applicationService.getPodLogRetention(namespace, pod, environment));
    }

    @PutMapping("/{name}/pods/{pod}/restart")
    @PreAuthorize("isAuthenticated()")
    public Result<Boolean> restartApplication(@PathVariable String namespace,
                                              @PathVariable String name,
                                              @PathVariable String pod,
                                              @RequestParam String environment) {
        return Result.success(applicationService.restartApplication(namespace, name, pod, environment));
    }

}
