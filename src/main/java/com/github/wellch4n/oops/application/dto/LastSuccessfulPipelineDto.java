package com.github.wellch4n.oops.application.dto;

import com.github.wellch4n.oops.domain.delivery.PublishConfig;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.DeployMode;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;

public record LastSuccessfulPipelineDto(
        DeployMode deployMode,
        RolloutStrategy rolloutStrategy,
        ApplicationSourceType publishType,
        PublishConfig publishConfig
) {
}
