package com.github.wellch4n.oops.interfaces.mcp;

import com.github.wellch4n.oops.application.dto.Page;
import com.github.wellch4n.oops.application.dto.PipelineDto;
import com.github.wellch4n.oops.application.service.PipelineService;
import java.util.Map;
import org.apache.commons.lang3.StringUtils;
import org.springframework.ai.mcp.annotation.McpTool;
import org.springframework.ai.mcp.annotation.McpToolParam;
import org.springframework.stereotype.Component;

@Component
public class PipelineMcpTools {

    private static final String FIELD_NAMESPACE = "namespace";
    private static final String FIELD_APPLICATION_NAME = "applicationName";
    private static final String FIELD_PIPELINE_ID = "pipelineId";

    private final PipelineService pipelineService;

    public PipelineMcpTools(PipelineService pipelineService) {
        this.pipelineService = pipelineService;
    }

    @McpTool(
            name = "list_pipelines",
            description = "List deployment pipelines. Pass namespace='all' and/or applicationName='all' to query across scopes.",
            annotations = @McpTool.McpAnnotations(
                    title = "List Pipelines",
                    readOnlyHint = true,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public Page<PipelineDto> listPipelines(
            @McpToolParam(description = "Namespace name or 'all' (default 'all')", required = false)
            String namespace,
            @McpToolParam(description = "Application name or 'all' (default 'all')", required = false)
            String applicationName,
            @McpToolParam(description = "Optional environment filter", required = false)
            String environment,
            @McpToolParam(description = "Only show pipelines triggered by the current user", required = false)
            Boolean mine,
            @McpToolParam(description = "1-based page number (default 1)", required = false)
            Integer page,
            @McpToolParam(description = "Page size, 1..50 (default 10)", required = false)
            Integer size
    ) {
        String resolvedNamespace = StringUtils.defaultIfBlank(namespace, "all");
        String resolvedAppName = StringUtils.defaultIfBlank(applicationName, "all");
        int resolvedPage = McpToolContext.clamp(page, 1, 1, 1000);
        int resolvedSize = McpToolContext.clamp(size, 10, 1, 50);
        String operatorId = Boolean.TRUE.equals(mine) ? McpToolContext.currentUserId() : null;
        return pipelineService.getPipelines(
                resolvedNamespace, resolvedAppName, environment, operatorId, resolvedPage, resolvedSize);
    }

    @McpTool(
            name = "get_pipeline",
            description = "Get the current status, artifact, error message, and metadata of a specific pipeline.",
            annotations = @McpTool.McpAnnotations(
                    title = "Get Pipeline",
                    readOnlyHint = true,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public PipelineDto getPipeline(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Pipeline ID") String pipelineId
    ) {
        return pipelineService.getPipelineDetail(
                McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE),
                McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME),
                McpToolContext.requireNonBlank(pipelineId, FIELD_PIPELINE_ID)
        );
    }

    @McpTool(
            name = "deploy_pipeline",
            description = "Deploy a MANUAL pipeline that has reached BUILD_SUCCEEDED status.",
            annotations = @McpTool.McpAnnotations(
                    title = "Deploy Built Pipeline",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = false,
                    openWorldHint = false
            )
    )
    public Map<String, Object> deployPipeline(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Pipeline ID") String pipelineId
    ) {
        String validPipelineId = McpToolContext.requireNonBlank(pipelineId, FIELD_PIPELINE_ID);
        boolean started = pipelineService.deployPipeline(
                McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE),
                McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME),
                validPipelineId,
                McpToolContext.currentUserId()
        );
        return Map.of("started", started, FIELD_PIPELINE_ID, validPipelineId);
    }

    @McpTool(
            name = "rollback_pipeline",
            description = "Roll back an application by creating a new rollback pipeline that redeploys the artifact "
                    + "from a previous successful pipeline.",
            annotations = @McpTool.McpAnnotations(
                    title = "Rollback Pipeline",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = false,
                    openWorldHint = false
            )
    )
    public Map<String, Object> rollbackPipeline(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Target historical successful pipeline ID") String pipelineId
    ) {
        String targetPipelineId = McpToolContext.requireNonBlank(pipelineId, FIELD_PIPELINE_ID);
        String rollbackPipelineId = pipelineService.rollback(
                McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE),
                McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME),
                targetPipelineId,
                McpToolContext.currentUserId()
        );
        return Map.of(FIELD_PIPELINE_ID, rollbackPipelineId, "rolledBackFrom", targetPipelineId);
    }

    @McpTool(
            name = "adjust_pipeline_rollout",
            description = "Adjust a canary pipeline's target new-version replica count (0..totalReplicas). Pass 0 to "
                    + "abort and restore the previous version, or totalReplicas to promote to full rollout.",
            annotations = @McpTool.McpAnnotations(
                    title = "Adjust Canary Rollout",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = false,
                    openWorldHint = false
            )
    )
    public PipelineDto adjustPipelineRollout(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Pipeline ID") String pipelineId,
            @McpToolParam(description = "Target number of replicas running the new version (0..totalReplicas)")
            int targetReplicas
    ) {
        return pipelineService.adjustRollout(
                McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE),
                McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME),
                McpToolContext.requireNonBlank(pipelineId, FIELD_PIPELINE_ID),
                targetReplicas,
                McpToolContext.currentUserId()
        );
    }

    @McpTool(
            name = "stop_pipeline",
            description = "Stop an active pipeline that is currently running, deploying, or rolling out.",
            annotations = @McpTool.McpAnnotations(
                    title = "Stop Pipeline",
                    readOnlyHint = false,
                    destructiveHint = true,
                    idempotentHint = false,
                    openWorldHint = false
            )
    )
    public Map<String, Object> stopPipeline(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Pipeline ID") String pipelineId
    ) {
        String validPipelineId = McpToolContext.requireNonBlank(pipelineId, FIELD_PIPELINE_ID);
        boolean stopped = pipelineService.stopPipeline(
                McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE),
                McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME),
                validPipelineId,
                McpToolContext.currentUserId()
        );
        return Map.of("stopped", stopped, FIELD_PIPELINE_ID, validPipelineId);
    }
}
