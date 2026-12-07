package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

/**
 * Distinguishes a live informer cache hit, a live cache miss (resource absent in a synced/watching store),
 * and an unavailable cache (informer not started, still syncing, disconnected, or stopped).
 */
public sealed interface CacheLookup<T> {

    record Hit<T>(T value) implements CacheLookup<T> {
    }

    record Absent<T>() implements CacheLookup<T> {
    }

    record Unavailable<T>() implements CacheLookup<T> {
    }

    static <T> CacheLookup<T> hit(T value) {
        return new Hit<>(value);
    }

    static <T> CacheLookup<T> absent() {
        return new Absent<>();
    }

    static <T> CacheLookup<T> unavailable() {
        return new Unavailable<>();
    }
}
