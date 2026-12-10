package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.dto.NodeMetricSnapshot;
import com.github.wellch4n.oops.application.dto.NodeStatusView;
import com.github.wellch4n.oops.domain.environment.Environment;
import io.fabric8.kubernetes.api.model.ListOptions;
import io.fabric8.kubernetes.api.model.Node;
import io.fabric8.kubernetes.api.model.NodeBuilder;
import io.fabric8.kubernetes.api.model.NodeList;
import io.fabric8.kubernetes.api.model.NodeListBuilder;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodBuilder;
import io.fabric8.kubernetes.api.model.PodList;
import io.fabric8.kubernetes.api.model.PodListBuilder;
import io.fabric8.kubernetes.api.model.Quantity;
import io.fabric8.kubernetes.api.model.metrics.v1beta1.NodeMetricsBuilder;
import io.fabric8.kubernetes.api.model.metrics.v1beta1.NodeMetricsListBuilder;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.dsl.AnyNamespaceOperation;
import io.fabric8.kubernetes.client.dsl.MetricAPIGroupDSL;
import io.fabric8.kubernetes.client.dsl.MixedOperation;
import io.fabric8.kubernetes.client.dsl.NodeMetricOperation;
import io.fabric8.kubernetes.client.dsl.NonNamespaceOperation;
import io.fabric8.kubernetes.client.dsl.PodResource;
import io.fabric8.kubernetes.client.dsl.Resource;
import java.util.List;
import org.junit.jupiter.api.Test;

class KubernetesClusterNodeGatewayTests {

    @Test
    @SuppressWarnings("unchecked")
    void getNodesPopulatesAllocatableNumericValuesAlongsideDisplayStrings() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesClusterNodeGateway gateway = new KubernetesClusterNodeGateway(clientPool);

        Environment env = environment();
        KubernetesClient client = mock(KubernetesClient.class);
        NonNamespaceOperation<Node, NodeList, Resource<Node>> nodesOp = mock(NonNamespaceOperation.class);
        when(clientPool.get(env.getKubernetesApiServer())).thenReturn(client);
        when(client.nodes()).thenReturn(nodesOp);
        when(nodesOp.list()).thenReturn(new NodeListBuilder()
                .withItems(
                        new NodeBuilder()
                                .withNewMetadata().withName("node-a").endMetadata()
                                .withNewStatus()
                                .addToAllocatable("cpu", new Quantity("4"))
                                .addToAllocatable("memory", new Quantity("16384000Ki"))
                                .addToAllocatable("pods", new Quantity("110"))
                                .endStatus()
                                .build(),
                        new NodeBuilder()
                                .withNewMetadata().withName("node-b").endMetadata()
                                .withNewStatus()
                                .addToAllocatable("cpu", new Quantity("3900m"))
                                .addToAllocatable("memory", new Quantity("8Gi"))
                                .endStatus()
                                .build())
                .build());

        List<NodeStatusView> result = gateway.getNodes(env);

        assertThat(result).hasSize(2);
        assertThat(result.get(0).getName()).isEqualTo("node-a");
        assertThat(result.get(0).getCpu()).isEqualTo("4");
        assertThat(result.get(0).getCpuAllocatableMillis()).isEqualTo(4000L);
        assertThat(result.get(0).getMemoryAllocatableBytes()).isEqualTo(16_384_000L * 1024L);

        assertThat(result.get(1).getName()).isEqualTo("node-b");
        assertThat(result.get(1).getCpuAllocatableMillis()).isEqualTo(3900L);
        assertThat(result.get(1).getMemoryAllocatableBytes()).isEqualTo(8L * 1024L * 1024L * 1024L);
    }

    @Test
    @SuppressWarnings("unchecked")
    void getNodeMetricsCombinesLiveUsageAndPodRequestsLimits() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesClusterNodeGateway gateway = new KubernetesClusterNodeGateway(clientPool);

        Environment env = environment();
        KubernetesClient client = mock(KubernetesClient.class);
        MetricAPIGroupDSL top = mock(MetricAPIGroupDSL.class);
        NodeMetricOperation nodeMetricsOp = mock(NodeMetricOperation.class);
        when(clientPool.get(env.getKubernetesApiServer())).thenReturn(client);
        when(client.top()).thenReturn(top);
        when(top.nodes()).thenReturn(nodeMetricsOp);
        when(nodeMetricsOp.metrics()).thenReturn(new NodeMetricsListBuilder()
                .withItems(
                        new NodeMetricsBuilder()
                                .withNewMetadata().withName("node-b").endMetadata()
                                .addToUsage("cpu", new Quantity("1250000000n"))
                                .addToUsage("memory", new Quantity("2048Mi"))
                                .build(),
                        new NodeMetricsBuilder()
                                .withNewMetadata().withName("node-a").endMetadata()
                                .addToUsage("cpu", new Quantity("350m"))
                                .addToUsage("memory", new Quantity("512Ki"))
                                .build())
                .build());

        mockPodsList(client, List.of(
                // Running pod on node-a with an init container that requests more CPU than the app container.
                new PodBuilder()
                        .withNewMetadata().withName("app-1").endMetadata()
                        .withNewSpec()
                        .withNodeName("node-a")
                        .addNewInitContainer()
                            .withName("init")
                            .withNewResources()
                            .addToRequests("cpu", new Quantity("500m"))
                            .addToRequests("memory", new Quantity("128Mi"))
                            .addToLimits("cpu", new Quantity("1"))
                            .addToLimits("memory", new Quantity("256Mi"))
                            .endResources()
                        .endInitContainer()
                        .addNewContainer()
                            .withName("main")
                            .withNewResources()
                            .addToRequests("cpu", new Quantity("250m"))
                            .addToRequests("memory", new Quantity("512Mi"))
                            .addToLimits("cpu", new Quantity("1500m"))
                            .addToLimits("memory", new Quantity("1Gi"))
                            .endResources()
                        .endContainer()
                        .endSpec()
                        .withNewStatus().withPhase("Running").endStatus()
                        .build(),
                // Succeeded pod on node-a must be excluded even if returned.
                new PodBuilder()
                        .withNewMetadata().withName("done-job").endMetadata()
                        .withNewSpec()
                        .withNodeName("node-a")
                        .addNewContainer()
                            .withName("job")
                            .withNewResources()
                            .addToRequests("cpu", new Quantity("2"))
                            .addToLimits("cpu", new Quantity("2"))
                            .endResources()
                        .endContainer()
                        .endSpec()
                        .withNewStatus().withPhase("Succeeded").endStatus()
                        .build()
        ));

        List<NodeMetricSnapshot> metrics = gateway.getNodeMetrics(env);

        long mib = 1024L * 1024L;
        long gib = 1024L * mib;
        assertThat(metrics).containsExactly(
                new NodeMetricSnapshot("node-a", 350L, 512L * 1024L, 500L, 1500L, 512L * mib, gib),
                new NodeMetricSnapshot("node-b", 1250L, 2048L * mib, 0L, 0L, 0L, 0L));
    }

    @Test
    void getNodeMetricsStillReturnsPodRequestsAndLimitsWhenMetricsServerUnavailable() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesClusterNodeGateway gateway = new KubernetesClusterNodeGateway(clientPool);

        Environment env = environment();
        KubernetesClient client = mock(KubernetesClient.class);
        MetricAPIGroupDSL top = mock(MetricAPIGroupDSL.class);
        NodeMetricOperation nodeMetricsOp = mock(NodeMetricOperation.class);
        when(clientPool.get(env.getKubernetesApiServer())).thenReturn(client);
        when(client.top()).thenReturn(top);
        when(top.nodes()).thenReturn(nodeMetricsOp);
        when(nodeMetricsOp.metrics()).thenThrow(new RuntimeException("metrics API unavailable"));

        mockPodsList(client, List.of(
                new PodBuilder()
                        .withNewMetadata().withName("web-0").endMetadata()
                        .withNewSpec()
                        .withNodeName("node-a")
                        .addNewContainer()
                            .withName("web")
                            .withNewResources()
                            .addToRequests("cpu", new Quantity("1"))
                            .addToRequests("memory", new Quantity("1Gi"))
                            .addToLimits("cpu", new Quantity("2"))
                            .addToLimits("memory", new Quantity("2Gi"))
                            .endResources()
                        .endContainer()
                        .endSpec()
                        .withNewStatus().withPhase("Running").endStatus()
                        .build()));

        long gib = 1024L * 1024L * 1024L;
        assertThat(gateway.getNodeMetrics(env)).containsExactly(
                new NodeMetricSnapshot("node-a", null, null, 1000L, 2000L, gib, 2L * gib));
    }

    @Test
    void getNodeMetricsDegradesToEmptyListWhenBothSourcesFail() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesClusterNodeGateway gateway = new KubernetesClusterNodeGateway(clientPool);

        Environment env = environment();
        KubernetesClient client = mock(KubernetesClient.class);
        MetricAPIGroupDSL top = mock(MetricAPIGroupDSL.class);
        NodeMetricOperation nodeMetricsOp = mock(NodeMetricOperation.class);
        when(clientPool.get(env.getKubernetesApiServer())).thenReturn(client);
        when(client.top()).thenReturn(top);
        when(top.nodes()).thenReturn(nodeMetricsOp);
        when(nodeMetricsOp.metrics()).thenThrow(new RuntimeException("metrics API unavailable"));
        when(client.pods()).thenThrow(new RuntimeException("pods list forbidden"));

        assertThat(gateway.getNodeMetrics(env)).isEmpty();
    }

    @SuppressWarnings("unchecked")
    private void mockPodsList(KubernetesClient client, List<Pod> pods) {
        MixedOperation<Pod, PodList, PodResource> podsOp = mock(MixedOperation.class);
        AnyNamespaceOperation<Pod, PodList, PodResource> anyNs = mock(AnyNamespaceOperation.class);
        when(client.pods()).thenReturn(podsOp);
        when(podsOp.inAnyNamespace()).thenReturn(anyNs);
        when(anyNs.list(any(ListOptions.class))).thenReturn(new PodListBuilder().withItems(pods).build());
    }

    private Environment environment() {
        Environment env = new Environment();
        env.setName("prod");
        env.setKubernetesApiServer(Environment.KubernetesApiServer.of("https://k8s.example.com", "token"));
        return env;
    }
}
