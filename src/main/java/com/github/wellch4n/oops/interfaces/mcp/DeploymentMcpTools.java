package com.github.wellch4n.oops.interfaces.mcp;

import com.github.wellch4n.oops.application.dto.DeployCommand;
import com.github.wellch4n.oops.application.dto.DeployStrategyParam;
import com.github.wellch4n.oops.application.dto.GitDeployStrategyParam;
import com.github.wellch4n.oops.application.dto.ImageDeployStrategyParam;
import com.github.wellch4n.oops.application.dto.ObjectStorageUploadCommand;
import com.github.wellch4n.oops.application.dto.ObjectStorageUploadResult;
import com.github.wellch4n.oops.application.dto.ZipDeployStrategyParam;
import com.github.wellch4n.oops.application.port.ObjectStorage;
import com.github.wellch4n.oops.application.service.DeploymentService;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.DeployMode;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.util.Map;
import org.apache.commons.lang3.StringUtils;
import org.springframework.ai.mcp.annotation.McpTool;
import org.springframework.ai.mcp.annotation.McpToolParam;
import org.springframework.stereotype.Component;

@Component
public class DeploymentMcpTools {

    private static final String FIELD_NAMESPACE = "namespace";
    private static final String FIELD_APPLICATION_NAME = "applicationName";
    private static final String ZIP_CONTENT_TYPE = "application/zip";

    private final DeploymentService deploymentService;
    private final ObjectStorage objectStorage;

    public DeploymentMcpTools(DeploymentService deploymentService, ObjectStorage objectStorage) {
        this.deploymentService = deploymentService;
        this.objectStorage = objectStorage;
    }

    public record ZipUploadPreparationResult(
            String objectKey,
            String uploadUrl,
            Map<String, String> headers,
            String curlTemplate,
            String nextStep
    ) {
    }

    public record DeployApplicationResult(
            String pipelineId,
            String namespace,
            String applicationName,
            String environment,
            String sourceType,
            String deployMode,
            String rolloutStrategy
    ) {
    }

    @McpTool(
            name = "prepare_zip_upload",
            description = "Create a one-time presigned S3 PUT URL for uploading a local ZIP archive before deploying "
                    + "a ZIP application. After uploading the archive via HTTP PUT (for example with curl), call "
                    + "deploy_application with sourceType='ZIP' and the returned objectKey.",
            annotations = @McpTool.McpAnnotations(
                    title = "Prepare ZIP Source Upload",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = false,
                    openWorldHint = false
            )
    )
    public ZipUploadPreparationResult prepareZipUpload(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "ZIP file name ending with '.zip'") String fileName,
            @McpToolParam(description = "Exact ZIP file size in bytes") long fileSize
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        String validFileName = McpToolContext.requireNonBlank(fileName, "fileName");

        ObjectStorageUploadResult upload = objectStorage.createUpload(
                validNamespace,
                validAppName,
                new ObjectStorageUploadCommand(validFileName, fileSize, ZIP_CONTENT_TYPE)
        );
        return new ZipUploadPreparationResult(
                upload.objectKey(),
                upload.uploadUrl(),
                upload.headers(),
                buildCurlTemplate(upload),
                "Upload your local ZIP archive to uploadUrl with HTTP PUT, then call deploy_application "
                        + "with sourceType='ZIP' and objectKey='" + upload.objectKey() + "'."
        );
    }

    @McpTool(
            name = "deploy_application",
            description = "Trigger an application deployment and immediately return the pipelineId (does not block for "
                    + "build completion; poll get_pipeline to track progress). Pass branch for GIT, objectKey "
                    + "(from prepare_zip_upload) or url for ZIP, or tag for IMAGE.",
            annotations = @McpTool.McpAnnotations(
                    title = "Deploy Application",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = false,
                    openWorldHint = false
            )
    )
    public DeployApplicationResult deployApplication(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Target environment name") String environment,
            @McpToolParam(description = "Must match the application's configured source type: GIT, ZIP, or IMAGE")
            String sourceType,
            @McpToolParam(description = "IMMEDIATE deploys automatically; MANUAL stops at BUILD_SUCCEEDED (default IMMEDIATE)", required = false)
            String deployMode,
            @McpToolParam(description = "FULL rolls out all replicas at once; CANARY updates 1 replica first and pauses (default FULL)", required = false)
            String rolloutStrategy,
            @McpToolParam(description = "Git branch name (optional for GIT)", required = false)
            String branch,
            @McpToolParam(description = "Uploaded objectKey from prepare_zip_upload (for ZIP)", required = false)
            String objectKey,
            @McpToolParam(description = "Public HTTP(S) ZIP download URL (alternative to objectKey for ZIP)", required = false)
            String url,
            @McpToolParam(description = "Image tag without image name (for IMAGE, default 'latest')", required = false)
            String tag
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        String validEnv = McpToolContext.requireNonBlank(environment, "environment");
        ApplicationSourceType resolvedSourceType =
                McpToolContext.parseEnum(McpToolContext.requireNonBlank(sourceType, "sourceType"),
                        ApplicationSourceType.class, "sourceType");
        DeployMode parsedDeployMode = McpToolContext.parseEnum(deployMode, DeployMode.class, "deployMode");
        DeployMode resolvedDeployMode = parsedDeployMode != null ? parsedDeployMode : DeployMode.IMMEDIATE;
        RolloutStrategy parsedRolloutStrategy = McpToolContext.parseEnum(rolloutStrategy, RolloutStrategy.class, "rolloutStrategy");
        RolloutStrategy resolvedRolloutStrategy = parsedRolloutStrategy != null ? parsedRolloutStrategy : RolloutStrategy.FULL;
        DeployStrategyParam strategy = buildDeployStrategy(resolvedSourceType, branch, objectKey, url, tag);

        String pipelineId = deploymentService.deployApplication(
                validNamespace,
                validAppName,
                new DeployCommand(validEnv, resolvedDeployMode, strategy, resolvedRolloutStrategy),
                McpToolContext.currentUserId()
        );
        return new DeployApplicationResult(
                pipelineId, validNamespace, validAppName, validEnv,
                resolvedSourceType.name(), resolvedDeployMode.name(), resolvedRolloutStrategy.name()
        );
    }

    private static DeployStrategyParam buildDeployStrategy(ApplicationSourceType sourceType,
                                                           String branch,
                                                           String objectKey,
                                                           String url,
                                                           String tag) {
        return switch (sourceType) {
            case GIT -> new GitDeployStrategyParam(StringUtils.defaultString(branch));
            case ZIP -> {
                if (StringUtils.isBlank(objectKey) && StringUtils.isBlank(url)) {
                    throw new BizException(
                            "Either objectKey (from prepare_zip_upload) or url is required for ZIP deployment");
                }
                yield new ZipDeployStrategyParam(objectKey, url, null);
            }
            case IMAGE -> new ImageDeployStrategyParam(StringUtils.defaultIfBlank(tag, "latest"));
        };
    }

    private static String buildCurlTemplate(ObjectStorageUploadResult upload) {
        StringBuilder command = new StringBuilder("curl -fsSL -X PUT");
        if (upload.headers() != null) {
            for (Map.Entry<String, String> entry : upload.headers().entrySet()) {
                command.append(" -H '")
                        .append(entry.getKey())
                        .append(": ")
                        .append(entry.getValue())
                        .append("'");
            }
        }
        command.append(" --data-binary @<path-to-zip> '")
                .append(upload.uploadUrl())
                .append("'");
        return command.toString();
    }
}
