package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.port.EventStreamSink;
import com.github.wellch4n.oops.domain.shared.OopsTypes;
import com.github.wellch4n.oops.infrastructure.kubernetes.stream.KubernetesStreamHandle;
import io.fabric8.kubernetes.api.model.ListMetaBuilder;
import io.fabric8.kubernetes.api.model.ListOptions;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodBuilder;
import io.fabric8.kubernetes.api.model.PodList;
import io.fabric8.kubernetes.api.model.PodListBuilder;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.Watch;
import io.fabric8.kubernetes.client.Watcher;
import io.fabric8.kubernetes.client.WatcherException;
import io.fabric8.kubernetes.client.dsl.FilterWatchListDeletable;
import io.fabric8.kubernetes.client.dsl.MixedOperation;
import io.fabric8.kubernetes.client.dsl.NonNamespaceOperation;
import io.fabric8.kubernetes.client.dsl.PodResource;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.atomic.AtomicBoolean;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

class KubernetesApplicationRuntimeGatewayWatchTests {

    private KubernetesApplicationRuntimeGateway gateway;
    private KubernetesClient client;
    private FilterWatchListDeletable<Pod, PodList, PodResource> labeledPods;
    private Watch watch;

    @BeforeEach
    @SuppressWarnings("unchecked")
    void setUp() {
        gateway = new KubernetesApplicationRuntimeGateway(mock(KubernetesClientPool.class));
        client = mock(KubernetesClient.class);
        MixedOperation<Pod, PodList, PodResource> podsOp = mock(MixedOperation.class);
        NonNamespaceOperation<Pod, PodList, PodResource> nsPodsOp = mock(NonNamespaceOperation.class);
        FilterWatchListDeletable<Pod, PodList, PodResource> typePodsOp = mock(FilterWatchListDeletable.class);
        labeledPods = mock(FilterWatchListDeletable.class);
        watch = mock(Watch.class);

        when(client.pods()).thenReturn(podsOp);
        when(podsOp.inNamespace("team")).thenReturn(nsPodsOp);
        when(nsPodsOp.withLabel("oops.type", OopsTypes.APPLICATION.name())).thenReturn(typePodsOp);
        when(typePodsOp.withLabel("oops.app.name", "shop")).thenReturn(labeledPods);
    }

    @Test
    @SuppressWarnings("unchecked")
    void watchStartsFromListResourceVersionStreamsSortedSnapshotsAndClosesBothWatchAndClient() {
        PodList initial = new PodListBuilder()
                .withMetadata(new ListMetaBuilder().withResourceVersion("42").build())
                .withItems(pod("shop-1", "Running"), pod("shop-0", "Pending"))
                .build();
        when(labeledPods.list()).thenReturn(initial);

        ArgumentCaptor<ListOptions> optionsCaptor = ArgumentCaptor.forClass(ListOptions.class);
        ArgumentCaptor<Watcher<Pod>> watcherCaptor = ArgumentCaptor.forClass(Watcher.class);
        when(labeledPods.watch(optionsCaptor.capture(), watcherCaptor.capture())).thenReturn(watch);

        RecordingSink sink = new RecordingSink();
        KubernetesStreamHandle handle = new KubernetesStreamHandle();

        gateway.watchPodStatuses(client, "team", "shop", sink, handle);

        assertThat(optionsCaptor.getValue().getResourceVersion()).isEqualTo("42");
        assertThat(sink.events).hasSize(1);
        assertThat(sink.events.get(0)).contains("\"name\":\"shop-0\"").contains("\"name\":\"shop-1\"");
        assertThat(sink.events.get(0).indexOf("shop-0")).isLessThan(sink.events.get(0).indexOf("shop-1"));

        Watcher<Pod> watcher = watcherCaptor.getValue();
        watcher.eventReceived(Watcher.Action.MODIFIED, pod("shop-0", "Running"));
        watcher.eventReceived(Watcher.Action.DELETED, pod("shop-1", "Running"));

        assertThat(sink.events).hasSize(3);
        assertThat(sink.events.get(2)).contains("\"name\":\"shop-0\"").doesNotContain("shop-1");

        handle.close();

        verify(watch).close();
        verify(client).close();
    }

    @Test
    @SuppressWarnings("unchecked")
    void watcherCloseClosesSinkAndReleasesClient() {
        PodList initial = new PodListBuilder()
                .withMetadata(new ListMetaBuilder().withResourceVersion("7").build())
                .build();
        when(labeledPods.list()).thenReturn(initial);

        ArgumentCaptor<Watcher<Pod>> watcherCaptor = ArgumentCaptor.forClass(Watcher.class);
        when(labeledPods.watch(any(ListOptions.class), watcherCaptor.capture())).thenReturn(watch);

        RecordingSink sink = new RecordingSink();
        KubernetesStreamHandle handle = new KubernetesStreamHandle();

        gateway.watchPodStatuses(client, "team", "shop", sink, handle);
        watcherCaptor.getValue().onClose(new WatcherException("expired"));

        assertThat(sink.closed.get()).isTrue();
        verify(watch).close();
        verify(client).close();
    }

    private static Pod pod(String name, String phase) {
        return new PodBuilder()
                .withNewMetadata().withName(name).withNamespace("team").endMetadata()
                .withNewStatus().withPhase(phase).endStatus()
                .build();
    }

    private static final class RecordingSink implements EventStreamSink {
        private final List<String> events = new ArrayList<>();
        private final AtomicBoolean closed = new AtomicBoolean(false);

        @Override
        public boolean isOpen() {
            return !closed.get();
        }

        @Override
        public void send(String event, String id, String data) {
            assertThat(event).isEqualTo("status");
            assertThat(id).isNull();
            events.add(data);
        }

        @Override
        public void close() {
            closed.set(true);
        }
    }
}
