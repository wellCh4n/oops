package com.github.wellch4n.oops.infrastructure.kubernetes.task;

import com.github.wellch4n.oops.infrastructure.config.PipelineCacheProperties;
import com.github.wellch4n.oops.infrastructure.config.PipelineImageProperties;
import com.github.wellch4n.oops.infrastructure.config.SpringContext;
import com.github.wellch4n.oops.infrastructure.kubernetes.container.*;
import com.github.wellch4n.oops.infrastructure.kubernetes.container.clone.CloneStrategyParam;
import com.github.wellch4n.oops.infrastructure.kubernetes.container.clone.GitCloneParam;
import com.github.wellch4n.oops.infrastructure.kubernetes.container.clone.ZipCloneParam;
import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig.DockerFileConfig;
import com.github.wellch4n.oops.domain.delivery.GitPublishConfig;
import com.github.wellch4n.oops.domain.delivery.Pipeline;
import com.github.wellch4n.oops.domain.delivery.ZipPublishConfig;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.BuildVariable;
import com.github.wellch4n.oops.domain.shared.DockerFileType;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesClients;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PipelineBuildPod;
import com.github.wellch4n.oops.application.port.ObjectStorage;
import com.github.wellch4n.oops.infrastructure.kubernetes.volume.ContainerStorageVolume;
import com.github.wellch4n.oops.infrastructure.kubernetes.volume.SecretVolume;
import com.github.wellch4n.oops.infrastructure.kubernetes.volume.WorkspaceVolume;
import io.fabric8.kubernetes.api.model.Container;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.concurrent.Callable;
import org.apache.commons.lang3.StringUtils;

/**
 * @author wellCh4n
 * @date 2025/7/5
 */
public class PipelineExecuteTask implements Callable<PipelineBuildPod> {

    private final Pipeline pipeline;
    private final Application application;
    private final ApplicationBuildConfig applicationBuildConfig;
    private final String buildCommand;

    private final Environment environment;

    private final PipelineImageProperties pipelineImageConfig;
    private final PipelineCacheProperties pipelineCacheConfig;

    private final String repositoryUrl;

    public PipelineExecuteTask(Pipeline pipeline,
                               Application application,
                               ApplicationBuildConfig applicationBuildConfig,
                               Environment environment) {
        this.pipeline = pipeline;
        this.application = application;
        if (applicationBuildConfig == null) {
            throw new IllegalStateException("Application build config not found.");
        }
        this.applicationBuildConfig = applicationBuildConfig;

        this.buildCommand = resolveBuildCommand(this.applicationBuildConfig, environment.getName()).orElse(null);

        this.environment = environment;

        this.pipelineImageConfig = SpringContext.getBean(PipelineImageProperties.class);
        this.pipelineCacheConfig = SpringContext.getBean(PipelineCacheProperties.class);

        String imageRepositoryUrl = environment.getImageRepository().getUrl();
        imageRepositoryUrl = imageRepositoryUrl.replaceAll("http://", "").replaceAll("https://", "");
        this.repositoryUrl = imageRepositoryUrl;

    }

    @Override
    public PipelineBuildPod call() {
        WorkspaceVolume workspaceVolume = new WorkspaceVolume();
        SecretVolume secretVolume = new SecretVolume();
        ContainerStorageVolume containerStorageVolume = new ContainerStorageVolume();

        List<Container> initContainers = new ArrayList<>();

        // From the pipeline's own snapshot, not the application's config: the summary shows the
        // snapshot, so the job has to run on the very same values. Every step that does real work
        // sees them — fetch (git and curl both take their settings from the environment), compile,
        // and publish, which also hands them to the image build as --build-arg.
        List<BuildVariable> buildVariables = pipeline.buildVariables();

        CloneContainer clone = new CloneContainer(application, buildCloneStrategyParam());
        clone.addBuildVariables(buildVariables);
        clone.addVolumeMounts(workspaceVolume.getVolumeMounts(), secretVolume.getVolumeMounts());
        initContainers.add(clone);

        DockerFileConfig dockerFileConfig = applicationBuildConfig.getDockerFileConfig();
        if (dockerFileConfig != null && dockerFileConfig.getType() == DockerFileType.USER) {
            DockerfileContainer dockerfile = new DockerfileContainer(dockerFileConfig, pipelineImageConfig.getClone());
            dockerfile.addVolumeMounts(workspaceVolume.getVolumeMounts());
            initContainers.add(dockerfile);
        }

        if (StringUtils.isNotEmpty(applicationBuildConfig.getBuildImage()) && StringUtils.isNotEmpty(buildCommand)) {
            CompileContainer build = new CompileContainer(application, applicationBuildConfig, buildCommand);
            build.addBuildVariables(buildVariables);
            build.addVolumeMounts(workspaceVolume.getVolumeMounts());
            initContainers.add(build);
        }

        PublishContainer.CacheConfig cacheConfig = pipelineCacheConfig.isEnabled()
                ? new PublishContainer.CacheConfig(
                        true,
                        pipelineCacheConfig.getRepository(),
                        pipelineCacheConfig.resolvedTtl()
                )
                : null;
        PublishContainer push = new PublishContainer(
                application,
                applicationBuildConfig,
                pipeline,
                repositoryUrl,
                pipelineImageConfig.getPush(),
                pipelineImageConfig.getRegistryMirrors(),
                cacheConfig
        );
        push.addVolumeMounts(workspaceVolume.getVolumeMounts(), secretVolume.getVolumeMounts(),
                containerStorageVolume.getVolumeMounts());
        push.addBuildVariables(buildVariables);
        initContainers.add(push);
        String artifact = push.getArtifact();

        DoneContainer done = new DoneContainer();
        done.addVolumeMounts(workspaceVolume.getVolumeMounts(), secretVolume.getVolumeMounts());

        PipelineBuildPod pipelineBuildPod = new PipelineBuildPod(application, pipeline, environment, initContainers, done);
        pipelineBuildPod.addVolumes(workspaceVolume.getVolumes(), secretVolume.getVolumes(),
                containerStorageVolume.getVolumes());
        pipelineBuildPod.setArtifact(artifact);

        try (var client = KubernetesClients.from(environment.getKubernetesApiServer())) {
            client.batch().v1().jobs().inNamespace(environment.getWorkNamespace()).resource(pipelineBuildPod).create();
        } catch (Exception e) {
            throw new IllegalStateException("Failed to create pipeline job: " + pipeline.getName(), e);
        }

        return pipelineBuildPod;
    }

    private CloneStrategyParam buildCloneStrategyParam() {
        ApplicationSourceType publishType = pipeline.getPublishType() != null
                ? pipeline.getPublishType()
                : applicationBuildConfig != null && applicationBuildConfig.getSourceType() != null
                        ? applicationBuildConfig.getSourceType()
                        : ApplicationSourceType.GIT;
        if (publishType == ApplicationSourceType.ZIP) {
            if (StringUtils.isEmpty(pipelineImageConfig.getZip())) {
                throw new IllegalStateException("ZIP source requires oops.pipeline.image.zip to be configured");
            }
            if (!(pipeline.getPublishConfig() instanceof ZipPublishConfig zipPublishConfig)) {
                throw new IllegalStateException("ZIP pipeline is missing its publish config: " + pipeline.getName());
            }
            String sourceImage = pipelineImageConfig.getZip();
            String sourceDownloadUrl;
            if (StringUtils.isNotEmpty(zipPublishConfig.objectKey())) {
                // presign at build time so a stored object key never goes stale, unlike a stored presigned URL
                ObjectStorage buildSourceStorage = SpringContext.getBean(ObjectStorage.class);
                sourceDownloadUrl = buildSourceStorage.resolveDownloadUrl(zipPublishConfig.objectKey());
            } else {
                sourceDownloadUrl = zipPublishConfig.url();
            }
            return new ZipCloneParam(sourceImage, sourceDownloadUrl, pipelineImageConfig.getUnzipExcludes());
        }
        if (!(pipeline.getPublishConfig() instanceof GitPublishConfig gitPublishConfig)) {
            throw new IllegalStateException("GIT pipeline is missing its publish config: " + pipeline.getName());
        }
        return new GitCloneParam(
                pipelineImageConfig.getClone(),
                gitPublishConfig.repository(),
                gitPublishConfig.branch(),
                true
        );
    }

    private static Optional<String> resolveBuildCommand(ApplicationBuildConfig buildConfig, String environmentName) {
        if (buildConfig == null || buildConfig.getEnvironmentConfigs() == null) {
            return Optional.empty();
        }
        for (ApplicationBuildConfig.EnvironmentConfig config : buildConfig.getEnvironmentConfigs()) {
            if (config != null && environmentName != null && environmentName.equals(config.getEnvironment())) {
                return Optional.ofNullable(config.getBuildCommand());
            }
        }
        return Optional.empty();
    }
}
