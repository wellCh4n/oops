package com.github.wellch4n.oops.application.port;

import com.github.wellch4n.oops.domain.environment.Environment;
import java.time.Duration;
import java.util.List;
import java.util.Map;

/**
 * Queries an environment's monitoring backend for aggregated per-replica CPU and memory usage grouped by application
 * over a time window.
 */
public interface EnvironmentResourceUsageProvider {

    Map<ApplicationKey, List<ReplicaUsageStats>> query(Environment environment, Duration window);

    record ApplicationKey(String namespace, String applicationName) {
    }

    /**
     * Aggregated resource usage for one replica (identified by its zero-based ordinal) over the requested window.
     * Individual values are null when the backend returned no usable sample for that metric.
     */
    record ReplicaUsageStats(int ordinal,
                             Long cpuAvgMillis,
                             Long cpuPeakMillis,
                             Long memoryAvgBytes,
                             Long memoryPeakBytes) {

        public boolean hasAnyMetric() {
            return cpuAvgMillis != null
                    || cpuPeakMillis != null
                    || memoryAvgBytes != null
                    || memoryPeakBytes != null;
        }
    }
}
