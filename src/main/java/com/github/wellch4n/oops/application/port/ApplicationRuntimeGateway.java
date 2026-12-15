package com.github.wellch4n.oops.application.port;

import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.delivery.RolloutState;
import com.github.wellch4n.oops.domain.delivery.WorkloadBaseline;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.application.dto.ApplicationEventView;
import com.github.wellch4n.oops.application.dto.ApplicationPodStatusView;
import com.github.wellch4n.oops.application.dto.DeploymentHealth;
import java.time.Instant;
import java.util.List;

public interface ApplicationRuntimeGateway {
    void deleteWorkload(Environment environment, String namespace, String applicationName);

    void applyRuntimeSpec(Environment environment,
                          String namespace,
                          String applicationName,
                          ApplicationRuntimeSpec.EnvironmentConfig runtimeSpec);

    List<ApplicationPodStatusView> getPodStatuses(Environment environment, String namespace, String applicationName);

    List<ApplicationEventView> getEvents(Environment environment, String namespace, String applicationName, Instant since, int limit);

    AutoCloseable watchPodStatuses(Environment environment, String namespace, String applicationName, EventStreamSink sink);

    void restartPod(Environment environment, String namespace, String podName);

    /**
     * Triggers a rolling restart of the application's StatefulSet by stamping a
     * {@code kubectl.kubernetes.io/restartedAt} annotation onto the pod template (the same mechanism as
     * {@code kubectl rollout restart}). No-op when the StatefulSet does not exist.
     *
     * <p>The annotation value is truncated to the minute, so multiple calls within the same minute write an
     * identical value and the StatefulSet rolls only once — making the operation safe under a multi-instance
     * deployment where more than one node may run the scheduled-restart scan concurrently.
     */
    void rolloutRestart(Environment environment, String namespace, String applicationName);

    String findInternalServiceDomain(Environment environment, String namespace, String applicationName);

    /**
     * Returns the container image currently running for the application, or {@code null} if the workload does not
     * exist. Used by read queries to highlight which pipeline's artifact is currently live.
     */
    String findCurrentImage(Environment environment, String namespace, String applicationName);

    /**
     * Captures the authoritative container image deployed for the workload directly from the runtime, or {@code null}
     * if no workload exists. Used by destructive workflows such as namespace migration that must not act on an
     * eventually consistent read view.
     */
    default String snapshotDeployedImage(Environment environment, String namespace, String applicationName) {
        return findCurrentImage(environment, namespace, applicationName);
    }

    /**
     * Reads the live workload baseline directly from the cluster so the domain can plan whether a
     * canary rollout is safe to start. Returns {@code null} when no workload exists yet.
     */
    WorkloadBaseline getWorkloadBaseline(Environment environment, String namespace, String applicationName);

    /**
     * Post-deploy health snapshot for a specific pipeline release: whether the workload rollout for
     * {@code pipelineId} has converged onto the target revision and whether any pod of that revision is in a fatal
     * waiting state. Pass {@code null} for {@code rolloutState} on a standard full rollout.
     */
    DeploymentHealth getDeploymentHealth(Environment environment,
                                         String namespace,
                                         String applicationName,
                                         String pipelineId,
                                         RolloutState rolloutState);

    /**
     * Applies the next canary rollout step expressed by {@code nextState}: scaling forward lowers the
     * workload partition, while an aborting state ({@code nextState.isAborting()}) restores the baseline
     * pod template with full rollout partition.
     */
    void applyRolloutStep(Environment environment,
                          String namespace,
                          String applicationName,
                          String pipelineId,
                          RolloutState nextState);
}
