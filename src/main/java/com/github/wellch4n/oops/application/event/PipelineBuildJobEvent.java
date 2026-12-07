package com.github.wellch4n.oops.application.event;

/**
 * Published asynchronously by a runtime adapter when a pipeline build job transitions to a terminal state or
 * disappears from the runtime environment, waking up the build scan without waiting for its next poll tick.
 */
public record PipelineBuildJobEvent(String environment, String pipelineId) {
}
