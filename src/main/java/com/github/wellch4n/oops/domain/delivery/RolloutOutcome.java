package com.github.wellch4n.oops.domain.delivery;

/**
 * Action decided by {@link Pipeline#evaluateRollout(RolloutObservation)} for one scan tick of a
 * {@link com.github.wellch4n.oops.domain.shared.PipelineStatus#ROLLING_OUT} pipeline.
 */
public enum RolloutOutcome {
    /** Keep waiting for the next scan tick. */
    WAIT,
    /** Canary step converged cleanly; pause and wait for operator adjustment. */
    PAUSE,
    /** Canary step hit a fatal pod error or timed out; pause with error so operator can inspect or abort. */
    PAUSE_WITH_ERROR,
    /** Rollout converged completely; mark succeeded. */
    SUCCEED,
    /** Canary deployment produced no template diff; clear rollout partition and mark succeeded. */
    SUCCEED_NO_CHANGE,
    /** Canary abort converged back to the baseline revision; mark stopped. */
    ABORTED,
    /** Rollout failed (missing workload, fatal pod error, or timeout); mark failed. */
    FAIL
}
