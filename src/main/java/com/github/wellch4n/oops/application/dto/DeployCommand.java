package com.github.wellch4n.oops.application.dto;

import com.github.wellch4n.oops.domain.shared.DeployMode;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;

public record DeployCommand(
        String environment,
        DeployMode deployMode,
        DeployStrategyParam strategy,
        RolloutStrategy rolloutStrategy
) {
    public DeployCommand(String environment, DeployMode deployMode, DeployStrategyParam strategy) {
        this(environment, deployMode, strategy, RolloutStrategy.FULL);
    }
}
