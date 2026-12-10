package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.dto.NodeMetricSnapshot;
import com.github.wellch4n.oops.application.dto.NodeStatusView;
import com.github.wellch4n.oops.domain.environment.Environment;
import io.fabric8.kubernetes.api.model.Node;
import io.fabric8.kubernetes.api.model.NodeBuilder;
import io.fabric8.kubernetes.api.model.NodeList;
import io.fabric8.kubernetes.api.model.NodeListBuilder;
import io.fabric8.kubernetes.api.model.Quantity;
import io.fabric8.kubernetes.api.model.metrics.v1beta1.NodeMetricsBuilder;
import io.fabric8.kubernetes.api.model.metrics.v1beta1.NodeMetricsListBuilder;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.dsl.MetricAPIGroupDSL;
import io.fabric8.kubernetes.client.dsl.NodeMetricOperation;
import io.fabric8.kubernetes.client.dsl.NonNamespaceOperation;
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
    void getNodeMetricsConvertsUsageQuantitiesAndSortsByNodeName() {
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

        List<NodeMetricSnapshot> metrics = gateway.getNodeMetrics(env);

        assertThat(metrics).containsExactly(
                new NodeMetricSnapshot("node-a", 350L, 512L * 1024L),
                new NodeMetricSnapshot("node-b", 1250L, 2048L * 1024L * 1024L));
    }

    @Test
    void getNodeMetricsDegradesToEmptyListWhenMetricsServerUnavailable() {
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

        assertThat(gateway.getNodeMetrics(env)).isEmpty();
    }

    private Environment environment() {
        Environment env = new Environment();
        env.setName("prod");
        env.setKubernetesApiServer(Environment.KubernetesApiServer.of("https://k8s.example.com", "token"));
        return env;
    }
}
