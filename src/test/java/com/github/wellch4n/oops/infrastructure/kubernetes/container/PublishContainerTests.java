package com.github.wellch4n.oops.infrastructure.kubernetes.container;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig;
import com.github.wellch4n.oops.domain.delivery.Pipeline;
import com.github.wellch4n.oops.domain.delivery.PipelineBuildConfig;
import com.github.wellch4n.oops.domain.shared.BuildVariable;
import com.github.wellch4n.oops.domain.shared.DockerFileType;
import io.fabric8.kubernetes.api.model.EnvVar;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Arrays;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class PublishContainerTests {

    @Test
    void passesInterpolatedBuildahArgumentsPositionally() {
        Application application = new Application();
        application.setName("demo'app");

        ApplicationBuildConfig buildConfig = new ApplicationBuildConfig();
        ApplicationBuildConfig.DockerFileConfig dockerFileConfig = new ApplicationBuildConfig.DockerFileConfig();
        dockerFileConfig.setType(DockerFileType.BUILTIN);
        dockerFileConfig.setPath("Dockerfile with spaces; touch /tmp/pwn's");
        buildConfig.setDockerFileConfig(dockerFileConfig);

        Pipeline pipeline = new Pipeline();
        pipeline.setId("pipe$(bad)");

        PublishContainer container = new PublishContainer(
                application,
                buildConfig,
                pipeline,
                "registry.example.com/team;touch /tmp/pwn",
                "quay.io/buildah/stable:v1.43.1",
                null);

        String shellCommand = container.getCommand().get(3);

        assertFalse(shellCommand.contains("cat >"));
        assertTrue(shellCommand.contains("base64 -d > /tmp/registries.conf"));
        assertTrue(shellCommand.contains("${1+\"$@\"} -t \"$artifact\" -f \"$dockerfile\" /workspace"));
        assertTrue(shellCommand.contains("buildah push"));
        assertTrue(shellCommand.contains("printf '%s' \"$3\""));
        assertEquals("publish", container.getCommand().get(4));
        assertEquals("registry.example.com/team;touch /tmp/pwn/demo'app:pipe$(bad)", container.getCommand().get(5));
        assertEquals("Dockerfile with spaces; touch /tmp/pwn's", container.getCommand().get(6));
    }

    @Test
    void passesBuildVariablesAsTrailingArgumentsNotShellText() {
        Pipeline pipeline = pipeline("pipe");
        pipeline.setBuildConfig(new PipelineBuildConfig(Arrays.asList(
                new BuildVariable("API_URL", "https://api.test/?a=1&b=2"),
                new BuildVariable("GREETING", "it's \"quoted\"; $(touch /tmp/pwn)"),
                new BuildVariable("MULTILINE", "line1\nline2"),
                new BuildVariable("EMPTY", null))));

        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline,
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null);

        List<String> command = container.getCommand();
        assertFalse(command.get(3).contains("API_URL"));
        assertFalse(command.get(3).contains("pwn"));
        assertTrue(command.get(3).contains("${1+\"$@\"} -t \"$artifact\" -f \"$dockerfile\" /workspace"));
        assertEquals(List.of(
                "--build-arg", "API_URL=https://api.test/?a=1&b=2",
                "--build-arg", "GREETING=it's \"quoted\"; $$(touch /tmp/pwn)",
                "--build-arg", "MULTILINE=line1\nline2",
                "--build-arg", "EMPTY="), command.subList(8, command.size()));
        assertEquals(List.of("REGISTRY_AUTH_FILE"), commandEnvNames(container));
    }

    @Test
    void combinesRegistryLayerCacheAndBuildVariablesPositionally() {
        Pipeline pipeline = pipeline("pipe");
        pipeline.setBuildConfig(new PipelineBuildConfig(List.of(
                new BuildVariable("NODE_ENV", "production"))));

        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline,
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null,
                new PublishContainer.CacheConfig(true, "oops-build-cache", Duration.ofHours(24)));

        assertEquals(List.of(
                "--layers",
                "--cache-from", "registry.example.com/team/oops-build-cache",
                "--cache-to", "registry.example.com/team/oops-build-cache",
                "--cache-ttl", "24h",
                "--build-arg", "NODE_ENV=production"), container.getCommand().subList(8, container.getCommand().size()));
    }

    @Test
    void pipelineBuildVariablesStayOutOfThePublishEnvironment() {
        Pipeline pipeline = pipeline("pipe");
        pipeline.setBuildConfig(new PipelineBuildConfig(List.of(
                new BuildVariable("HTTP_PROXY", "http://proxy:3128"),
                new BuildVariable("API_URL", "https://api.test"))));

        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline,
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null);

        assertEquals(List.of("REGISTRY_AUTH_FILE"), commandEnvNames(container));
        assertEquals("/var/buildah/.docker/config.json", container.getEnv().getFirst().getValue());
        assertFalse(container.getEnv().stream().anyMatch(env -> "HTTP_PROXY".equals(env.getName())));
        assertFalse(container.getEnv().stream().anyMatch(env -> "API_URL".equals(env.getName())));
    }

    @Test
    void aPipelineWithoutBuildConfigAddsNoArguments() {
        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null);

        assertEquals(8, container.getCommand().size());
    }

    @Test
    void buildsAndPushesWithTheOverlayStorageDriver() {
        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null);

        String shellCommand = container.getCommand().get(3);

        // Both calls, not just the build: a push that re-opens the store under vfs would copy
        // every layer again, which is the stall this replaced.
        assertFalse(shellCommand.contains("--storage-driver=vfs"));
        assertEquals(2, shellCommand.split("--storage-driver=overlay", -1).length - 1);
    }

    @Test
    void skipsInvalidRegistryMirrorLocations() {
        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                Map.of("index.docker.io", "docker.m.daocloud.io", "evil\"prefix", "mirror", "quay.io", "bad\nmirror"));

        String registriesConf = new String(
                Base64.getDecoder().decode(container.getCommand().get(7)),
                StandardCharsets.UTF_8);

        assertTrue(registriesConf.contains("prefix = \"docker.io\""));
        assertTrue(registriesConf.contains("location = \"docker.m.daocloud.io\""));
        assertFalse(registriesConf.contains("evil"));
        assertFalse(registriesConf.contains("bad\nmirror"));
    }

    @Test
    void omitsRegistryLayerCacheFlagsWhenDisabled() {
        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null,
                new PublishContainer.CacheConfig(false, "oops-build-cache:latest", Duration.ZERO));

        assertEquals(8, container.getCommand().size());
    }

    @Test
    void passesRegistryLayerCacheArgumentsPositionallyWhenEnabled() {
        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.cn-hangzhou.aliyuncs.com/my-ns/",
                "quay.io/buildah/stable:v1.43.1",
                null,
                new PublishContainer.CacheConfig(true, "/oops-build-cache/", Duration.ofDays(7)));

        String shellCommand = container.getCommand().get(3);

        assertEquals("registry.cn-hangzhou.aliyuncs.com/my-ns/demo:pipe", container.getArtifact());
        assertEquals("registry.cn-hangzhou.aliyuncs.com/my-ns/demo:pipe", container.getCommand().get(5));
        assertTrue(shellCommand.contains("${1+\"$@\"} -t \"$artifact\" -f \"$dockerfile\" /workspace"));
        assertFalse(shellCommand.contains("oops-build-cache"));
        assertFalse(shellCommand.contains("168h"));
        assertEquals(
                List.of(
                        "--layers",
                        "--cache-from", "registry.cn-hangzhou.aliyuncs.com/my-ns/oops-build-cache",
                        "--cache-to", "registry.cn-hangzhou.aliyuncs.com/my-ns/oops-build-cache",
                        "--cache-ttl", "168h"),
                container.getCommand().subList(8, container.getCommand().size()));
    }

    @Test
    void defaultsCacheRepositoryAndOmitsTtlWhenBlank() {
        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null,
                new PublishContainer.CacheConfig(true, " \t\n ", null));

        assertEquals(
                List.of(
                        "--layers",
                        "--cache-from", "registry.example.com/team/oops-build-cache",
                        "--cache-to", "registry.example.com/team/oops-build-cache"),
                container.getCommand().subList(8, container.getCommand().size()));
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "\toops-build-cache\n",
            "\t/oops-build-cache/\n",
            "team/my--cache_1/v1.2__cache"
    })
    void trimsWhitespaceAndAcceptsValidOciCacheRepositoryNames(String configuredRepository) {
        PublishContainer container = new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.example.com/team/",
                "quay.io/buildah/stable:v1.43.1",
                null,
                new PublishContainer.CacheConfig(true, configuredRepository, Duration.ofMinutes(30)));

        String expectedRepo = "registry.example.com/team/"
                + configuredRepository.trim().replaceAll("^/+|/+$", "");
        assertEquals("registry.example.com/team/demo:pipe", container.getArtifact());
        assertEquals(
                List.of(
                        "--layers",
                        "--cache-from", expectedRepo,
                        "--cache-to", expectedRepo,
                        "--cache-ttl", "30m"),
                container.getCommand().subList(8, container.getCommand().size()));
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "oops-build-cache:latest",
            "oops-build-cache@sha256:abc",
            "Oops-Build-Cache",
            "foo//bar",
            "-cache",
            "cache-",
            ".cache",
            "_cache",
            "oops build cache",
            "a___b",
            "a..b"
    })
    void rejectsInvalidOciCacheRepositoryNames(String invalidRepository) {
        assertThrows(IllegalArgumentException.class, () -> new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null,
                new PublishContainer.CacheConfig(true, invalidRepository, Duration.ofHours(168))));
    }

    @Test
    void rejectsNonPositiveCacheTtlWhenEnabled() {
        assertThrows(IllegalArgumentException.class, () -> new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null,
                new PublishContainer.CacheConfig(true, "oops-build-cache", Duration.ZERO)));

        assertThrows(IllegalArgumentException.class, () -> new PublishContainer(
                application("demo"),
                null,
                pipeline("pipe"),
                "registry.example.com/team",
                "quay.io/buildah/stable:v1.43.1",
                null,
                new PublishContainer.CacheConfig(true, "oops-build-cache", Duration.ofHours(-1))));
    }

    private static Application application(String name) {
        Application application = new Application();
        application.setName(name);
        return application;
    }

    private static Pipeline pipeline(String id) {
        Pipeline pipeline = new Pipeline();
        pipeline.setId(id);
        return pipeline;
    }

    private static List<String> commandEnvNames(PublishContainer container) {
        return container.getEnv().stream().map(EnvVar::getName).toList();
    }
}
