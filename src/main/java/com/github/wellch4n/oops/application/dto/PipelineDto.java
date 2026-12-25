package com.github.wellch4n.oops.application.dto;

import com.github.wellch4n.oops.domain.delivery.Pipeline;
import com.github.wellch4n.oops.domain.delivery.PipelineBuildConfig;
import com.github.wellch4n.oops.domain.delivery.PublishConfig;
import com.github.wellch4n.oops.domain.delivery.RolloutState;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.DeployMode;
import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import com.github.wellch4n.oops.domain.shared.PipelineTriggerType;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;
import java.time.LocalDateTime;

public record PipelineDto(
        String id,
        LocalDateTime createdTime,
        LocalDateTime finishedTime,
        String namespace,
        String applicationName,
        String name,
        PipelineStatus status,
        String artifact,
        String environment,
        ApplicationSourceType publishType,
        PublishConfig publishConfig,
        /** What the build was started with; {@code null} when the pipeline ran no build or predates the snapshot. */
        PipelineBuildConfig buildConfig,
        DeployMode deployMode,
        RolloutStrategy rolloutStrategy,
        RolloutState rolloutState,
        String operatorId,
        String operatorName,
        String message,
        PipelineTriggerType triggerType,
        String rollbackFromPipelineId,
        /** The application's emoji, so a list spanning applications can draw the same mark as the application list. */
        String applicationIcon,
        boolean canStop,
        boolean canAdjustRollout,
        boolean rolloutActive
) {
    public static PipelineDto from(Pipeline pipeline, String operatorName, String applicationIcon) {
        return new PipelineDto(
                pipeline.getId(),
                pipeline.getCreatedTime(),
                pipeline.getFinishedTime(),
                pipeline.getNamespace(),
                pipeline.getApplicationName(),
                pipeline.getName(),
                pipeline.getStatus(),
                pipeline.getArtifact(),
                pipeline.getEnvironment(),
                pipeline.getPublishType(),
                pipeline.getPublishConfig(),
                pipeline.getBuildConfig(),
                pipeline.getDeployMode(),
                pipeline.effectiveRolloutStrategy(),
                pipeline.getRolloutState(),
                pipeline.getOperatorId(),
                operatorName,
                pipeline.getMessage(),
                pipeline.getTriggerType(),
                pipeline.getRollbackFromPipelineId(),
                applicationIcon,
                pipeline.canUserStop(),
                pipeline.canAdjustRollout(),
                pipeline.isRolloutActive()
        );
    }
}
