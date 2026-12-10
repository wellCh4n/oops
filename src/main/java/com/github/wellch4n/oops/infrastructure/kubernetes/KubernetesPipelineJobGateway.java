package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.application.port.PipelineJobGateway;
import com.github.wellch4n.oops.application.port.PipelineJobStatus;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.CacheLookup;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.KubernetesInformerManager;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PipelineBuildPod;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodList;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.api.model.batch.v1.JobBuilder;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.KubernetesClientException;
import io.fabric8.kubernetes.client.dsl.ScalableResource;
import io.fabric8.kubernetes.client.dsl.base.PatchContext;
import io.fabric8.kubernetes.client.dsl.base.PatchType;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Component;

@Slf4j
@Component
public class KubernetesPipelineJobGateway implements PipelineJobGateway {

    private static final String JOB_NAME_LABEL = "job-name";
    private static final PatchContext POD_STOP_PATCH_CONTEXT = PatchContext.of(PatchType.JSON_MERGE);
    private static final String POD_STOP_PATCH_BODY = "{\"spec\":{\"activeDeadlineSeconds\":1}}";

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
        KubernetesClient client = clientPool.get(environment.getKubernetesApiServer());
        String workNamespace = environment.getWorkNamespace();
        ScalableResource<Job> jobResource = client.batch().v1().jobs()
                .inNamespace(workNamespace)
                .withName(jobName);
        Job job = jobResource.get();
        if (job == null) {
            // Already gone — reaped by its TTL or deleted by hand — so there is nothing left to stop.
            return;
        }
        PipelineJobStatus jobStatus = toJobStatus(job);
        if (jobStatus == PipelineJobStatus.SUCCEEDED || jobStatus == PipelineJobStatus.FAILED) {
            // Already finished — leave the Job and its Pod intact so build logs remain viewable.
            return;
        }
        if (job.getSpec() != null && Boolean.TRUE.equals(job.getSpec().getSuspend())) {
            return;
        }
        if (tryTerminateActivePodsKeepingLogs(client, workNamespace, jobName, job)) {
            return;
        }
        suspendJob(jobResource);
    }

    /**
     * Terminates active build pods by patching {@code spec.activeDeadlineSeconds=1} instead of suspending
     * the Job. Suspending a Job makes the Job controller delete its active Pods, which discards all build
     * logs and leaves the Job outside {@code ttlSecondsAfterFinished}; expiring the Pod's own deadline makes
     * the kubelet stop its containers and transition the Pod to {@code Failed} while preserving the Pod
     * object and its logs until the Job's TTL reaps both.
     *
     * <p>Only safe when {@code backoffLimit == 0} (so the Job controller will not create a replacement Pod)
     * and every active Pod is already scheduled on a node (an unscheduled Pod has no {@code startTime} for
     * the kubelet to enforce and has never produced logs anyway). Returns {@code false} when the caller
     * should fall back to suspending the Job.
     */
    private boolean tryTerminateActivePodsKeepingLogs(
            KubernetesClient client,
            String workNamespace,
            String jobName,
            Job job
    ) {
        PodList podList = client.pods()
                .inNamespace(workNamespace)
                .withLabel(JOB_NAME_LABEL, jobName)
                .list();
        List<Pod> pods = podList == null || podList.getItems() == null ? List.of() : podList.getItems();
        if (pods.isEmpty()) {
            // Job controller has not created a Pod yet: suspend so none will be created.
            return false;
        }
        List<Pod> activePods = pods.stream()
                .filter(pod -> !isPodTerminal(pod))
                .toList();
        if (activePods.isEmpty()) {
            // All pods already reached Succeeded/Failed before Job status caught up; keep their logs.
            return true;
        }
        if (!hasZeroBackoffLimit(job) || !activePods.stream().allMatch(KubernetesPipelineJobGateway::isPodScheduled)) {
            return false;
        }
        for (Pod pod : activePods) {
            String podName = pod.getMetadata() == null ? null : pod.getMetadata().getName();
            if (StringUtils.isBlank(podName)) {
                return false;
            }
            Long currentDeadline = pod.getSpec() == null ? null : pod.getSpec().getActiveDeadlineSeconds();
            if (currentDeadline != null && currentDeadline <= 1L) {
                continue;
            }
            try {
                client.pods()
                        .inNamespace(workNamespace)
                        .withName(podName)
                        .patch(POD_STOP_PATCH_CONTEXT, POD_STOP_PATCH_BODY);
            } catch (KubernetesClientException exception) {
                if (exception.getCode() == 404) {
                    continue;
                }
                log.warn("Failed to set activeDeadlineSeconds on build pod {}/{}; falling back to Job suspend: {}",
                        workNamespace, podName, exception.getMessage());
                return false;
            }
        }
        return true;
    }

    private void suspendJob(ScalableResource<Job> jobResource) {
        jobResource.edit(job -> new JobBuilder(job)
                .editSpec()
                .withSuspend(true)
                .endSpec()
                .build());
    }

    private static boolean hasZeroBackoffLimit(Job job) {
        return job != null
                && job.getSpec() != null
                && Integer.valueOf(0).equals(job.getSpec().getBackoffLimit());
    }

    private static boolean isPodTerminal(Pod pod) {
        if (pod == null || pod.getStatus() == null) {
            return false;
        }
        String phase = pod.getStatus().getPhase();
        return "Succeeded".equals(phase) || "Failed".equals(phase);
    }

    private static boolean isPodScheduled(Pod pod) {
        if (pod == null) {
            return false;
        }
        if (pod.getStatus() != null && StringUtils.isNotBlank(pod.getStatus().getStartTime())) {
            return true;
        }
        return pod.getSpec() != null && StringUtils.isNotBlank(pod.getSpec().getNodeName());
    }
}
