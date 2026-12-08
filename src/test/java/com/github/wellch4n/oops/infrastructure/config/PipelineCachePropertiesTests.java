package com.github.wellch4n.oops.infrastructure.config;

import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.nio.charset.StandardCharsets;
import java.time.Duration;
import org.junit.jupiter.api.Test;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.boot.env.YamlPropertySourceLoader;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.env.PropertySource;
import org.springframework.core.io.ByteArrayResource;

class PipelineCachePropertiesTests {

    private final ApplicationContextRunner contextRunner = new ApplicationContextRunner()
            .withUserConfiguration(TestConfig.class);

    @Test
    void skipsValidationWhenDisabled() {
        contextRunner
                .withPropertyValues(
                        "oops.pipeline.cache.enabled=false",
                        "oops.pipeline.cache.repository=oops-build-cache:latest",
                        "oops.pipeline.cache.ttl=0s")
                .run(context -> {
                    assertThat(context).hasNotFailed();
                    assertThat(context).hasSingleBean(PipelineCacheProperties.class);
                });
    }

    @Test
    void bindsDayCompoundAndBlankTtlValues() throws Exception {
        contextRunner
                .withPropertyValues(
                        "oops.pipeline.cache.enabled=true",
                        "oops.pipeline.cache.repository=team/oops-build-cache",
                        "oops.pipeline.cache.ttl=7d")
                .run(context -> {
                    assertThat(context).hasNotFailed();
                    PipelineCacheProperties props = context.getBean(PipelineCacheProperties.class);
                    assertEquals(Duration.ofDays(7), props.resolvedTtl());
                    assertEquals("168h", PipelineCacheProperties.formatTtl(props.resolvedTtl()));
                });

        contextRunner
                .withPropertyValues(
                        "oops.pipeline.cache.enabled=true",
                        "oops.pipeline.cache.ttl=1h30m")
                .run(context -> {
                    assertThat(context).hasNotFailed();
                    PipelineCacheProperties props = context.getBean(PipelineCacheProperties.class);
                    assertEquals(Duration.ofMinutes(90), props.resolvedTtl());
                    assertEquals("90m", PipelineCacheProperties.formatTtl(props.resolvedTtl()));
                });

        String blankTtlYaml = """
                oops:
                  pipeline:
                    cache:
                      enabled: true
                      ttl:
                """;
        var yamlSources = new YamlPropertySourceLoader()
                .load("test-yaml", new ByteArrayResource(blankTtlYaml.getBytes(StandardCharsets.UTF_8)));

        contextRunner
                .withInitializer(ctx -> {
                    for (PropertySource<?> source : yamlSources) {
                        ctx.getEnvironment().getPropertySources().addFirst(source);
                    }
                })
                .run(context -> {
                    assertThat(context).hasNotFailed();
                    PipelineCacheProperties props = context.getBean(PipelineCacheProperties.class);
                    assertNull(props.resolvedTtl());
                    assertNull(PipelineCacheProperties.formatTtl(props.resolvedTtl()));
                });
    }

    @Test
    void failsFastAtStartupWhenEnabledWithInvalidRepository() {
        contextRunner
                .withPropertyValues(
                        "oops.pipeline.cache.enabled=true",
                        "oops.pipeline.cache.repository=oops-build-cache:latest")
                .run(context -> assertThat(context).hasFailed());

        contextRunner
                .withPropertyValues(
                        "oops.pipeline.cache.enabled=true",
                        "oops.pipeline.cache.repository=Oops-Build-Cache")
                .run(context -> assertThat(context).hasFailed());
    }

    @Test
    void failsFastAtStartupWhenEnabledWithNonPositiveOrInvalidTtl() {
        for (String invalidTtl : new String[]{"0", "0s", "0h0m", "-1h", "7", "7x", "1.5h"}) {
            contextRunner
                    .withPropertyValues(
                            "oops.pipeline.cache.enabled=true",
                            "oops.pipeline.cache.ttl=" + invalidTtl)
                    .run(context -> assertThat(context)
                            .as("ttl=%s should fail startup", invalidTtl)
                            .hasFailed());
        }
    }

    @Test
    void parsesAndFormatsDurationsIntoGoDurationUnits() {
        assertNull(PipelineCacheProperties.parseTtl(null));
        assertNull(PipelineCacheProperties.parseTtl(" \t\n "));
        assertNull(PipelineCacheProperties.formatTtl(null));

        assertEquals("168h", PipelineCacheProperties.formatTtl(PipelineCacheProperties.parseTtl("7d")));
        assertEquals("180h", PipelineCacheProperties.formatTtl(PipelineCacheProperties.parseTtl("7d12h")));
        assertEquals("30m", PipelineCacheProperties.formatTtl(PipelineCacheProperties.parseTtl("30m")));
        assertEquals("90s", PipelineCacheProperties.formatTtl(PipelineCacheProperties.parseTtl("90s")));
        assertEquals("500ms", PipelineCacheProperties.formatTtl(PipelineCacheProperties.parseTtl("500ms")));
        assertEquals("250us", PipelineCacheProperties.formatTtl(PipelineCacheProperties.parseTtl("250µs")));
        assertEquals("1ns", PipelineCacheProperties.formatTtl(PipelineCacheProperties.parseTtl("1ns")));

        assertThrows(IllegalArgumentException.class, () -> PipelineCacheProperties.parseTtl("0s"));
        assertThrows(IllegalArgumentException.class, () -> PipelineCacheProperties.parseTtl("3000000h"));
        assertThrows(IllegalArgumentException.class, () -> PipelineCacheProperties.parseTtl("999999999999999999999h"));
        assertThrows(IllegalArgumentException.class, () -> PipelineCacheProperties.formatTtl(Duration.ZERO));
        assertThrows(IllegalArgumentException.class, () -> PipelineCacheProperties.formatTtl(Duration.ofSeconds(-5)));
        assertThrows(IllegalArgumentException.class, () -> PipelineCacheProperties.formatTtl(
                Duration.ofNanos(Long.MAX_VALUE).plusNanos(1)));
    }

    @Configuration
    @EnableConfigurationProperties(PipelineCacheProperties.class)
    static class TestConfig {
    }
}
