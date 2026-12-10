package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.application.dto.NodeMetricSnapshot;
import com.github.wellch4n.oops.application.dto.NodeStatusView;
import com.github.wellch4n.oops.application.port.ClusterNodeGateway;
import com.github.wellch4n.oops.domain.environment.Environment;
import io.fabric8.kubernetes.api.model.Container;
import io.fabric8.kubernetes.api.model.ListOptionsBuilder;
import io.fabric8.kubernetes.api.model.Node;
import io.fabric8.kubernetes.api.model.NodeAddress;
import io.fabric8.kubernetes.api.model.NodeBuilder;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodSpec;
import io.fabric8.kubernetes.api.model.Quantity;
import io.fabric8.kubernetes.api.model.ResourceRequirements;
import io.fabric8.kubernetes.api.model.metrics.v1beta1.NodeMetrics;
import io.fabric8.kubernetes.client.KubernetesClient;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.TreeSet;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;

@Slf4j
@Component
public class KubernetesClusterNodeGateway implements ClusterNodeGateway {

    private static final BigDecimal MILLIS_PER_CORE = BigDecimal.valueOf(1000);
    private static final String NON_TERMINAL_POD_FIELD_SELECTOR =
            "status.phase!=Succeeded,status.phase!=Failed";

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
        Map<String, UsageReading> usageByNode = readNodeUsage(client, environment.getName());
        Map<String, AllocationTotals> allocationByNode = readNodeAllocations(client, environment.getName());

        Set<String> nodeNames = new TreeSet<>(String::compareToIgnoreCase);
        nodeNames.addAll(usageByNode.keySet());
        if (allocationByNode != null) {
            nodeNames.addAll(allocationByNode.keySet());
        }

        return nodeNames.stream()
                .map(nodeName -> {
                    UsageReading usage = usageByNode.get(nodeName);
                    AllocationTotals alloc = allocationByNode != null
                            ? allocationByNode.getOrDefault(nodeName, AllocationTotals.ZERO)
                            : null;
                    return new NodeMetricSnapshot(
                            nodeName,
                            usage != null ? usage.cpuMillis() : null,
                            usage != null ? usage.memoryBytes() : null,
                            alloc != null ? alloc.cpuRequestMillis : null,
                            alloc != null ? alloc.cpuLimitMillis : null,
                            alloc != null ? alloc.memoryRequestBytes : null,
                            alloc != null ? alloc.memoryLimitBytes : null
                    );
                })
                .toList();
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

    private Map<String, UsageReading> readNodeUsage(KubernetesClient client, String environmentName) {
        try {
            var metricsList = client.top().nodes().metrics();
            if (metricsList == null || metricsList.getItems() == null) {
                return Map.of();
            }
            Map<String, UsageReading> usageByNode = new HashMap<>();
            for (NodeMetrics item : metricsList.getItems()) {
                if (item == null || item.getMetadata() == null || item.getMetadata().getName() == null) {
                    continue;
                }
                Map<String, Quantity> usage = item.getUsage();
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
                usageByNode.put(item.getMetadata().getName(), new UsageReading(cpuMillis, memoryBytes));
            }
            return usageByNode;
        } catch (Exception exception) {
            // metrics-server may be absent on this cluster — degrade to empty live usage.
            log.warn("Failed to read node metrics for environment {}: {}", environmentName, exception.getMessage());
            return Map.of();
        }
    }

    private Map<String, AllocationTotals> readNodeAllocations(KubernetesClient client, String environmentName) {
        try {
            var podList = client.pods()
                    .inAnyNamespace()
                    .list(new ListOptionsBuilder()
                            .withFieldSelector(NON_TERMINAL_POD_FIELD_SELECTOR)
                            .build());
            Map<String, AllocationTotals> byNode = new HashMap<>();
            if (podList == null || podList.getItems() == null) {
                return byNode;
            }
            for (Pod pod : podList.getItems()) {
                if (pod == null || isTerminalPod(pod)) {
                    continue;
                }
                PodSpec spec = pod.getSpec();
                if (spec == null || spec.getNodeName() == null || spec.getNodeName().isBlank()) {
                    continue;
                }
                AllocationTotals podTotals = computePodAllocation(spec);
                byNode.computeIfAbsent(spec.getNodeName(), _ -> new AllocationTotals()).add(podTotals);
            }
            return byNode;
        } catch (Exception exception) {
            log.warn("Failed to read node pod allocations for environment {}: {}", environmentName, exception.getMessage());
            return null;
        }
    }

    private boolean isTerminalPod(Pod pod) {
        String phase = pod.getStatus() != null ? pod.getStatus().getPhase() : null;
        return "Succeeded".equals(phase) || "Failed".equals(phase);
    }

    /**
     * Matches Kubernetes scheduler / {@code kubectl describe node} effective Pod resource accounting:
     * app containers + native sidecar initContainers run concurrently, while regular initContainers run sequentially
     * alongside already-started sidecars; pod overhead is added when non-zero resources are declared.
     */
    private AllocationTotals computePodAllocation(PodSpec spec) {
        AllocationTotals appSum = new AllocationTotals();
        if (spec.getContainers() != null) {
            for (Container container : spec.getContainers()) {
                addContainerResources(appSum, container);
            }
        }

        AllocationTotals runningSidecars = new AllocationTotals();
        AllocationTotals maxInit = new AllocationTotals();
        if (spec.getInitContainers() != null) {
            for (Container init : spec.getInitContainers()) {
                if (init == null) {
                    continue;
                }
                if ("Always".equals(init.getRestartPolicy())) {
                    addContainerResources(runningSidecars, init);
                    addContainerResources(appSum, init);
                    maxInit.maxWith(runningSidecars);
                } else {
                    AllocationTotals peak = AllocationTotals.copyOf(runningSidecars);
                    addContainerResources(peak, init);
                    maxInit.maxWith(peak);
                }
            }
        }

        AllocationTotals effective = AllocationTotals.copyOf(appSum);
        effective.maxWith(maxInit);

        Map<String, Quantity> overhead = spec.getOverhead();
        if (overhead != null && !overhead.isEmpty()) {
            long overheadCpu = nonNull(quantityToMillis(overhead.get("cpu")));
            long overheadMem = nonNull(quantityToBytes(overhead.get("memory")));
            if (effective.cpuRequestMillis > 0) {
                effective.cpuRequestMillis += overheadCpu;
            }
            if (effective.cpuLimitMillis > 0) {
                effective.cpuLimitMillis += overheadCpu;
            }
            if (effective.memoryRequestBytes > 0) {
                effective.memoryRequestBytes += overheadMem;
            }
            if (effective.memoryLimitBytes > 0) {
                effective.memoryLimitBytes += overheadMem;
            }
        }
        return effective;
    }

    private void addContainerResources(AllocationTotals totals, Container container) {
        if (container == null || container.getResources() == null) {
            return;
        }
        ResourceRequirements resources = container.getResources();
        Map<String, Quantity> requests = resources.getRequests();
        if (requests != null) {
            totals.cpuRequestMillis += nonNull(quantityToMillis(requests.get("cpu")));
            totals.memoryRequestBytes += nonNull(quantityToBytes(requests.get("memory")));
        }
        Map<String, Quantity> limits = resources.getLimits();
        if (limits != null) {
            totals.cpuLimitMillis += nonNull(quantityToMillis(limits.get("cpu")));
            totals.memoryLimitBytes += nonNull(quantityToBytes(limits.get("memory")));
        }
    }

    private long nonNull(Long value) {
        return value != null ? value : 0L;
    }

    private record UsageReading(long cpuMillis, long memoryBytes) {
    }

    private static final class AllocationTotals {
        static final AllocationTotals ZERO = new AllocationTotals();

        long cpuRequestMillis;
        long cpuLimitMillis;
        long memoryRequestBytes;
        long memoryLimitBytes;

        static AllocationTotals copyOf(AllocationTotals other) {
            AllocationTotals copy = new AllocationTotals();
            copy.cpuRequestMillis = other.cpuRequestMillis;
            copy.cpuLimitMillis = other.cpuLimitMillis;
            copy.memoryRequestBytes = other.memoryRequestBytes;
            copy.memoryLimitBytes = other.memoryLimitBytes;
            return copy;
        }

        void add(AllocationTotals other) {
            this.cpuRequestMillis += other.cpuRequestMillis;
            this.cpuLimitMillis += other.cpuLimitMillis;
            this.memoryRequestBytes += other.memoryRequestBytes;
            this.memoryLimitBytes += other.memoryLimitBytes;
        }

        void maxWith(AllocationTotals other) {
            this.cpuRequestMillis = Math.max(this.cpuRequestMillis, other.cpuRequestMillis);
            this.cpuLimitMillis = Math.max(this.cpuLimitMillis, other.cpuLimitMillis);
            this.memoryRequestBytes = Math.max(this.memoryRequestBytes, other.memoryRequestBytes);
            this.memoryLimitBytes = Math.max(this.memoryLimitBytes, other.memoryLimitBytes);
        }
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
