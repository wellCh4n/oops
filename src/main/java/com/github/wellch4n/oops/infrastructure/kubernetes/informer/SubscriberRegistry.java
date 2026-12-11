package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArraySet;
import java.util.concurrent.Executor;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.BooleanSupplier;
import java.util.function.Consumer;
import lombok.extern.slf4j.Slf4j;

/**
 * Manages keyed live-stream subscribers for an informer: registers with a post-add liveness double-check,
 * fans out updates asynchronously on the dispatch executor, cleans up empty key buckets on close, and broadcasts
 * unavailability once when the backing informer stops or shuts down.
 */
@Slf4j
final class SubscriberRegistry<S extends SubscriberRegistry.BaseSubscriber> {

    private final Executor dispatchExecutor;
    private final AtomicBoolean ownerClosed;
    private final ConcurrentHashMap<String, Set<S>> subscribersByKey = new ConcurrentHashMap<>();

    SubscriberRegistry(Executor dispatchExecutor, AtomicBoolean ownerClosed) {
        this.dispatchExecutor = dispatchExecutor;
        this.ownerClosed = ownerClosed;
    }

    boolean hasActiveSubscribers() {
        return !subscribersByKey.isEmpty();
    }

    Optional<AutoCloseable> register(
            String key,
            S subscriber,
            BooleanSupplier isLive,
            Consumer<S> initialDelivery
    ) {
        if (!isLive.getAsBoolean()) {
            return Optional.empty();
        }
        Set<S> subscribers = subscribersByKey.computeIfAbsent(key, _ -> new CopyOnWriteArraySet<>());
        subscribers.add(subscriber);

        if (ownerClosed.get() || !isLive.getAsBoolean()) {
            remove(key, subscriber);
            return Optional.empty();
        }

        initialDelivery.accept(subscriber);
        return Optional.of(() -> {
            subscriber.close();
            remove(key, subscriber);
        });
    }

    void dispatchToKey(String key, Consumer<S> delivery) {
        Set<S> subscribers = subscribersByKey.get(key);
        if (subscribers == null || subscribers.isEmpty()) {
            return;
        }
        InformerSupport.dispatch(dispatchExecutor, () -> {
            if (ownerClosed.get()) {
                return;
            }
            for (S subscriber : subscribers) {
                delivery.accept(subscriber);
            }
        });
    }

    void notifyAllUnavailable() {
        List<S> snapshot = subscribersByKey.values().stream()
                .flatMap(Set::stream)
                .toList();
        subscribersByKey.clear();
        if (snapshot.isEmpty()) {
            return;
        }
        InformerSupport.dispatch(dispatchExecutor, () -> snapshot.forEach(BaseSubscriber::unavailable));
    }

    private void remove(String key, S subscriber) {
        subscribersByKey.computeIfPresent(key, (_, set) -> {
            set.remove(subscriber);
            return set.isEmpty() ? null : set;
        });
    }

    abstract static class BaseSubscriber {
        private final String label;
        private final Runnable onUnavailable;
        private final AtomicBoolean closed = new AtomicBoolean(false);

        protected BaseSubscriber(String label, Runnable onUnavailable) {
            this.label = label;
            this.onUnavailable = onUnavailable;
        }

        protected synchronized void deliver(String action, Runnable callback) {
            if (closed.get()) {
                return;
            }
            try {
                callback.run();
            } catch (Exception exception) {
                log.debug("{} subscriber {} failed: {}", action, label, exception.getMessage());
            }
        }

        synchronized void unavailable() {
            if (closed.compareAndSet(false, true)) {
                try {
                    onUnavailable.run();
                } catch (Exception exception) {
                    log.debug("Subscriber {} unavailable callback failed: {}", label, exception.getMessage());
                }
            }
        }

        void close() {
            closed.set(true);
        }
    }
}
