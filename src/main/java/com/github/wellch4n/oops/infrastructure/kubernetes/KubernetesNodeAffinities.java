package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.domain.application.ApplicationExpertConfig;
import io.fabric8.kubernetes.api.model.Affinity;
import io.fabric8.kubernetes.api.model.AffinityBuilder;
import io.fabric8.kubernetes.api.model.NodeAffinity;
import io.fabric8.kubernetes.api.model.NodeSelector;
import io.fabric8.kubernetes.api.model.NodeSelectorRequirement;
import io.fabric8.kubernetes.api.model.NodeSelectorTerm;
import java.util.List;
import java.util.Optional;

/**
 * Builds and parses the {@link Affinity} that pins an application's pods to a fixed set of nodes.
 *
 * <p>Node affinity is used to fix which cluster nodes an application runs on — most commonly so that
 * its egress traffic always leaves through the same node(s) and presents a stable outbound IP. We match
 * on the built-in {@code kubernetes.io/hostname} label (present on every node) with a hard
 * {@code requiredDuringSchedulingIgnoredDuringExecution} rule, so pods that cannot land on a selected
 * node stay Pending rather than drifting elsewhere.
 */
public final class KubernetesNodeAffinities {

    public static final String HOSTNAME_LABEL = "kubernetes.io/hostname";
    public static final String IN_OPERATOR = "In";

    private KubernetesNodeAffinities() {
    }

    /**
     * @return an {@link Affinity} restricting scheduling to {@code nodeNames}, or {@code null} when the
     * list is null/empty (meaning "no constraint" — the pod schedules freely).
     */
    public static Affinity requireNodes(List<String> nodeNames) {
        if (nodeNames == null || nodeNames.isEmpty()) {
            return null;
        }
        return new AffinityBuilder()
                .withNewNodeAffinity()
                    .withNewRequiredDuringSchedulingIgnoredDuringExecution()
                        .addNewNodeSelectorTerm()
                            .addNewMatchExpression()
                                .withKey(HOSTNAME_LABEL)
                                .withOperator(IN_OPERATOR)
                                .withValues(nodeNames)
                            .endMatchExpression()
                        .endNodeSelectorTerm()
                    .endRequiredDuringSchedulingIgnoredDuringExecution()
                .endNodeAffinity()
                .build();
    }

    /**
     * Extracts the pinned hostnames from an {@link Affinity} when it matches OOPS's hostname-{@code In} convention
     * (or has no required node affinity at all, returning an empty list). Returns {@link Optional#empty()} when the
     * workload carries a custom/complex {@code requiredDuringSchedulingIgnoredDuringExecution} rule (e.g. zone
     * selectors, multiple terms, {@code NotIn}, or {@code matchFields}) that cannot be losslessly represented as
     * OOPS's {@code nodeNames} list.
     */
    public static Optional<List<String>> extractRequiredNodes(Affinity affinity) {
        if (affinity == null
                || affinity.getNodeAffinity() == null
                || affinity.getNodeAffinity().getRequiredDuringSchedulingIgnoredDuringExecution() == null) {
            return Optional.of(List.of());
        }
        List<NodeSelectorTerm> terms = affinity.getNodeAffinity()
                .getRequiredDuringSchedulingIgnoredDuringExecution()
                .getNodeSelectorTerms();
        if (terms == null || terms.isEmpty()) {
            return Optional.of(List.of());
        }
        if (terms.size() != 1) {
            return Optional.empty();
        }
        NodeSelectorTerm term = terms.getFirst();
        if (term == null) {
            return Optional.of(List.of());
        }
        if (term.getMatchFields() != null && !term.getMatchFields().isEmpty()) {
            return Optional.empty();
        }
        List<NodeSelectorRequirement> expressions = term.getMatchExpressions();
        if (expressions == null || expressions.isEmpty()) {
            return Optional.of(List.of());
        }
        if (expressions.size() != 1) {
            return Optional.empty();
        }
        NodeSelectorRequirement expr = expressions.getFirst();
        if (expr == null
                || !HOSTNAME_LABEL.equals(expr.getKey())
                || !IN_OPERATOR.equals(expr.getOperator())) {
            return Optional.empty();
        }
        return Optional.of(ApplicationExpertConfig.normalizeNodeNames(expr.getValues()));
    }

    /**
     * Keeps only {@code nodeAffinity.requiredDuringSchedulingIgnoredDuringExecution} for informer cache storage,
     * dropping heavier affinity sections ({@code podAffinity}, {@code podAntiAffinity}, preferred weights).
     */
    public static Affinity trimForCache(Affinity affinity) {
        if (affinity == null
                || affinity.getNodeAffinity() == null
                || affinity.getNodeAffinity().getRequiredDuringSchedulingIgnoredDuringExecution() == null) {
            return null;
        }
        NodeSelector required = affinity.getNodeAffinity().getRequiredDuringSchedulingIgnoredDuringExecution();
        NodeAffinity trimmedNodeAffinity = new NodeAffinity();
        trimmedNodeAffinity.setRequiredDuringSchedulingIgnoredDuringExecution(required);
        Affinity trimmed = new Affinity();
        trimmed.setNodeAffinity(trimmedNodeAffinity);
        return trimmed;
    }
}
