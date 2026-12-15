package com.github.wellch4n.oops.infrastructure.kubernetes.task;

import com.github.wellch4n.oops.infrastructure.config.IngressProperties;
import com.github.wellch4n.oops.infrastructure.config.OopsConstants;
import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationExpertConfig;
import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.application.ApplicationServiceConfig;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.delivery.Pipeline;
import com.github.wellch4n.oops.domain.delivery.RolloutState;
import com.github.wellch4n.oops.domain.shared.OopsTypes;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesClients;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.DeployContext;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.DeployProcessor;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.ImagePullSecretProcessor;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.IngressRouteProcessor;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.NamespaceProcessor;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.PriorityClassProcessor;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.ServiceProcessor;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.StatefulSetProcessor;
import io.fabric8.kubernetes.client.KubernetesClient;
import java.util.List;
import java.util.Map;
import lombok.extern.slf4j.Slf4j;

@Slf4j
public class ArtifactDeployTask implements Runnable {

    private final Pipeline pipeline;
    private final Application application;
    private final Environment environment;
    private final ApplicationRuntimeSpec.EnvironmentConfig runtimeSpec;
    private final ApplicationRuntimeSpec.HealthCheck healthCheck;
    private final ApplicationServiceConfig applicationServiceConfig;
    private final ApplicationExpertConfig.EnvironmentConfig expertConfig;
    private final IngressProperties ingressConfig;
    private final RolloutState rolloutState;

    private static final int SERVICE_PORT = 80;

    public ArtifactDeployTask(Pipeline pipeline, Application application,
                              Environment environment,
                              ApplicationRuntimeSpec.EnvironmentConfig environmentConfig,
                              ApplicationRuntimeSpec.HealthCheck healthCheck,
                              ApplicationServiceConfig applicationServiceConfig,
                              ApplicationExpertConfig.EnvironmentConfig expertConfig,
                              IngressProperties ingressConfig,
                              RolloutState rolloutState) {
        this.pipeline = pipeline;
        this.application = application;
        this.environment = environment;
        this.runtimeSpec = environmentConfig;
        this.healthCheck = healthCheck;
        this.applicationServiceConfig = applicationServiceConfig;
        this.expertConfig = expertConfig;
        this.ingressConfig = ingressConfig;
        this.rolloutState = rolloutState;
    }

    @Override
    public void run() {
        try (KubernetesClient client = KubernetesClients.from(environment.getKubernetesApiServer())) {
            DeployContext context = new DeployContext(
                    pipeline, application, environment, runtimeSpec, healthCheck,
                    applicationServiceConfig, expertConfig, ingressConfig, client, OopsConstants.PATCH_CONTEXT,
                    SERVICE_PORT, Map.of(
                            "oops.type", OopsTypes.APPLICATION.name(),
                            "oops.app.name", application.getName()),
                    rolloutState
            );

            List<DeployProcessor> processors = List.of(
                    new NamespaceProcessor(),
                    new ImagePullSecretProcessor(),
                    new PriorityClassProcessor(),
                    new StatefulSetProcessor(),
                    new ServiceProcessor(),
                    new IngressRouteProcessor()
            );

            processors.forEach(processor -> processor.process(context));
        }
    }
}
