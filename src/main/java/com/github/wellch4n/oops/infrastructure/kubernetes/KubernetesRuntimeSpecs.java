package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import io.fabric8.kubernetes.api.model.Container;
import io.fabric8.kubernetes.api.model.Quantity;
import io.fabric8.kubernetes.api.model.ResourceRequirements;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import org.apache.commons.lang3.StringUtils;

/**
 * Shared Fabric8 helper for building, merging, extracting, and normalizing the runtime-spec fields ({@code replicas}
 * and main-container CPU/memory requests/limits) on an application's Kubernetes {@link StatefulSet}. Peer of
 * {@link KubernetesNodeAffinities} and {@link KubernetesPriorityClasses} — shared by the deploy chain
 * ({@code StatefulSetProcessor}), the live hot-update path ({@link KubernetesApplicationRuntimeGateway}), and the
 * informer reverse-sync path.
 */
public final class KubernetesRuntimeSpecs {

    public static final String CPU_KEY = "cpu";
    public static final String MEMORY_KEY = "memory";

    private static final BigDecimal BYTES_PER_MIB = BigDecimal.valueOf(1024L * 1024L);

    public record Snapshot(
            Integer replicas,
            String cpuRequest,
            String cpuLimit,
            String memoryRequest,
            String memoryLimit
    ) {
    }

    private KubernetesRuntimeSpecs() {
    }

    public static Container findApplicationContainer(StatefulSet statefulSet, String applicationName) {
        if (statefulSet == null
                || statefulSet.getSpec() == null
                || statefulSet.getSpec().getTemplate() == null
                || statefulSet.getSpec().getTemplate().getSpec() == null) {
            return null;
        }
        List<Container> containers = statefulSet.getSpec().getTemplate().getSpec().getContainers();
        if (containers == null || containers.isEmpty()) {
            return null;
        }
        if (StringUtils.isNotBlank(applicationName)) {
            for (Container container : containers) {
                if (container != null && applicationName.equals(container.getName())) {
                    return container;
                }
            }
        }
        return containers.size() == 1 ? containers.getFirst() : null;
    }

    /**
     * Builds fresh CPU/memory {@link ResourceRequirements} from an OOPS environment config, or {@code null} when none
     * of the four fields are set.
     */
    public static ResourceRequirements buildResources(ApplicationRuntimeSpec.EnvironmentConfig runtimeSpec) {
        return mergeCpuAndMemory(null, runtimeSpec);
    }

    /**
     * Updates only {@code cpu} and {@code memory} entries on {@code existing} according to {@code runtimeSpec},
     * removing blank fields while preserving any non-CPU/memory entries (e.g. {@code ephemeral-storage}, GPUs) and
     * resource claims. Returns {@code null} when nothing remains.
     */
    public static ResourceRequirements mergeCpuAndMemory(
            ResourceRequirements existing,
            ApplicationRuntimeSpec.EnvironmentConfig runtimeSpec
    ) {
        Map<String, Quantity> requests = existing != null && existing.getRequests() != null
                ? new LinkedHashMap<>(existing.getRequests())
                : new LinkedHashMap<>();
        Map<String, Quantity> limits = existing != null && existing.getLimits() != null
                ? new LinkedHashMap<>(existing.getLimits())
                : new LinkedHashMap<>();

        if (runtimeSpec != null) {
            putOrRemoveQuantity(requests, CPU_KEY, runtimeSpec.getCpuRequest(), "");
            putOrRemoveQuantity(requests, MEMORY_KEY, runtimeSpec.getMemoryRequest(), "Mi");
            putOrRemoveQuantity(limits, CPU_KEY, runtimeSpec.getCpuLimit(), "");
            putOrRemoveQuantity(limits, MEMORY_KEY, runtimeSpec.getMemoryLimit(), "Mi");
        } else {
            requests.remove(CPU_KEY);
            requests.remove(MEMORY_KEY);
            limits.remove(CPU_KEY);
            limits.remove(MEMORY_KEY);
        }

        var claims = existing != null ? existing.getClaims() : null;
        boolean hasClaims = claims != null && !claims.isEmpty();
        if (requests.isEmpty() && limits.isEmpty() && !hasClaims) {
            return null;
        }
        ResourceRequirements merged = new ResourceRequirements();
        if (!requests.isEmpty()) {
            merged.setRequests(requests);
        }
        if (!limits.isEmpty()) {
            merged.setLimits(limits);
        }
        if (hasClaims) {
            merged.setClaims(claims);
        }
        return merged;
    }

    public static Snapshot extract(StatefulSet statefulSet) {
        if (statefulSet == null || statefulSet.getMetadata() == null || statefulSet.getSpec() == null) {
            return null;
        }
        String applicationName = statefulSet.getMetadata().getName();
        Container container = findApplicationContainer(statefulSet, applicationName);
        if (container == null) {
            return null;
        }
        ResourceRequirements resources = container.getResources();
        Map<String, Quantity> requests = resources != null ? resources.getRequests() : null;
        Map<String, Quantity> limits = resources != null ? resources.getLimits() : null;

        return new Snapshot(
                statefulSet.getSpec().getReplicas(),
                formatCpuCores(requests != null ? requests.get(CPU_KEY) : null),
                formatCpuCores(limits != null ? limits.get(CPU_KEY) : null),
                formatMemoryMi(requests != null ? requests.get(MEMORY_KEY) : null),
                formatMemoryMi(limits != null ? limits.get(MEMORY_KEY) : null)
        );
    }

    public static ResourceRequirements trimCpuAndMemory(ResourceRequirements resources) {
        if (resources == null) {
            return null;
        }
        Map<String, Quantity> requests = pickCpuAndMemory(resources.getRequests());
        Map<String, Quantity> limits = pickCpuAndMemory(resources.getLimits());
        if (requests == null && limits == null) {
            return null;
        }
        ResourceRequirements trimmed = new ResourceRequirements();
        trimmed.setRequests(requests);
        trimmed.setLimits(limits);
        return trimmed;
    }

    public static boolean sameCpuAndMemory(ResourceRequirements left, ResourceRequirements right) {
        Map<String, Quantity> leftReq = left != null ? left.getRequests() : null;
        Map<String, Quantity> rightReq = right != null ? right.getRequests() : null;
        Map<String, Quantity> leftLim = left != null ? left.getLimits() : null;
        Map<String, Quantity> rightLim = right != null ? right.getLimits() : null;

        return Objects.equals(
                formatCpuCores(leftReq != null ? leftReq.get(CPU_KEY) : null),
                formatCpuCores(rightReq != null ? rightReq.get(CPU_KEY) : null))
                && Objects.equals(
                formatCpuCores(leftLim != null ? leftLim.get(CPU_KEY) : null),
                formatCpuCores(rightLim != null ? rightLim.get(CPU_KEY) : null))
                && Objects.equals(
                formatMemoryMi(leftReq != null ? leftReq.get(MEMORY_KEY) : null),
                formatMemoryMi(rightReq != null ? rightReq.get(MEMORY_KEY) : null))
                && Objects.equals(
                formatMemoryMi(leftLim != null ? leftLim.get(MEMORY_KEY) : null),
                formatMemoryMi(rightLim != null ? rightLim.get(MEMORY_KEY) : null));
    }

    /**
     * Converts a Kubernetes CPU {@link Quantity} into OOPS's plain core string (e.g. {@code 500m -> "0.5"},
     * {@code 1000m -> "1"}, {@code 2 -> "2"}).
     */
    public static String formatCpuCores(Quantity quantity) {
        if (quantity == null || StringUtils.isBlank(quantity.getAmount())) {
            return null;
        }
        try {
            BigDecimal amount = quantity.getNumericalAmount();
            if (amount == null) {
                return null;
            }
            if (amount.compareTo(BigDecimal.ZERO) == 0) {
                return "0";
            }
            return amount.stripTrailingZeros().toPlainString();
        } catch (IllegalArgumentException exception) {
            return null;
        }
    }

    /**
     * Converts a Kubernetes memory {@link Quantity} into OOPS's MiB string without the {@code Mi} suffix
     * (e.g. {@code 512Mi -> "512"}, {@code 1Gi -> "1024"}, {@code 1.5Gi -> "1536"}).
     */
    public static String formatMemoryMi(Quantity quantity) {
        if (quantity == null || StringUtils.isBlank(quantity.getAmount())) {
            return null;
        }
        try {
            BigDecimal bytes = quantity.getNumericalAmount();
            if (bytes == null) {
                return null;
            }
            if (bytes.compareTo(BigDecimal.ZERO) <= 0) {
                return "0";
            }
            BigDecimal mib = bytes.divide(BYTES_PER_MIB, 0, RoundingMode.HALF_UP);
            if (mib.compareTo(BigDecimal.ZERO) == 0) {
                return "1";
            }
            return mib.toPlainString();
        } catch (IllegalArgumentException exception) {
            return null;
        }
    }

    private static void putOrRemoveQuantity(Map<String, Quantity> target, String key, String value, String suffix) {
        if (StringUtils.isNotBlank(value)) {
            target.put(key, new Quantity(value.trim() + suffix));
        } else {
            target.remove(key);
        }
    }

    private static Map<String, Quantity> pickCpuAndMemory(Map<String, Quantity> source) {
        if (source == null || source.isEmpty()) {
            return null;
        }
        Map<String, Quantity> filtered = new LinkedHashMap<>();
        Quantity cpu = source.get(CPU_KEY);
        if (cpu != null) {
            filtered.put(CPU_KEY, new Quantity(cpu.getAmount(), cpu.getFormat()));
        }
        Quantity memory = source.get(MEMORY_KEY);
        if (memory != null) {
            filtered.put(MEMORY_KEY, new Quantity(memory.getAmount(), memory.getFormat()));
        }
        return filtered.isEmpty() ? null : filtered;
    }
}
