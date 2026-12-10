package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.domain.environment.Environment;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodBuilder;
import io.fabric8.kubernetes.api.model.PodList;
import io.fabric8.kubernetes.api.model.PodListBuilder;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.api.model.batch.v1.JobBuilder;
import io.fabric8.kubernetes.api.model.batch.v1.JobList;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.KubernetesClientException;
import io.fabric8.kubernetes.client.dsl.BatchAPIGroupDSL;
import io.fabric8.kubernetes.client.dsl.FilterWatchListDeletable;
import io.fabric8.kubernetes.client.dsl.MixedOperation;
import io.fabric8.kubernetes.client.dsl.NonNamespaceOperation;
import io.fabric8.kubernetes.client.dsl.PodResource;
import io.fabric8.kubernetes.client.dsl.ScalableResource;
import io.fabric8.kubernetes.client.dsl.V1BatchAPIGroupDSL;
import io.fabric8.kubernetes.client.dsl.base.PatchContext;
import java.util.List;
import java.util.function.UnaryOperator;
import org.junit.jupiter.api.Test;

class KubernetesPipelineJobGatewayTests {

    private static final String WORK_NAMESPACE = "oops-work";
    private static final String JOB_NAME = "demo-pipeline-p1";

    @Test
    void stopPatchesPodActiveDeadlineInsteadOfSuspendingJobToPreserveLogs() {
        Job runningJob = new JobBuilder()
                .withNewMetadata().withNamespace(WORK_NAMESPACE).withName(JOB_NAME).endMetadata()
                .withNewSpec().withBackoffLimit(0).endSpec()
                .withNewStatus().withActive(1).endStatus()
                .build();
        Pod scheduledPod = new PodBuilder()
                .withNewMetadata().withName(JOB_NAME + "-abc").endMetadata()
                .withNewSpec().withNodeName("node-1").endSpec()
                .withNewStatus().withPhase("Pending").withStartTime("2026-12-10T08:00:00Z").endStatus()
                .build();

        Fixtures fixtures = mockCluster(runningJob, List.of(scheduledPod));

        fixtures.gateway().stop(fixtures.environment(), JOB_NAME);

        verify(fixtures.podResource()).patch(any(PatchContext.class), eq("{\"spec\":{\"activeDeadlineSeconds\":1}}"));
        verify(fixtures.jobResource(), never()).edit(any(UnaryOperator.class));
    }

    @Test
    void stopSuspendsJobWhenPodIsUnscheduled() {
        Job runningJob = new JobBuilder()
                .withNewMetadata().withNamespace(WORK_NAMESPACE).withName(JOB_NAME).endMetadata()
                .withNewSpec().withBackoffLimit(0).endSpec()
                .withNewStatus().withActive(1).endStatus()
                .build();
        Pod unscheduledPod = new PodBuilder()
                .withNewMetadata().withName(JOB_NAME + "-abc").endMetadata()
                .withNewStatus().withPhase("Pending").endStatus()
                .build();

        Fixtures fixtures = mockCluster(runningJob, List.of(unscheduledPod));

        fixtures.gateway().stop(fixtures.environment(), JOB_NAME);

        verify(fixtures.podResource(), never()).patch(any(PatchContext.class), anyString());
        verify(fixtures.jobResource()).edit(any(UnaryOperator.class));
    }

    @Test
    void stopSuspendsJobWhenNoPodExistsYet() {
        Job runningJob = new JobBuilder()
                .withNewMetadata().withNamespace(WORK_NAMESPACE).withName(JOB_NAME).endMetadata()
                .withNewSpec().withBackoffLimit(0).endSpec()
                .withNewStatus().withActive(0).endStatus()
                .build();

        Fixtures fixtures = mockCluster(runningJob, List.of());

        fixtures.gateway().stop(fixtures.environment(), JOB_NAME);

        verify(fixtures.jobResource()).edit(any(UnaryOperator.class));
    }

    @Test
    void stopLeavesFinishedJobUntouchedSoLogsRemainReadable() {
        Job succeededJob = new JobBuilder()
                .withNewMetadata().withNamespace(WORK_NAMESPACE).withName(JOB_NAME).endMetadata()
                .withNewSpec().withBackoffLimit(0).endSpec()
                .withNewStatus().withSucceeded(1).endStatus()
                .build();

        Fixtures fixtures = mockCluster(succeededJob, List.of());

        fixtures.gateway().stop(fixtures.environment(), JOB_NAME);

        verify(fixtures.jobResource(), never()).edit(any(UnaryOperator.class));
        verify(fixtures.podResource(), never()).patch(any(PatchContext.class), anyString());
    }

    @Test
    void stopFallsBackToJobSuspendWhenPodPatchIsRejected() {
        Job runningJob = new JobBuilder()
                .withNewMetadata().withNamespace(WORK_NAMESPACE).withName(JOB_NAME).endMetadata()
                .withNewSpec().withBackoffLimit(0).endSpec()
                .withNewStatus().withActive(1).endStatus()
                .build();
        Pod scheduledPod = new PodBuilder()
                .withNewMetadata().withName(JOB_NAME + "-abc").endMetadata()
                .withNewSpec().withNodeName("node-1").endSpec()
                .withNewStatus().withPhase("Pending").withStartTime("2026-12-10T08:00:00Z").endStatus()
                .build();

        Fixtures fixtures = mockCluster(runningJob, List.of(scheduledPod));
        when(fixtures.podResource().patch(any(PatchContext.class), anyString()))
                .thenThrow(new KubernetesClientException("forbidden", 403, null));

        fixtures.gateway().stop(fixtures.environment(), JOB_NAME);

        verify(fixtures.jobResource()).edit(any(UnaryOperator.class));
    }

    private record Fixtures(
            Environment environment,
            KubernetesPipelineJobGateway gateway,
            ScalableResource<Job> jobResource,
            PodResource podResource
    ) {
    }

    @SuppressWarnings("unchecked")
    private static Fixtures mockCluster(Job job, List<Pod> pods) {
        Environment environment = new Environment();
        environment.setName("prod");
        environment.setWorkNamespace(WORK_NAMESPACE);
        environment.setKubernetesApiServer(Environment.KubernetesApiServer.of("https://k8s-prod", "tok"));

        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesClient client = mock(KubernetesClient.class);
        when(clientPool.get(environment.getKubernetesApiServer())).thenReturn(client);

        BatchAPIGroupDSL batch = mock(BatchAPIGroupDSL.class);
        V1BatchAPIGroupDSL v1 = mock(V1BatchAPIGroupDSL.class);
        MixedOperation<Job, JobList, ScalableResource<Job>> jobsOp = mock(MixedOperation.class);
        NonNamespaceOperation<Job, JobList, ScalableResource<Job>> nsJobsOp = mock(NonNamespaceOperation.class);
        ScalableResource<Job> jobResource = mock(ScalableResource.class);

        when(client.batch()).thenReturn(batch);
        when(batch.v1()).thenReturn(v1);
        when(v1.jobs()).thenReturn(jobsOp);
        when(jobsOp.inNamespace(WORK_NAMESPACE)).thenReturn(nsJobsOp);
        when(nsJobsOp.withName(JOB_NAME)).thenReturn(jobResource);
        when(jobResource.get()).thenReturn(job);

        MixedOperation<Pod, PodList, PodResource> podsOp = mock(MixedOperation.class);
        NonNamespaceOperation<Pod, PodList, PodResource> nsPodsOp = mock(NonNamespaceOperation.class);
        FilterWatchListDeletable<Pod, PodList, PodResource> labeledPods = mock(FilterWatchListDeletable.class);
        PodResource podResource = mock(PodResource.class);

        when(client.pods()).thenReturn(podsOp);
        when(podsOp.inNamespace(WORK_NAMESPACE)).thenReturn(nsPodsOp);
        when(nsPodsOp.withLabel("job-name", JOB_NAME)).thenReturn(labeledPods);
        when(labeledPods.list()).thenReturn(new PodListBuilder().withItems(pods).build());
        when(nsPodsOp.withName(anyString())).thenReturn(podResource);

        return new Fixtures(environment, new KubernetesPipelineJobGateway(clientPool), jobResource, podResource);
    }
}
