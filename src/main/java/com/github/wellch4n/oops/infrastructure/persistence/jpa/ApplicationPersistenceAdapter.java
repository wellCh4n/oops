package com.github.wellch4n.oops.infrastructure.persistence.jpa;

import com.github.wellch4n.oops.application.port.repository.PageResult;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.function.UnaryOperator;
import org.springframework.data.domain.PageRequest;
import org.springframework.stereotype.Component;
import org.springframework.transaction.annotation.Transactional;

@Component
public class ApplicationPersistenceAdapter implements com.github.wellch4n.oops.application.port.repository.ApplicationRepository {
    private final ApplicationRepository applicationRepository;
    private final ApplicationBuildConfigRepository buildConfigRepository;
    private final ApplicationRuntimeSpecRepository runtimeSpecRepository;
    private final ApplicationEnvironmentRepository environmentRepository;
    private final ApplicationServiceConfigRepository serviceConfigRepository;
    private final ApplicationCollaboratorRepository collaboratorRepository;
    private final ApplicationExpertConfigRepository expertConfigRepository;
    private final ApplicationAlertStateRepository alertStateRepository;

    public ApplicationPersistenceAdapter(
            ApplicationRepository applicationRepository,
            ApplicationBuildConfigRepository buildConfigRepository,
            ApplicationRuntimeSpecRepository runtimeSpecRepository,
            ApplicationEnvironmentRepository environmentRepository,
            ApplicationServiceConfigRepository serviceConfigRepository,
            ApplicationCollaboratorRepository collaboratorRepository,
            ApplicationExpertConfigRepository expertConfigRepository,
            ApplicationAlertStateRepository alertStateRepository
    ) {
        this.applicationRepository = applicationRepository;
        this.buildConfigRepository = buildConfigRepository;
        this.runtimeSpecRepository = runtimeSpecRepository;
        this.environmentRepository = environmentRepository;
        this.serviceConfigRepository = serviceConfigRepository;
        this.collaboratorRepository = collaboratorRepository;
        this.expertConfigRepository = expertConfigRepository;
        this.alertStateRepository = alertStateRepository;
    }

    @Override
    public com.github.wellch4n.oops.domain.application.Application findAggregate(String namespace, String name) {
        com.github.wellch4n.oops.domain.application.Application application = findByNamespaceAndName(namespace, name);
        if (application == null) {
            return null;
        }
        hydrateAggregate(application);
        return application;
    }

    @Override
    public List<com.github.wellch4n.oops.domain.application.Application> findByEnvironmentWithRuntimeSpec(String environment) {
        List<ApplicationEnvironment> bindings = environmentRepository.findByEnvironment(environment);
        if (bindings.isEmpty()) {
            return List.of();
        }

        Set<String> namespaces = new LinkedHashSet<>();
        Set<String> names = new LinkedHashSet<>();
        Set<String> boundKeys = new LinkedHashSet<>();
        for (ApplicationEnvironment binding : bindings) {
            if (binding.getNamespace() == null || binding.getApplicationName() == null) {
                continue;
            }
            namespaces.add(binding.getNamespace());
            names.add(binding.getApplicationName());
            boundKeys.add(binding.getNamespace() + "/" + binding.getApplicationName());
        }
        if (boundKeys.isEmpty()) {
            return List.of();
        }

        Map<String, com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec> specsByKey = new HashMap<>();
        for (ApplicationRuntimeSpec spec : runtimeSpecRepository.findByNamespaceInAndApplicationNameIn(namespaces, names)) {
            String key = spec.getNamespace() + "/" + spec.getApplicationName();
            if (boundKeys.contains(key)) {
                specsByKey.put(key, PersistenceMapper.toDomain(spec));
            }
        }

        List<com.github.wellch4n.oops.domain.application.Application> result = new ArrayList<>();
        for (Application entity : applicationRepository.findByNamespaceInAndNameIn(namespaces, names)) {
            String key = entity.getNamespace() + "/" + entity.getName();
            if (!boundKeys.contains(key)) {
                continue;
            }
            com.github.wellch4n.oops.domain.application.Application domain = PersistenceMapper.toDomain(entity);
            domain.setRuntimeSpec(specsByKey.get(key));
            result.add(domain);
        }
        return result;
    }

    @Override
    public PageResult<com.github.wellch4n.oops.domain.application.Application> findPageByNamespaceAndKeywordOrderedByOwner(
            String namespace,
            String keyword,
            String currentUserId,
            String ownerId,
            int page,
            int size
    ) {
        var result = applicationRepository.findByNamespaceAndNameContainingIgnoreCaseOrderByPublishAndOwnerAndCreatedTime(
                namespace, keyword, currentUserId, ownerId, PageRequest.of(Math.max(page - 1, 0), size));
        return new PageResult<>(
                result.getTotalElements(),
                PersistenceMapper.convertList(result.getContent(), PersistenceMapper::toDomain),
                result.getSize(),
                result.getTotalPages()
        );
    }

    @Override
    public List<com.github.wellch4n.oops.domain.application.Application> findByNameContainingIgnoreCase(String keyword) {
        return PersistenceMapper.convertList(applicationRepository.findByNameContainingIgnoreCase(keyword), PersistenceMapper::toDomain);
    }

    @Override
    public List<com.github.wellch4n.oops.domain.application.Application> findByNamespaceInAndNameIn(
            Collection<String> namespaces, Collection<String> names) {
        if (namespaces.isEmpty() || names.isEmpty()) {
            return List.of();
        }
        return PersistenceMapper.convertList(
                applicationRepository.findByNamespaceInAndNameIn(namespaces, names), PersistenceMapper::toDomain);
    }

    @Override
    public List<com.github.wellch4n.oops.domain.application.Application> query(String namespace, String name) {
        return PersistenceMapper.convertList(applicationRepository.findAll((root, query, criteriaBuilder) -> {
            List<jakarta.persistence.criteria.Predicate> predicates = new ArrayList<>();
            if (name != null && !name.isBlank()) {
                predicates.add(criteriaBuilder.like(root.get("name"), "%" + name + "%"));
            }
            if (namespace != null && !namespace.isBlank()) {
                predicates.add(criteriaBuilder.equal(root.get("namespace"), namespace));
            }
            return criteriaBuilder.and(predicates.toArray(new jakarta.persistence.criteria.Predicate[0]));
        }), PersistenceMapper::toDomain);
    }

    @Override
    public com.github.wellch4n.oops.domain.application.Application saveAndFlush(com.github.wellch4n.oops.domain.application.Application application) {
        return PersistenceMapper.toDomain(applicationRepository.saveAndFlush(PersistenceMapper.toEntity(application)));
    }

    @Override
    @Transactional
    public com.github.wellch4n.oops.domain.application.Application saveAggregate(com.github.wellch4n.oops.domain.application.Application application) {
        com.github.wellch4n.oops.domain.application.Application saved = PersistenceMapper.toDomain(
                applicationRepository.save(PersistenceMapper.toEntity(application)));
        saveChildren(application);
        return findAggregate(saved.getNamespace(), saved.getName());
    }

    @Override
    @Transactional
    public void deleteAggregate(String namespace, String name) {
        environmentRepository.deleteByNamespaceAndApplicationName(namespace, name);
        buildConfigRepository.deleteByNamespaceAndApplicationName(namespace, name);
        runtimeSpecRepository.deleteByNamespaceAndApplicationName(namespace, name);
        serviceConfigRepository.deleteByNamespaceAndApplicationName(namespace, name);
        expertConfigRepository.deleteByNamespaceAndApplicationName(namespace, name);
        collaboratorRepository.deleteByNamespaceAndApplicationName(namespace, name);
        alertStateRepository.deleteByNamespaceAndApplicationName(namespace, name);
        applicationRepository.deleteByNamespaceAndName(namespace, name);
    }

    @Override
    @Transactional
    public void migrateNamespace(String fromNamespace, String toNamespace, String name) {
        buildConfigRepository.updateNamespace(fromNamespace, toNamespace, name);
        runtimeSpecRepository.updateNamespace(fromNamespace, toNamespace, name);
        serviceConfigRepository.updateNamespace(fromNamespace, toNamespace, name);
        expertConfigRepository.updateNamespace(fromNamespace, toNamespace, name);
        environmentRepository.updateNamespace(fromNamespace, toNamespace, name);
        collaboratorRepository.updateNamespace(fromNamespace, toNamespace, name);
        // Carried over so a migration does not strand the row and re-announce an already-firing alert under the new
        // namespace key.
        alertStateRepository.updateNamespace(fromNamespace, toNamespace, name);
        applicationRepository.updateNamespace(fromNamespace, toNamespace, name);
    }

    @Override
    public List<com.github.wellch4n.oops.domain.application.ApplicationBuildConfig> findBuildConfigs(String namespace, Collection<String> applicationNames) {
        return PersistenceMapper.convertList(
                buildConfigRepository.findByNamespaceAndApplicationNameIn(namespace, applicationNames),
                PersistenceMapper::toDomain);
    }

    @Override
    public List<com.github.wellch4n.oops.domain.application.ApplicationBuildConfig> findBuildConfigs(Collection<String> namespaces, Collection<String> applicationNames) {
        return PersistenceMapper.convertList(
                buildConfigRepository.findByNamespaceInAndApplicationNameIn(namespaces, applicationNames),
                PersistenceMapper::toDomain);
    }

    @Override
    public List<com.github.wellch4n.oops.domain.application.ApplicationServiceConfig> findServiceConfigsByHostLikeExcludingSelf(
            String hostPattern,
            String namespace,
            String applicationName
    ) {
        return PersistenceMapper.convertList(
                serviceConfigRepository.findByHostLikeExcludingSelf(hostPattern, namespace, applicationName),
                PersistenceMapper::toDomain);
    }

    @Override
    public List<com.github.wellch4n.oops.domain.application.ApplicationServiceConfig> findAllServiceConfigs() {
        return PersistenceMapper.convertList(serviceConfigRepository.findAll(), PersistenceMapper::toDomain);
    }

    @Override
    @Transactional
    public RuntimeSpecUpdateResult updateRuntimeSpecLocked(
            String namespace,
            String name,
            UnaryOperator<com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec> updater
    ) {
        if (applicationRepository.findByNamespaceAndName(namespace, name) == null) {
            return new RuntimeSpecUpdateResult(false, false, null);
        }
        com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec current =
                runtimeSpecRepository.findByNamespaceAndApplicationNameForUpdate(namespace, name)
                        .map(PersistenceMapper::toDomain)
                        .orElse(null);
        com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec next = updater.apply(current);
        if (next == null) {
            return new RuntimeSpecUpdateResult(true, false, current);
        }
        next.setNamespace(namespace);
        next.setApplicationName(name);
        com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec saved = PersistenceMapper.toDomain(
                runtimeSpecRepository.save(PersistenceMapper.toEntity(next)));
        return new RuntimeSpecUpdateResult(true, true, saved);
    }

    @Override
    @Transactional
    public ExpertConfigUpdateResult updateExpertConfigLocked(
            String namespace,
            String name,
            UnaryOperator<com.github.wellch4n.oops.domain.application.ApplicationExpertConfig> updater
    ) {
        if (applicationRepository.findByNamespaceAndName(namespace, name) == null) {
            return new ExpertConfigUpdateResult(false, false, null);
        }
        com.github.wellch4n.oops.domain.application.ApplicationExpertConfig current =
                expertConfigRepository.findByNamespaceAndApplicationNameForUpdate(namespace, name)
                        .map(PersistenceMapper::toDomain)
                        .orElse(null);
        com.github.wellch4n.oops.domain.application.ApplicationExpertConfig next = updater.apply(current);
        if (next == null) {
            return new ExpertConfigUpdateResult(true, false, current);
        }
        next.setNamespace(namespace);
        next.setApplicationName(name);
        com.github.wellch4n.oops.domain.application.ApplicationExpertConfig saved = PersistenceMapper.toDomain(
                expertConfigRepository.save(PersistenceMapper.toEntity(next)));
        return new ExpertConfigUpdateResult(true, true, saved);
    }

    private void hydrateAggregate(com.github.wellch4n.oops.domain.application.Application application) {
        String namespace = application.getNamespace();
        String name = application.getName();
        application.setBuildConfig(findBuildConfig(namespace, name).orElse(null));
        application.setRuntimeSpec(findRuntimeSpec(namespace, name).orElse(null));
        application.setServiceConfig(findServiceConfig(namespace, name).orElse(null));
        application.setExpertConfig(findExpertConfig(namespace, name).orElse(null));
        application.setEnvironments(findEnvironments(namespace, name));
        application.setCollaborators(findCollaborators(namespace, name));
    }

    private void saveChildren(com.github.wellch4n.oops.domain.application.Application application) {
        String namespace = application.getNamespace();
        String name = application.getName();
        if (application.getBuildConfig() != null) {
            application.getBuildConfig().setNamespace(namespace);
            application.getBuildConfig().setApplicationName(name);
            buildConfigRepository.save(PersistenceMapper.toEntity(application.getBuildConfig()));
        }
        if (application.getRuntimeSpec() != null) {
            application.getRuntimeSpec().setNamespace(namespace);
            application.getRuntimeSpec().setApplicationName(name);
            runtimeSpecRepository.save(PersistenceMapper.toEntity(application.getRuntimeSpec()));
        }
        if (application.getServiceConfig() != null) {
            application.getServiceConfig().setNamespace(namespace);
            application.getServiceConfig().setApplicationName(name);
            serviceConfigRepository.save(PersistenceMapper.toEntity(application.getServiceConfig()));
        }
        if (application.getExpertConfig() != null) {
            application.getExpertConfig().setNamespace(namespace);
            application.getExpertConfig().setApplicationName(name);
            expertConfigRepository.save(PersistenceMapper.toEntity(application.getExpertConfig()));
        }
        if (application.getEnvironments() != null) {
            environmentRepository.deleteByNamespaceAndApplicationName(namespace, name);
            application.getEnvironments().forEach(environment -> {
                environment.setNamespace(namespace);
                environment.setApplicationName(name);
            });
            environmentRepository.saveAll(PersistenceMapper.convertList(application.getEnvironments(), PersistenceMapper::toEntity));
        }
        if (application.getCollaborators() != null) {
            collaboratorRepository.deleteByNamespaceAndApplicationName(namespace, name);
            application.getCollaborators().forEach(collaborator -> {
                collaborator.setId(null);
                collaborator.setNamespace(namespace);
                collaborator.setApplicationName(name);
            });
            collaboratorRepository.saveAll(PersistenceMapper.convertList(application.getCollaborators(), PersistenceMapper::toEntity));
        }
    }

    private com.github.wellch4n.oops.domain.application.Application findByNamespaceAndName(String namespace, String name) {
        return PersistenceMapper.toDomain(applicationRepository.findByNamespaceAndName(namespace, name));
    }

    private Optional<com.github.wellch4n.oops.domain.application.ApplicationBuildConfig> findBuildConfig(String namespace, String applicationName) {
        return buildConfigRepository.findByNamespaceAndApplicationName(namespace, applicationName).map(PersistenceMapper::toDomain);
    }

    private Optional<com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec> findRuntimeSpec(String namespace, String applicationName) {
        return runtimeSpecRepository.findByNamespaceAndApplicationName(namespace, applicationName).map(PersistenceMapper::toDomain);
    }

    private List<com.github.wellch4n.oops.domain.application.ApplicationEnvironment> findEnvironments(String namespace, String applicationName) {
        return PersistenceMapper.convertList(
                environmentRepository.findByNamespaceAndApplicationName(namespace, applicationName),
                PersistenceMapper::toDomain);
    }

    private List<com.github.wellch4n.oops.domain.application.ApplicationCollaborator> findCollaborators(String namespace, String applicationName) {
        return PersistenceMapper.convertList(
                collaboratorRepository.findByNamespaceAndApplicationName(namespace, applicationName),
                PersistenceMapper::toDomain);
    }

    private Optional<com.github.wellch4n.oops.domain.application.ApplicationServiceConfig> findServiceConfig(String namespace, String applicationName) {
        return serviceConfigRepository.findByNamespaceAndApplicationName(namespace, applicationName).map(PersistenceMapper::toDomain);
    }

    private Optional<com.github.wellch4n.oops.domain.application.ApplicationExpertConfig> findExpertConfig(String namespace, String applicationName) {
        return expertConfigRepository.findByNamespaceAndApplicationName(namespace, applicationName).map(PersistenceMapper::toDomain);
    }
}
