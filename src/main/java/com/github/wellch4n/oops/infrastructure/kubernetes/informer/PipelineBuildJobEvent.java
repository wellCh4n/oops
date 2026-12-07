package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

/**
 * Internal infrastructure event emitted asynchronously when a pipeline build Job transitions to a terminal
 * state or disappears from the cluster, waking up the pipeline scanner without waiting for the next poll tick.
 */
public record PipelineBuildJobEvent(String environmentName, String pipelineId) {
}
