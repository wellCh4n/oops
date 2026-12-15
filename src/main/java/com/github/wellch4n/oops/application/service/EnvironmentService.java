package com.github.wellch4n.oops.application.service;

import com.github.wellch4n.oops.application.event.EnvironmentConfigChangedEvent;
import com.github.wellch4n.oops.application.port.EnvironmentGateway;
import com.github.wellch4n.oops.application.port.repository.EnvironmentRepository;
import com.github.wellch4n.oops.application.port.repository.PipelineRepository;
import com.github.wellch4n.oops.domain.delivery.DeploymentConcurrencyPolicy;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.shared.exception.BizException;
import com.github.wellch4n.oops.shared.util.ResourceNameChecker;
import java.util.List;
import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.context.ApplicationEventPublisher;
import org.springframework.stereotype.Service;

/**
 * @author wellCh4n
 * @date 2025/7/31
 */

@Slf4j
@Service
public class EnvironmentService {

    private final EnvironmentRepository environmentRepository;
    private final EnvironmentGateway environmentGateway;
    private final ApplicationEventPublisher eventPublisher;
    private final PipelineRepository pipelineRepository;
    private final DeploymentConcurrencyPolicy deploymentConcurrencyPolicy;

    public EnvironmentService(EnvironmentRepository environmentRepository,
                              EnvironmentGateway environmentGateway,
                              ApplicationEventPublisher eventPublisher,
                              PipelineRepository pipelineRepository,
                              DeploymentConcurrencyPolicy deploymentConcurrencyPolicy) {
        this.environmentRepository = environmentRepository;
        this.environmentGateway = environmentGateway;
        this.eventPublisher = eventPublisher;
        this.pipelineRepository = pipelineRepository;
        this.deploymentConcurrencyPolicy = deploymentConcurrencyPolicy;
    }

    public List<Environment> getEnvironments() {
        return environmentRepository.findAll();
    }

    public Environment getEnvironment(String name) {
        return environmentRepository.findFirstByName(name);
    }

    public Environment getEnvironmentById(String id) {
        return environmentRepository.findById(id).orElse(null);
    }

    public Boolean updateClusterConfig(String id, Environment environment) {
        Environment existingEnvironment = environmentRepository.findById(id)
                .orElseThrow(() -> new BizException("Environment with id " + id + " does not exist."));

        existingEnvironment.setKubernetesApiServer(environment.getKubernetesApiServer());
        existingEnvironment.setWorkNamespace(environment.getWorkNamespace());
        existingEnvironment.setBuildStorageClass(environment.getBuildStorageClass());

        // The work namespace or cluster may have changed — re-sync stored credentials into it.
        syncDockerHubSecret(existingEnvironment);
        syncGitCredentialSecret(existingEnvironment);
        environmentRepository.saveAndFlush(existingEnvironment);
        eventPublisher.publishEvent(new EnvironmentConfigChangedEvent(existingEnvironment.getName()));
        return true;
    }

    public Boolean updateCredentialConfig(String id, Environment environment) {
        Environment existingEnvironment = environmentRepository.findById(id)
                .orElseThrow(() -> new BizException("Environment with id " + id + " does not exist."));

        existingEnvironment.setImageRepository(environment.getImageRepository());
        existingEnvironment.setGitCredential(environment.getGitCredential());

        syncDockerHubSecret(existingEnvironment);
        syncGitCredentialSecret(existingEnvironment);
        environmentRepository.saveAndFlush(existingEnvironment);
        return true;
    }

    public Environment createEnvironment(Environment environment) {
        try {
            ResourceNameChecker.checkEnvironmentName(environment.getName());
        } catch (IllegalArgumentException exception) {
            throw new BizException(exception.getMessage(), exception);
        }
        Environment existing = environmentRepository.findFirstByName(environment.getName());
        if (existing != null) {
            throw new BizException("Environment already exists: " + environment.getName());
        }
        syncDockerHubSecret(environment);
        syncGitCredentialSecret(environment);
        Environment saved = environmentRepository.save(environment);
        eventPublisher.publishEvent(new EnvironmentConfigChangedEvent(saved.getName()));
        return saved;
    }

    public KubernetesValidationResult validateKubernetes(KubernetesValidationRequest request) {
        Environment.KubernetesApiServer kubernetesApiServer = request.getKubernetesApiServer();
        String workNamespace = request.getWorkNamespace();

        if (kubernetesApiServer == null || !environmentGateway.canConnect(kubernetesApiServer)) {
            return new KubernetesValidationResult(false, "CONNECTION_FAILED", "Unable to connect to Kubernetes API Server");
        }

        if (workNamespace == null || workNamespace.isEmpty()) {
             return new KubernetesValidationResult(true, "VALID", "Connection successful");
        }

        try {
            if (!environmentGateway.namespaceExists(kubernetesApiServer, workNamespace)) {
                return new KubernetesValidationResult(false, "NAMESPACE_MISSING", "Work namespace does not exist");
            }
            return new KubernetesValidationResult(true, "VALID", "Validation passed");
        } catch (Exception exception) {
            return new KubernetesValidationResult(false, "ERROR", "Validation failed: " + exception.getMessage());
        }
    }

    public Boolean createNamespace(KubernetesValidationRequest request) {
        Environment.KubernetesApiServer kubernetesApiServer = request.getKubernetesApiServer();
        String workNamespace = request.getWorkNamespace();

        try {
            environmentGateway.createNamespace(kubernetesApiServer, workNamespace);
            return true;
        } catch (Exception exception) {
            throw new BizException("Failed to create work namespace: " + exception.getMessage(), exception);
        }
    }

    public Boolean validateImageRepository(Environment.ImageRepository imageRepository) {
        return environmentGateway.isImageRepositoryValid(imageRepository);
    }

    @Data
    @NoArgsConstructor
    @AllArgsConstructor
    public static class KubernetesValidationRequest {
        private Environment.KubernetesApiServer kubernetesApiServer;
        private String workNamespace;
    }

    @Data
    @NoArgsConstructor
    @AllArgsConstructor
    public static class KubernetesValidationResult {
        private boolean success;
        private String status; // VALID, CONNECTION_FAILED, NAMESPACE_MISSING, ERROR
        private String message;
    }

    private void syncDockerHubSecret(Environment environment) {
        try {
            environmentGateway.syncImagePullSecret(environment);
            log.info("Synced dockerhub secret to namespace: {}", environment.getWorkNamespace());
        } catch (Exception exception) {
            throw new BizException("Failed to sync dockerhub secret to namespace "
                    + environment.getWorkNamespace() + ": " + exception.getMessage(), exception);
        }
    }

    private void syncGitCredentialSecret(Environment environment) {
        try {
            environmentGateway.syncGitCredentialSecret(environment);
            log.info("Synced git-credential secret to namespace: {}", environment.getWorkNamespace());
        } catch (Exception exception) {
            throw new BizException("Failed to sync git-credential secret to namespace "
                    + environment.getWorkNamespace() + ": " + exception.getMessage(), exception);
        }
    }

    public Boolean deleteEnvironment(String id) {
        String environmentName = environmentRepository.findById(id)
                .map(Environment::getName)
                .orElse(null);
        if (environmentName != null) {
            deploymentConcurrencyPolicy.ensureNoActiveRollout(
                    pipelineRepository.existsByEnvironmentAndStatusIn(
                            environmentName, deploymentConcurrencyPolicy.activePipelineStatuses()),
                    "Cannot delete environment while an active deployment or canary rollout exists: "
                            + environmentName);
        }
        environmentRepository.deleteById(id);
        eventPublisher.publishEvent(new EnvironmentConfigChangedEvent(environmentName));
        return true;
    }
}
