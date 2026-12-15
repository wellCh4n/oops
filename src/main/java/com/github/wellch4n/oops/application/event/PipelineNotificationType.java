package com.github.wellch4n.oops.application.event;

public enum PipelineNotificationType {
    CREATED,
    BUILD_SUCCEEDED,
    DEPLOYING,
    ROLLING_OUT,
    ROLLOUT_PAUSED,
    SUCCEEDED,
    FAILED,
    STOPPED
}
