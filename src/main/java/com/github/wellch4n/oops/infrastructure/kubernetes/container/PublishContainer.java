package com.github.wellch4n.oops.infrastructure.kubernetes.container;

import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig.DockerFileConfig;
import com.github.wellch4n.oops.domain.delivery.Pipeline;
import com.github.wellch4n.oops.domain.shared.DockerFileType;
import io.fabric8.kubernetes.api.model.Container;
import io.fabric8.kubernetes.api.model.ContainerBuilder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;
import lombok.Getter;
import org.apache.commons.lang3.StringUtils;

/**
 * @author wellCh4n
 * @date 2025/7/7
 */
public class PublishContainer extends BaseContainer {

    public static final String DEFAULT_CACHE_REPOSITORY = "oops-build-cache";
    private static final String DEFAULT_DOCKERFILE = "Dockerfile";
    private static final Pattern REGISTRY_LOCATION = Pattern.compile(
            "[a-zA-Z0-9][a-zA-Z0-9._:-]*(/[a-zA-Z0-9][a-zA-Z0-9._-]*)*");

    public record CacheConfig(boolean enabled, String repository, String ttl) {
    }

    @Getter
    private final String artifact;

    public PublishContainer(Application application,
                         ApplicationBuildConfig applicationBuildConfig,
                         Pipeline pipeline,
                         String repositoryUrl,
                         String image,
                         Map<String, String> registryMirrors) {
        this(application, applicationBuildConfig, pipeline, repositoryUrl, image, registryMirrors, null);
    }

    public PublishContainer(Application application,
                         ApplicationBuildConfig applicationBuildConfig,
                         Pipeline pipeline,
                         String repositoryUrl,
                         String image,
                         Map<String, String> registryMirrors,
                         CacheConfig cacheConfig) {
        this.artifact = repositoryUrl + "/" + application.getName() + ":" + pipeline.getId();
        String dockerFile;
        if (applicationBuildConfig != null) {
            DockerFileConfig dockerFileConfig = applicationBuildConfig.getDockerFileConfig();
            if (dockerFileConfig != null && dockerFileConfig.getType() == DockerFileType.USER) {
                dockerFile = DEFAULT_DOCKERFILE;
            } else if (dockerFileConfig != null) {
                dockerFile = StringUtils.defaultIfBlank(dockerFileConfig.getPath(), DEFAULT_DOCKERFILE);
            } else {
                dockerFile = DEFAULT_DOCKERFILE;
            }
        } else {
            dockerFile = DEFAULT_DOCKERFILE;
        }

        String registriesConf = buildRegistriesConf(registryMirrors);
        String registriesConfEncoded = Base64.getEncoder().encodeToString(
                registriesConf.getBytes(StandardCharsets.UTF_8));

        String buildahCacheFlags = "";
        List<String> extraArgs = new ArrayList<>();
        if (cacheConfig != null && cacheConfig.enabled()) {
            String cacheRepository = resolveCacheRepository(repositoryUrl, cacheConfig.repository());
            String cacheTtl = StringUtils.trimToNull(cacheConfig.ttl());
            if (cacheTtl != null) {
                buildahCacheFlags = " --layers --cache-from \"$4\" --cache-to \"$4\" --cache-ttl \"$5\"";
                extraArgs.add(cacheRepository);
                extraArgs.add(cacheTtl);
            } else {
                buildahCacheFlags = " --layers --cache-from \"$4\" --cache-to \"$4\"";
                extraArgs.add(cacheRepository);
            }
        }

        // overlay, not vfs: vfs copies the whole tree for every layer, so a build of any size
        // spends minutes silently copying after its last log line, and the store grows to the
        // image size times the layer count. The store is on the emptyDir that
        // ContainerStorageVolume mounts here — on the container's own writable layer, where it
        // would otherwise sit, every write additionally pays an overlayfs copy-up.
        String command = """
                printf '%s' "$3" | base64 -d > /tmp/registries.conf
                buildah bud --storage-driver=overlay --tls-verify=false --isolation chroot --registries-conf /tmp/registries.conf__CACHE_FLAGS__ -t "$1" -f "$2" /workspace
                buildah push --storage-driver=overlay --tls-verify=false --registries-conf /tmp/registries.conf "$1"
                """.replace("__CACHE_FLAGS__", buildahCacheFlags);

        List<String> fullCommand = new ArrayList<>();
        fullCommand.add("sh");
        fullCommand.add("-eu");
        fullCommand.add("-c");
        fullCommand.add(command);
        fullCommand.add("publish");
        fullCommand.add(this.artifact);
        fullCommand.add(dockerFile);
        fullCommand.add(registriesConfEncoded);
        fullCommand.addAll(extraArgs);

        ContainerBuilder builder = new ContainerBuilder()
                .withName("publish")
                .withImage(image)
                .withWorkingDir("/workspace")
                .withCommand(fullCommand);

        builder.addNewEnv()
                .withName("REGISTRY_AUTH_FILE")
                .withValue("/var/buildah/.docker/config.json")
                .endEnv();

        builder.withNewSecurityContext()
                .withPrivileged(true)
                .endSecurityContext();

        Container container = builder.build();

        this.setName(container.getName());
        this.setImage(container.getImage());
        this.setWorkingDir(container.getWorkingDir());
        this.setCommand(container.getCommand());
        this.setEnv(container.getEnv());
        this.setSecurityContext(container.getSecurityContext());
    }

    /**
     * Convert Kaniko-style registry mirror mapping ({@code source=mirror,source=mirror}) to
     * Buildah registries.conf TOML format.
     */
    private static String buildRegistriesConf(Map<String, String> registryMirrors) {
        StringBuilder conf = new StringBuilder();
        conf.append("unqualified-search-registries = [\"docker.io\"]\n\n");
        if (registryMirrors == null || registryMirrors.isEmpty()) {
            return conf.toString();
        }
        for (Map.Entry<String, String> entry : registryMirrors.entrySet()) {
            String prefix = entry.getKey().trim();
            String mirror = entry.getValue().trim();
            if (prefix.isEmpty() || mirror.isEmpty()) {
                continue;
            }
            if ("index.docker.io".equals(prefix)) {
                prefix = "docker.io";
            }
            if (isInvalidRegistryLocation(prefix) || isInvalidRegistryLocation(mirror)) {
                continue;
            }
            conf.append("[[registry]]\n");
            conf.append("prefix = \"").append(prefix).append("\"\n");
            conf.append("location = \"").append(prefix).append("\"\n");
            conf.append("\n");
            conf.append("[[registry.mirror]]\n");
            conf.append("location = \"").append(mirror).append("\"\n");
            conf.append("\n");
        }
        return conf.toString();
    }

    private static String resolveCacheRepository(String repositoryUrl, String configuredRepository) {
        String cacheRepoName = StringUtils.strip(configuredRepository, "/ ");
        if (StringUtils.isBlank(cacheRepoName)) {
            cacheRepoName = DEFAULT_CACHE_REPOSITORY;
        }
        if (cacheRepoName.contains(":") || cacheRepoName.contains("@") || StringUtils.containsWhitespace(cacheRepoName)) {
            throw new IllegalArgumentException(
                    "Pipeline cache repository must be a repository name without tag, digest, or whitespace: "
                            + cacheRepoName);
        }
        return StringUtils.stripEnd(repositoryUrl, "/") + "/" + cacheRepoName;
    }

    private static boolean isInvalidRegistryLocation(String value) {
        return !REGISTRY_LOCATION.matcher(value).matches();
    }
}
