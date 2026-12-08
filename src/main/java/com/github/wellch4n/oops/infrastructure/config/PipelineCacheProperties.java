package com.github.wellch4n.oops.infrastructure.config;

import lombok.Data;
import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.context.annotation.Configuration;

/**
 * Remote registry layer cache settings for Buildah pipeline builds ({@code buildah bud --layers
 * --cache-from/--cache-to}).
 *
 * <p>Off by default: pushing intermediate layers creates an extra repository in the environment's
 * configured image registry and requires retention/GC rules there to keep storage bounded.
 *
 * <p>All applications in an environment share a single cache repository (under that environment's
 * {@code imageRepository} URL) rather than creating one {@code {app}-cache} repo per app, so
 * registries with repository-count quotas (e.g. Alibaba Cloud ACR Personal Edition) consume only
 * one slot, retention rules only need to target one repository, and apps sharing base layers can
 * reuse them directly.
 */
@Data
@Configuration
@ConfigurationProperties(prefix = "oops.pipeline.cache")
public class PipelineCacheProperties {

    public static final String DEFAULT_REPOSITORY = "oops-build-cache";
    public static final String DEFAULT_TTL = "168h";

    /** Opt-in: disabled unless explicitly enabled in configuration. */
    private boolean enabled = false;

    /**
     * Repository name appended to the environment's image repository URL (without tag or digest).
     */
    private String repository = DEFAULT_REPOSITORY;

    /**
     * Optional Go duration passed to {@code buildah bud --cache-ttl} (e.g. {@code 168h} for 7 days).
     * Blank omits {@code --cache-ttl}.
     */
    private String ttl = DEFAULT_TTL;
}
