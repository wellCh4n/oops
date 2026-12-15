package com.github.wellch4n.oops.application.port.repository;

import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig;
import com.github.wellch4n.oops.domain.application.ApplicationExpertConfig;
import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.application.ApplicationServiceConfig;
import java.util.Collection;
import java.util.List;
import java.util.function.UnaryOperator;

public interface ApplicationRepository {
    Application findAggregate(String namespace, String name);

    /**
     * Loads applications bound to {@code environment}, each hydrated with its {@link ApplicationRuntimeSpec}.
     */
    List<Application> findByEnvironmentWithRuntimeSpec(String environment);

    PageResult<Application> findPageByNamespaceAndKeywordOrderedByOwner(
            String namespace,
            String keyword,
            String currentUserId,
            String ownerId,
            int page,
            int size);

    List<Application> findByNameContainingIgnoreCase(String keyword);

    /**
     * The applications whose namespace is in {@code namespaces} and whose name is in {@code names}
     * — a superset of the requested pairs, cheap enough for the few distinct applications a page of
     * pipelines spans. Callers key the result by namespace and name.
     */
    List<Application> findByNamespaceInAndNameIn(Collection<String> namespaces, Collection<String> names);

    List<Application> query(String namespace, String name);

    Application saveAndFlush(Application application);

    Application saveAggregate(Application application);

    void deleteAggregate(String namespace, String name);

    /**
     * Moves the application and all of its child configuration rows from {@code fromNamespace}
     * to {@code toNamespace}, keeping the application name unchanged.
     */
    void migrateNamespace(String fromNamespace, String toNamespace, String name);

    List<ApplicationBuildConfig> findBuildConfigs(String namespace, Collection<String> applicationNames);

    List<ApplicationBuildConfig> findBuildConfigs(Collection<String> namespaces, Collection<String> applicationNames);

    List<ApplicationServiceConfig> findServiceConfigsByHostLikeExcludingSelf(
            String hostPattern,
            String namespace,
            String applicationName);

    List<ApplicationServiceConfig> findAllServiceConfigs();

    record RuntimeSpecUpdateResult(
            boolean applicationFound,
            boolean updated,
            ApplicationRuntimeSpec runtimeSpec
    ) {
    }

    /**
     * Loads and locks the application's runtime spec row ({@code PESSIMISTIC_WRITE}) inside a transaction, applies
     * {@code updater} to the locked spec (or {@code null} when no row exists yet), and persists the returned spec when
     * non-null. Returning {@code null} from {@code updater} skips writing so no-op updates leave {@code updated_at}
     * untouched.
     */
    RuntimeSpecUpdateResult updateRuntimeSpecLocked(
            String namespace,
            String name,
            UnaryOperator<ApplicationRuntimeSpec> updater);

    record ExpertConfigUpdateResult(
            boolean applicationFound,
            boolean updated,
            ApplicationExpertConfig expertConfig
    ) {
    }

    /**
     * Loads and locks the application's expert config row ({@code PESSIMISTIC_WRITE}) inside a transaction, applies
     * {@code updater} to the locked config (or {@code null} when no row exists yet), and persists the returned config
     * when non-null. Returning {@code null} from {@code updater} skips writing so no-op updates leave
     * {@code updated_at} untouched.
     */
    ExpertConfigUpdateResult updateExpertConfigLocked(
            String namespace,
            String name,
            UnaryOperator<ApplicationExpertConfig> updater);
}
