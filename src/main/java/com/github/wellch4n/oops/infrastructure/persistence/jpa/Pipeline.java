package com.github.wellch4n.oops.infrastructure.persistence.jpa;

import com.github.wellch4n.oops.domain.delivery.PipelineBuildConfig;
import com.github.wellch4n.oops.domain.delivery.PublishConfig;
import com.github.wellch4n.oops.domain.delivery.RolloutState;
import com.github.wellch4n.oops.domain.shared.DeployMode;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import com.github.wellch4n.oops.domain.shared.PipelineTriggerType;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;
import com.github.wellch4n.oops.infrastructure.persistence.jpa.converter.PipelineBuildConfigConverter;
import com.github.wellch4n.oops.infrastructure.persistence.jpa.converter.PublishConfigConverter;
import com.github.wellch4n.oops.infrastructure.persistence.jpa.converter.RolloutStateConverter;
import jakarta.persistence.Column;
import jakarta.persistence.Convert;
import jakarta.persistence.Entity;
import jakarta.persistence.EnumType;
import jakarta.persistence.Enumerated;
import java.time.LocalDateTime;
import lombok.Data;
import lombok.EqualsAndHashCode;

/**
 * @author wellCh4n
 * @date 2025/7/5
 */

@Data
@Entity
@EqualsAndHashCode(callSuper = true)
public class Pipeline extends BaseDataObject {

    private String namespace;

    private String applicationName;

    private PipelineStatus status;

    private String artifact;

    private String environment;

    @Enumerated(EnumType.STRING)
    private ApplicationSourceType publishType;

    @Column(name = "publish_config", columnDefinition = "TEXT")
    @Convert(converter = PublishConfigConverter.class)
    private PublishConfig publishConfig;

    @Column(name = "build_config", columnDefinition = "TEXT")
    @Convert(converter = PipelineBuildConfigConverter.class)
    private PipelineBuildConfig buildConfig;

    private DeployMode deployMode;

    @Enumerated(EnumType.STRING)
    private RolloutStrategy rolloutStrategy;

    @Column(name = "rollout_state", columnDefinition = "TEXT")
    @Convert(converter = RolloutStateConverter.class)
    private RolloutState rolloutState;

    private String operatorId;

    private String message;

    @Enumerated(EnumType.STRING)
    private PipelineTriggerType triggerType;

    private String rollbackFromPipelineId;

    private LocalDateTime finishedTime;

    public String getName() {
        return String.format("%s-pipeline-%s", applicationName, getId());
    }
}
