package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.application.port.PipelineJobGateway;
import com.github.wellch4n.oops.application.port.PipelineJobStatus;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.CacheLookup;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.KubernetesInformerManager;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PipelineBuildPod;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.api.model.batch.v1.JobBuilder;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Component;

@Component
public class KubernetesPipelineJobGateway implements PipelineJobGateway {

    private final KubernetesClientPool clientPool;
    private final KubernetesInformerManager informerManager;

    @Autowired
    public KubernetesPipelineJobGateway(KubernetesClientPool clientPool,
                                        KubernetesInformerManager informerManager) {
        this.clientPool = clientPool;
        this.informerManager = informerManager;
    }

    KubernetesPipelineJobGateway(KubernetesClientPool clientPool) {
        this(clientPool, null);
    }

    @Override
    public PipelineJobStatus getStatus(Environment environment, String jobName) {
        if (informerManager != null) {
            CacheLookup<Job> lookup = informerManager.findPipelineJobByName(environment, jobName);
            if (lookup instanceof CacheLookup.Hit<Job> hit) {
                return toStatus(hit.value());
            }
        }
        var client = clientPool.get(environment.getKubernetesApiServer());
        Job job = client.batch().v1().jobs()
                .inNamespace(environment.getWorkNamespace())
                .withName(jobName)
                .get();
        if (job == null) {
            return PipelineJobStatus.UNKNOWN;
        }
        return toStatus(job);
    }

    @Override
    public Map<String, PipelineJobStatus> getStatuses(Environment environment, Collection<String> pipelineIds) {
        if (pipelineIds.isEmpty()) {
            return Map.of();
        }
        Map<String, PipelineJobStatus> statuses = new HashMap<>();
        List<String> uncachedPipelineIds = new ArrayList<>();
        if (informerManager != null) {
            for (String pipelineId : pipelineIds) {
                CacheLookup<Job> lookup = informerManager.findPipelineJobByPipelineId(environment, pipelineId);
                if (lookup instanceof CacheLookup.Hit<Job> hit) {
                    statuses.put(pipelineId, toStatus(hit.value()));
                } else {
                    // Always double-check cache misses against the API server: on a multi-server deployment
                    // another node may have just created the Job milliseconds ago, and a missing entry here
                    // would otherwise cause PipelineInstanceScanJob to mark the pipeline as failed.
                    uncachedPipelineIds.add(pipelineId);
                }
            }
        } else {
            uncachedPipelineIds.addAll(pipelineIds);
        }

        if (uncachedPipelineIds.isEmpty()) {
            return statuses;
        }

        var client = clientPool.get(environment.getKubernetesApiServer());
        // One list request per environment, filtered server-side: the work namespace also holds every finished
        // build Job until its TTL expires, so an unfiltered list would drag days of Job specs across each scan.
        var jobs = client.batch().v1().jobs()
                .inNamespace(environment.getWorkNamespace())
                .withLabelIn(PipelineBuildPod.PIPELINE_ID_LABEL, uncachedPipelineIds.toArray(String[]::new))
                .list()
                .getItems();

        for (Job job : jobs) {
            String pipelineId = job.getMetadata().getLabels().get(PipelineBuildPod.PIPELINE_ID_LABEL);
            if (pipelineId != null) {
                statuses.put(pipelineId, toStatus(job));
            }
        }
        return statuses;
    }

    private PipelineJobStatus toStatus(Job job) {
        return toJobStatus(job);
    }

    /**
     * Maps a Kubernetes {@link Job} to {@link PipelineJobStatus}, checking both pod counters and controller
     * conditions (e.g. {@code Failed=True} with {@code DeadlineExceeded} when a build pod stays Pending past
     * {@code activeDeadlineSeconds} without incrementing {@code status.failed}).
     */
    public static PipelineJobStatus toJobStatus(Job job) {
        if (job == null || job.getStatus() == null) {
            return PipelineJobStatus.UNKNOWN;
        }
        var status = job.getStatus();
        if (status.getSucceeded() != null && status.getSucceeded() >= 1) {
            return PipelineJobStatus.SUCCEEDED;
        }
        if (status.getFailed() != null && status.getFailed() > 0) {
            return PipelineJobStatus.FAILED;
        }
        if (status.getConditions() != null) {
            for (var condition : status.getConditions()) {
                if (condition != null && "True".equalsIgnoreCase(condition.getStatus())) {
                    if ("Complete".equals(condition.getType())) {
                        return PipelineJobStatus.SUCCEEDED;
                    }
                    if ("Failed".equals(condition.getType())) {
                        return PipelineJobStatus.FAILED;
                    }
                }
            }
        }
        return PipelineJobStatus.RUNNING;
    }

    @Override
    public void stop(Environment environment, String jobName) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        var jobResource = client.batch().v1().jobs()
                .inNamespace(environment.getWorkNamespace())
                .withName(jobName);
        if (jobResource.get() == null) {
            // Already gone — reaped by its TTL or deleted by hand — so there is nothing left to stop.
            return;
        }
        jobResource.edit(job -> new JobBuilder(job)
                        .editSpec()
                        .withSuspend(true)
                        .endSpec()
                        .build());
    }
}
