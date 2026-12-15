package com.github.wellch4n.oops.infrastructure.persistence.jpa;

import jakarta.persistence.LockModeType;
import java.util.Collection;
import java.util.List;
import java.util.Optional;
import org.springframework.data.jpa.repository.Lock;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.CrudRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

@Repository
public interface ApplicationRuntimeSpecRepository extends CrudRepository<ApplicationRuntimeSpec, String> {
    Optional<ApplicationRuntimeSpec> findByNamespaceAndApplicationName(String namespace, String applicationName);

    List<ApplicationRuntimeSpec> findByNamespaceInAndApplicationNameIn(Collection<String> namespaces, Collection<String> applicationNames);

    @Lock(LockModeType.PESSIMISTIC_WRITE)
    @Query("select s from ApplicationRuntimeSpec s where s.namespace = :namespace and s.applicationName = :applicationName")
    Optional<ApplicationRuntimeSpec> findByNamespaceAndApplicationNameForUpdate(
            @Param("namespace") String namespace,
            @Param("applicationName") String applicationName);

    void deleteByNamespaceAndApplicationName(String namespace, String applicationName);

    @Modifying(flushAutomatically = true, clearAutomatically = true)
    @Query("update ApplicationRuntimeSpec s set s.namespace = :target where s.namespace = :source and s.applicationName = :applicationName")
    void updateNamespace(@Param("source") String source, @Param("target") String target, @Param("applicationName") String applicationName);
}
