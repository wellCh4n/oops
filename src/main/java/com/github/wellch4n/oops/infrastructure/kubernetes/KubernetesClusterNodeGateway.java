package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.application.dto.NodeMetricSnapshot;
import com.github.wellch4n.oops.application.dto.NodeStatusView;
import com.github.wellch4n.oops.application.port.ClusterNodeGateway;
import com.github.wellch4n.oops.domain.environment.Environment;
import io.fabric8.kubernetes.api.model.Node;
import io.fabric8.kubernetes.api.model.NodeAddress;
import io.fabric8.kubernetes.api.model.NodeBuilder;
import io.fabric8.kubernetes.api.model.Quantity;
import io.fabric8.kubernetes.api.model.metrics.v1beta1.NodeMetrics;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;

@Slf4j
@Component
public class KubernetesClusterNodeGateway implements ClusterNodeGateway {

    private static final BigDecimal MILLIS_PER_CORE = BigDecimal.valueOf(1000);

    private final KubernetesClientPool clientPool;

    public KubernetesClusterNodeGateway(KubernetesClientPool clientPool) {
        this.clientPool = clientPool;
    }

    @Override
    public List<NodeStatusView> getNodes(Environment environment) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        var nodes = client.nodes().list().getItems();
        return nodes.stream()
                .filter(Objects::nonNull)
                .map(this::toResponse)
                .sorted(Comparator.comparing(NodeStatusView::getName, Comparator.nullsLast(String::compareToIgnoreCase)))
                .toList();
    }

    @Override
    public List<NodeMetricSnapshot> getNodeMetrics(Environment environment) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        try {
            var metricsList = client.top().nodes().metrics();
            if (metricsList == null || metricsList.getItems() == null) {
                return List.of();
            }
            return metricsList.getItems().stream()
                    .filter(Objects::nonNull)
                    .filter(item -> item.getMetadata() != null && item.getMetadata().getName() != null)
                    .map(this::toMetricSnapshot)
                    .sorted(Comparator.comparing(NodeMetricSnapshot::nodeName, String::compareToIgnoreCase))
                    .toList();
        } catch (Exception exception) {
            // metrics-server may be absent on this cluster — degrade to an empty reading.
            log.warn("Failed to read node metrics for environment {}: {}", environment.getName(), exception.getMessage());
            return List.of();
        }
    }

    @Override
    public void setSchedulable(Environment environment, String nodeName, boolean schedulable) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        client.nodes().withName(nodeName).edit(node ->
                new NodeBuilder(node)
                        .editOrNewSpec()
                        // Kubernetes treats a null/absent unschedulable flag as schedulable; only set true to cordon.
                        .withUnschedulable(schedulable ? null : Boolean.TRUE)
                        .endSpec()
                        .build());
    }

    private NodeStatusView toResponse(Node node) {
        NodeStatusView response = new NodeStatusView();
        response.setName(node.getMetadata() != null ? node.getMetadata().getName() : null);
        response.setHostname(extractHostname(node));
        response.setCreationTimestamp(node.getMetadata() != null ? node.getMetadata().getCreationTimestamp() : null);

        response.setReady(isNodeReady(node));
        response.setSchedulable(isSchedulable(node));
        response.setRoles(extractRoles(node));
        response.setInternalIP(extractInternalIP(node));
        if (node.getStatus() != null && node.getStatus().getNodeInfo() != null) {
            response.setKubeletVersion(node.getStatus().getNodeInfo().getKubeletVersion());
            response.setOsImage(node.getStatus().getNodeInfo().getOsImage());
            response.setContainerRuntimeVersion(node.getStatus().getNodeInfo().getContainerRuntimeVersion());
        }

        Map<String, Quantity> allocatable = node.getStatus() != null ? node.getStatus().getAllocatable() : null;
        Quantity cpuAllocatable = allocatable != null ? allocatable.get("cpu") : null;
        Quantity memoryAllocatable = allocatable != null ? allocatable.get("memory") : null;
        response.setCpu(quantityToString(cpuAllocatable));
        response.setCpuAllocatableMillis(quantityToMillis(cpuAllocatable));
        response.setMemory(formatMemory(memoryAllocatable));
        response.setMemoryAllocatableBytes(quantityToBytes(memoryAllocatable));
        response.setPods(quantityToString(allocatable != null ? allocatable.get("pods") : null));
        return response;
    }

    private NodeMetricSnapshot toMetricSnapshot(NodeMetrics nodeMetrics) {
        Map<String, Quantity> usage = nodeMetrics.getUsage();
        long cpuMillis = 0L;
        long memoryBytes = 0L;
        if (usage != null) {
            Long parsedCpu = quantityToMillis(usage.get("cpu"));
            if (parsedCpu != null) {
                cpuMillis = parsedCpu;
            }
            Long parsedMemory = quantityToBytes(usage.get("memory"));
            if (parsedMemory != null) {
                memoryBytes = parsedMemory;
            }
        }
        return new NodeMetricSnapshot(nodeMetrics.getMetadata().getName(), cpuMillis, memoryBytes);
    }

    private boolean isNodeReady(Node node) {
        if (node.getStatus() == null || node.getStatus().getConditions() == null) return false;
        return node.getStatus().getConditions().stream()
                .filter(Objects::nonNull)
                .anyMatch(condition -> "Ready".equals(condition.getType()) && "True".equals(condition.getStatus()));
    }

    private boolean isSchedulable(Node node) {
        Boolean unschedulable = node.getSpec() != null ? node.getSpec().getUnschedulable() : null;
        return unschedulable == null || !unschedulable;
    }

    private String extractRoles(Node node) {
        if (node.getMetadata() == null || node.getMetadata().getLabels() == null) return "-";
        var labels = node.getMetadata().getLabels();
        String prefix = "node-role.kubernetes.io/";
        var roles = labels.keySet().stream()
                .filter(label -> label != null && label.startsWith(prefix))
                .map(label -> {
                    String role = label.substring(prefix.length());
                    return role.isEmpty() ? "master" : role;
                })
                .distinct()
                .sorted()
                .toList();
        if (!roles.isEmpty()) {
            return String.join(", ", roles);
        }
        String legacy = labels.get("kubernetes.io/role");
        return legacy != null && !legacy.isEmpty() ? legacy : "-";
    }

    private String extractInternalIP(Node node) {
        if (node.getStatus() == null || node.getStatus().getAddresses() == null) return "-";
        List<NodeAddress> addresses = node.getStatus().getAddresses().stream().filter(Objects::nonNull).toList();
        var internal = addresses.stream().filter(address -> "InternalIP".equals(address.getType())).findFirst().orElse(null);
        if (internal != null && internal.getAddress() != null && !internal.getAddress().isEmpty()) {
            return internal.getAddress();
        }
        var first = addresses.stream().findFirst().orElse(null);
        return first != null && first.getAddress() != null && !first.getAddress().isEmpty() ? first.getAddress() : "-";
    }

    private String extractHostname(Node node) {
        if (node.getMetadata() != null && node.getMetadata().getLabels() != null) {
            String hostname = node.getMetadata().getLabels().get(KubernetesNodeAffinities.HOSTNAME_LABEL);
            if (hostname != null && !hostname.isEmpty()) {
                return hostname;
            }
        }
        // Fallback: kubelet virtually always sets kubernetes.io/hostname, but if it is somehow absent
        // use the node object name so node affinity still has a value to match on.
        return node.getMetadata() != null ? node.getMetadata().getName() : null;
    }

    private String quantityToString(Quantity quantity) {
        if (quantity == null) return "-";
        return quantity.toString();
    }

    private Long quantityToMillis(Quantity quantity) {
        if (quantity == null) return null;
        try {
            return Quantity.getAmountInBytes(quantity)
                    .multiply(MILLIS_PER_CORE)
                    .setScale(0, RoundingMode.HALF_UP)
                    .longValue();
        } catch (Exception _) {
            return null;
        }
    }

    private Long quantityToBytes(Quantity quantity) {
        if (quantity == null) return null;
        try {
            return Quantity.getAmountInBytes(quantity)
                    .setScale(0, RoundingMode.HALF_UP)
                    .longValue();
        } catch (Exception _) {
            return null;
        }
    }

    private String formatMemory(Quantity quantity) {
        if (quantity == null) return "-";
        String quantityString = quantity.toString();
        if (quantityString == null || quantityString.isEmpty()) return "-";
        if (quantityString.endsWith("Ki")) {
            try {
                BigDecimal ki = new BigDecimal(quantityString.substring(0, quantityString.length() - 2));
                BigDecimal mb = ki.divide(new BigDecimal("1024"), 1, RoundingMode.HALF_UP);
                if (mb.stripTrailingZeros().scale() <= 0) {
                    return mb.setScale(0, RoundingMode.HALF_UP) + " MB";
                }
                return mb + " MB";
            } catch (Exception _) {
                return quantityString;
            }
        }
        return quantityString;
    }
}
