package com.github.wellch4n.oops.infrastructure.config;

import jakarta.annotation.PostConstruct;
import java.time.Duration;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import lombok.Data;
import org.apache.commons.lang3.StringUtils;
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

    /**
     * OCI Distribution Specification repository name grammar: lowercase alphanumeric path segments
     * separated by {@code /}, with {@code .}, {@code _}, {@code __}, or {@code -+} as internal
     * separators.
     */
    private static final Pattern OCI_REPOSITORY_NAME = Pattern.compile(
            "[a-z0-9]+(?:(?:\\.|_|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:\\.|_|__|-+)[a-z0-9]+)*)*");

    /** Positive duration composed of integer terms with explicit Go or day units (e.g. {@code 7d}, {@code 168h}, {@code 1h30m}). */
    private static final Pattern DURATION_PATTERN = Pattern.compile("(?:\\d+(?:ns|us|µs|μs|ms|s|m|h|d))+");
    private static final Pattern DURATION_TOKEN = Pattern.compile("(\\d+)(ns|us|µs|μs|ms|s|m|h|d)");

    /** Go's {@code time.Duration} is a signed 64-bit nanosecond count. */
    private static final Duration MAX_GO_DURATION = Duration.ofNanos(Long.MAX_VALUE);

    /** Opt-in: disabled unless explicitly enabled in configuration. */
    private boolean enabled = false;

    /**
     * Repository name appended to the environment's image repository URL (without tag or digest).
     */
    private String repository = DEFAULT_REPOSITORY;

    /**
     * Optional cache TTL passed to {@code buildah bud --cache-ttl} (e.g. {@code 168h}, {@code 7d},
     * or {@code 1h30m}). Blank omits {@code --cache-ttl}.
     */
    private String ttl = DEFAULT_TTL;

    @PostConstruct
    public void validate() {
        if (!enabled) {
            return;
        }
        normalizeRepository(repository);
        formatTtl(parseTtl(ttl));
    }

    public Duration resolvedTtl() {
        return parseTtl(ttl);
    }

    /**
     * Normalizes and validates a configured cache repository path against the OCI Distribution
     * Specification repository name grammar. Blank or slash-only values fall back to
     * {@link #DEFAULT_REPOSITORY}.
     */
    public static String normalizeRepository(String configuredRepository) {
        String trimmed = StringUtils.trimToNull(configuredRepository);
        String cacheRepoName = trimmed == null ? null : StringUtils.strip(trimmed, "/");
        if (StringUtils.isBlank(cacheRepoName)) {
            return DEFAULT_REPOSITORY;
        }
        if (!OCI_REPOSITORY_NAME.matcher(cacheRepoName).matches()) {
            throw new IllegalArgumentException(
                    "Pipeline cache repository must be a valid lowercase OCI repository name without tag or digest: "
                            + cacheRepoName);
        }
        return cacheRepoName;
    }

    /**
     * Parses a configured cache TTL string into a positive {@link Duration}. Supports standard Go
     * duration units ({@code ns}, {@code us}/{@code µs}, {@code ms}, {@code s}, {@code m}, {@code h})
     * as well as {@code d} (days, converted to 24h before passing to Buildah). Blank returns
     * {@code null} so {@code --cache-ttl} is omitted.
     */
    public static Duration parseTtl(String configuredTtl) {
        String trimmed = StringUtils.trimToNull(configuredTtl);
        if (trimmed == null) {
            return null;
        }
        if (!DURATION_PATTERN.matcher(trimmed).matches()) {
            throw new IllegalArgumentException(
                    "Pipeline cache TTL must be a positive duration with units (ns, us, ms, s, m, h, d): "
                            + trimmed);
        }
        Duration total = Duration.ZERO;
        Matcher matcher = DURATION_TOKEN.matcher(trimmed);
        while (matcher.find()) {
            try {
                long value = Long.parseLong(matcher.group(1));
                Duration part = switch (matcher.group(2)) {
                    case "d" -> Duration.ofDays(value);
                    case "h" -> Duration.ofHours(value);
                    case "m" -> Duration.ofMinutes(value);
                    case "s" -> Duration.ofSeconds(value);
                    case "ms" -> Duration.ofMillis(value);
                    case "us", "µs", "μs" -> Duration.ofNanos(Math.multiplyExact(value, 1_000L));
                    case "ns" -> Duration.ofNanos(value);
                    default -> throw new IllegalArgumentException("Unsupported duration unit: " + matcher.group(2));
                };
                total = total.plus(part);
            } catch (NumberFormatException | ArithmeticException exception) {
                throw new IllegalArgumentException(
                        "Pipeline cache TTL exceeds Buildah maximum duration: " + trimmed, exception);
            }
            if (total.compareTo(MAX_GO_DURATION) > 0) {
                throw new IllegalArgumentException(
                        "Pipeline cache TTL exceeds Buildah maximum duration: " + trimmed);
            }
        }
        if (total.isZero() || total.isNegative()) {
            throw new IllegalArgumentException("Pipeline cache TTL must be positive: " + trimmed);
        }
        return total;
    }

    /**
     * Validates a cache TTL and formats it as a Go {@code time.ParseDuration} string for Buildah
     * ({@code --cache-ttl}). {@code null} returns {@code null} (omitting the flag); zero, negative,
     * or out-of-range durations are rejected because Buildah treats {@code 0} as {@code --no-cache}.
     */
    public static String formatTtl(Duration ttl) {
        if (ttl == null) {
            return null;
        }
        if (ttl.isZero() || ttl.isNegative()) {
            throw new IllegalArgumentException("Pipeline cache TTL must be positive: " + ttl);
        }
        if (ttl.compareTo(MAX_GO_DURATION) > 0) {
            throw new IllegalArgumentException("Pipeline cache TTL exceeds Buildah maximum duration: " + ttl);
        }
        if (ttl.getNano() == 0) {
            long seconds = ttl.getSeconds();
            if (seconds % 3600L == 0) {
                return (seconds / 3600L) + "h";
            }
            if (seconds % 60L == 0) {
                return (seconds / 60L) + "m";
            }
            return seconds + "s";
        }
        long nanos = ttl.toNanos();
        if (nanos % 1_000_000L == 0) {
            return (nanos / 1_000_000L) + "ms";
        }
        if (nanos % 1_000L == 0) {
            return (nanos / 1_000L) + "us";
        }
        return nanos + "ns";
    }
}
