package com.github.wellch4n.oops.domain.delivery;

/**
 * Live progression of a rollout observed from the cluster.
 */
public enum RolloutProgress {
    /** Pods are still rolling out or not yet ready. */
    IN_PROGRESS,
    /** Current canary step converged (updated canary pods and baseline pods are all ready). */
    STEP_CONVERGED,
    /** Entire workload converged onto the target state (full rollout or abort complete). */
    CONVERGED,
    /** Pod template has no diff against the baseline revision; no pods will be updated. */
    NO_CHANGE
}
