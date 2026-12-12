package com.github.wellch4n.oops.infrastructure.persistence.jpa;

import jakarta.persistence.LockModeType;
import java.util.Optional;
import org.springframework.data.jpa.repository.Lock;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.CrudRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

@Repository
public interface ApplicationExpertConfigRepository extends CrudRepository<ApplicationExpertConfig, String> {
    Optional<ApplicationExpertConfig> findByNamespaceAndApplicationName(String namespace, String applicationName);

    @Lock(LockModeType.PESSIMISTIC_WRITE)
    @Query("select c from ApplicationExpertConfig c where c.namespace = :namespace and c.applicationName = :applicationName")
    Optional<ApplicationExpertConfig> findByNamespaceAndApplicationNameForUpdate(
            @Param("namespace") String namespace,
            @Param("applicationName") String applicationName);

    void deleteByNamespaceAndApplicationName(String namespace, String applicationName);

    @Modifying(flushAutomatically = true, clearAutomatically = true)
    @Query("update ApplicationExpertConfig c set c.namespace = :target where c.namespace = :source and c.applicationName = :applicationName")
    void updateNamespace(@Param("source") String source, @Param("target") String target, @Param("applicationName") String applicationName);
}
