package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.domain.delivery.RolloutState;
import io.fabric8.kubernetes.api.model.apps.RollingUpdateStatefulSetStrategyBuilder;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.apps.StatefulSetUpdateStrategyBuilder;

/**
 * Translates domain {@link RolloutState} into Kubernetes StatefulSet {@code rollingUpdate.partition}
 * settings and provides shared partition-reset helpers for non-rollout mutations.
 */
public final class KubernetesRollouts {

    private KubernetesRollouts() {
    }

    public static int partitionOf(RolloutState state) {
        if (state == null || state.isAborting() || state.isFullRollout()) {
            return 0;
        }
        return Math.max(0, state.totalReplicas() - state.targetReplicas());
    }

    public static void applyPartition(StatefulSet statefulSet, int partition) {
        if (statefulSet == null || statefulSet.getSpec() == null) {
            return;
        }
        statefulSet.getSpec().setUpdateStrategy(new StatefulSetUpdateStrategyBuilder()
                .withType("RollingUpdate")
                .withRollingUpdate(new RollingUpdateStatefulSetStrategyBuilder()
                        .withPartition(Math.max(0, partition))
                        .build())
                .build());
    }

    public static void resetPartition(StatefulSet statefulSet) {
        applyPartition(statefulSet, 0);
    }
}
