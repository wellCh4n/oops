package com.github.wellch4n.oops.application.service;

import com.github.wellch4n.oops.application.dto.ApplicationResourceUsage;
import com.github.wellch4n.oops.application.dto.EnvironmentResourceUsageReport;
import com.github.wellch4n.oops.application.dto.NodeStatusView;
import com.github.wellch4n.oops.application.port.ClusterNodeGateway;
import com.github.wellch4n.oops.application.port.EnvironmentResourceUsageProvider;
import com.github.wellch4n.oops.application.port.EnvironmentResourceUsageProvider.ApplicationKey;
import com.github.wellch4n.oops.application.port.EnvironmentResourceUsageProvider.ReplicaUsageStats;
import com.github.wellch4n.oops.application.port.repository.ApplicationRepository;
import com.github.wellch4n.oops.application.port.repository.EnvironmentRepository;
import com.github.wellch4n.oops.application.port.repository.UserRepository;
import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationResourceAllocation;
import com.github.wellch4n.oops.domain.application.ClusterResourceCapacity;
import com.github.wellch4n.oops.domain.application.ResourceUsageAssessment;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.identity.User;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.time.Duration;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Collectors;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;

/**
 * Orchestrates environment-wide resource usage reporting: loads applications bound to the environment, queries
 * monitoring aggregates and cluster node capacity, and delegates allocation/efficiency evaluation to the
 * {@code domain.application} model.
 */
@Slf4j
@Service
public class ResourceUsageService {

    private static final String DEFAULT_RANGE = "24h";
    private static final Duration MAX_RANGE = Duration.ofDays(30);
    private static final Pattern RANGE_PATTERN = Pattern.compile("^(\\d+)([mhd])$");

    private record AssessedApplication(Application application,
                                       String ownerName,
                                       ResourceUsageAssessment assessment) {
    }

    private final EnvironmentRepository environmentRepository;
    private final ApplicationRepository applicationRepository;
    private final UserRepository userRepository;
    private final EnvironmentResourceUsageProvider usageProvider;
    private final ClusterNodeGateway clusterNodeGateway;

    public ResourceUsageService(EnvironmentRepository environmentRepository,
                                ApplicationRepository applicationRepository,
                                UserRepository userRepository,
                                EnvironmentResourceUsageProvider usageProvider,
                                ClusterNodeGateway clusterNodeGateway) {
        this.environmentRepository = environmentRepository;
        this.applicationRepository = applicationRepository;
        this.userRepository = userRepository;
        this.usageProvider = usageProvider;
        this.clusterNodeGateway = clusterNodeGateway;
    }

    public EnvironmentResourceUsageReport getEnvironmentUsage(String environmentName, String range) {
        Environment environment = environmentRepository.findFirstByName(environmentName);
        if (environment == null) {
            throw new BizException("Environment not found: " + environmentName);
        }
        String normalizedRange = normalizeRange(range);
        Duration window = parseRange(normalizedRange);

        Map<ApplicationKey, List<ReplicaUsageStats>> replicaMetrics = usageProvider.query(environment, window);
        ClusterResourceCapacity clusterCapacity = resolveClusterCapacity(environment);
        List<Application> applications = applicationRepository.findByEnvironmentWithRuntimeSpec(environmentName);
        Map<String, String> ownerNames = resolveOwnerNames(applications);

        List<ApplicationResourceUsage> items = applications.stream()
                .map(app -> assess(
                        app,
                        environmentName,
                        ownerNames.get(app.getOwner()),
                        replicaMetrics.getOrDefault(new ApplicationKey(app.getNamespace(), app.getName()), List.of())))
                .sorted(defaultComparator(clusterCapacity))
                .map(ResourceUsageService::toDto)
                .toList();

        return new EnvironmentResourceUsageReport(
                environmentName,
                normalizedRange,
                clusterCapacity.cpuAllocatableMillis(),
                clusterCapacity.memoryAllocatableBytes(),
                items);
    }

    private ClusterResourceCapacity resolveClusterCapacity(Environment environment) {
        try {
            List<NodeStatusView> nodes = clusterNodeGateway.getNodes(environment);
            if (nodes == null || nodes.isEmpty()) {
                return ClusterResourceCapacity.UNAVAILABLE;
            }
            long cpuTotal = 0L;
            long memoryTotal = 0L;
            for (NodeStatusView node : nodes) {
                if (node == null) {
                    continue;
                }
                if (node.getCpuAllocatableMillis() != null && node.getCpuAllocatableMillis() > 0L) {
                    cpuTotal += node.getCpuAllocatableMillis();
                }
                if (node.getMemoryAllocatableBytes() != null && node.getMemoryAllocatableBytes() > 0L) {
                    memoryTotal += node.getMemoryAllocatableBytes();
                }
            }
            return new ClusterResourceCapacity(
                    cpuTotal > 0L ? cpuTotal : null,
                    memoryTotal > 0L ? memoryTotal : null);
        } catch (Exception exception) {
            log.warn("Failed to read cluster node capacity for environment {}, falling back to default weight: {}",
                    environment.getName(), exception.getMessage());
            return ClusterResourceCapacity.UNAVAILABLE;
        }
    }

    private Map<String, String> resolveOwnerNames(List<Application> applications) {
        Set<String> ownerIds = applications.stream()
                .map(Application::getOwner)
                .filter(owner -> owner != null && !owner.isBlank())
                .collect(Collectors.toSet());
        if (ownerIds.isEmpty()) {
            return Map.of();
        }
        return userRepository.findAllById(ownerIds).stream()
                .collect(Collectors.toMap(User::getId, User::getUsername, (left, right) -> left));
    }

    private AssessedApplication assess(Application app,
                                       String environmentName,
                                       String ownerName,
                                       List<ReplicaUsageStats> replicas) {
        ApplicationResourceAllocation allocation = app.resourceAllocationFor(environmentName);

        int reportedPods = 0;
        long cpuAvgSum = 0L;
        boolean hasCpuAvg = false;
        long cpuPeakSum = 0L;
        boolean hasCpuPeak = false;
        long memAvgSum = 0L;
        boolean hasMemAvg = false;
        long memPeakSum = 0L;
        boolean hasMemPeak = false;

        for (ReplicaUsageStats replica : replicas) {
            if (!allocation.includesReplicaOrdinal(replica.ordinal())) {
                continue;
            }
            if (replica.cpuAvgMillis() != null) {
                cpuAvgSum += replica.cpuAvgMillis();
                hasCpuAvg = true;
            }
            if (replica.cpuPeakMillis() != null) {
                cpuPeakSum += replica.cpuPeakMillis();
                hasCpuPeak = true;
            }
            if (replica.memoryAvgBytes() != null) {
                memAvgSum += replica.memoryAvgBytes();
                hasMemAvg = true;
            }
            if (replica.memoryPeakBytes() != null) {
                memPeakSum += replica.memoryPeakBytes();
                hasMemPeak = true;
            }
            if (replica.hasAnyMetric()) {
                reportedPods++;
            }
        }

        ResourceUsageAssessment assessment = ResourceUsageAssessment.assess(
                allocation,
                reportedPods,
                hasCpuAvg ? cpuAvgSum : null,
                hasCpuPeak ? cpuPeakSum : null,
                hasMemAvg ? memAvgSum : null,
                hasMemPeak ? memPeakSum : null);

        return new AssessedApplication(app, ownerName, assessment);
    }

    private static Comparator<AssessedApplication> defaultComparator(ClusterResourceCapacity capacity) {
        return Comparator
                .comparingInt((AssessedApplication item) -> item.assessment().rankingTier())
                .thenComparing(Comparator.comparingDouble(
                        (AssessedApplication item) -> item.assessment().peakWasteScore(capacity)).reversed())
                .thenComparing(Comparator.comparingDouble(
                        (AssessedApplication item) -> item.assessment().allocatedScore(capacity)).reversed())
                .thenComparing(item -> item.application().getNamespace(), Comparator.nullsLast(Comparator.naturalOrder()))
                .thenComparing(item -> item.application().getName(), Comparator.nullsLast(Comparator.naturalOrder()));
    }

    private static ApplicationResourceUsage toDto(AssessedApplication item) {
        Application app = item.application();
        ResourceUsageAssessment assessment = item.assessment();
        ApplicationResourceAllocation allocation = assessment.allocation();
        return new ApplicationResourceUsage(
                app.getNamespace(),
                app.getName(),
                app.getDescription(),
                app.getIcon(),
                app.getOwner(),
                item.ownerName(),
                allocation.replicas(),
                assessment.reportedPods(),
                allocation.cpuAllocatedMillis(),
                allocation.cpuRequestMillis(),
                allocation.cpuLimitMillis(),
                allocation.cpuAllocatedFromLimit(),
                assessment.cpuAvgMillis(),
                assessment.cpuPeakMillis(),
                assessment.cpuAvgUtilizationPercent(),
                assessment.cpuPeakUtilizationPercent(),
                assessment.cpuAvgIdleMillis(),
                assessment.cpuPeakIdleMillis(),
                allocation.memoryAllocatedBytes(),
                allocation.memoryRequestBytes(),
                allocation.memoryLimitBytes(),
                allocation.memoryAllocatedFromLimit(),
                assessment.memoryAvgBytes(),
                assessment.memoryPeakBytes(),
                assessment.memoryAvgUtilizationPercent(),
                assessment.memoryPeakUtilizationPercent(),
                assessment.memoryAvgIdleBytes(),
                assessment.memoryPeakIdleBytes()
        );
    }

    private static String normalizeRange(String range) {
        if (range == null || range.isBlank()) {
            return DEFAULT_RANGE;
        }
        return range.trim().toLowerCase();
    }

    static Duration parseRange(String range) {
        Matcher matcher = RANGE_PATTERN.matcher(range);
        if (!matcher.matches()) {
            throw new BizException("Unsupported range: " + range);
        }
        long amount = Long.parseLong(matcher.group(1));
        Duration window = switch (matcher.group(2)) {
            case "m" -> Duration.ofMinutes(amount);
            case "h" -> Duration.ofHours(amount);
            case "d" -> Duration.ofDays(amount);
            default -> throw new BizException("Unsupported range: " + range);
        };
        if (window.isZero() || window.isNegative()) {
            throw new BizException("Unsupported range: " + range);
        }
        return window.compareTo(MAX_RANGE) > 0 ? MAX_RANGE : window;
    }
}
