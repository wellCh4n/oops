package com.github.wellch4n.oops.infrastructure.persistence.jpa;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertInstanceOf;
import static org.junit.jupiter.api.Assertions.assertNull;

import com.github.wellch4n.oops.domain.application.GitSourceConfig;
import com.github.wellch4n.oops.domain.application.ImageSourceConfig;
import com.github.wellch4n.oops.domain.application.ZipSourceConfig;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.DomainCertMode;
import com.github.wellch4n.oops.infrastructure.persistence.jpa.converter.SourceConfigConverter;
import java.time.LocalDateTime;
import org.junit.jupiter.api.Test;

class PersistenceMapperTests {

    @Test
    void mapsGitSourceConfigBetweenDomainAndEntity() {
        com.github.wellch4n.oops.domain.application.ApplicationBuildConfig domain =
                new com.github.wellch4n.oops.domain.application.ApplicationBuildConfig();
        domain.setSourceType(ApplicationSourceType.GIT);
        domain.setSourceConfig(new GitSourceConfig("https://example.com/repo.git"));

        ApplicationBuildConfig entity = PersistenceMapper.toEntity(domain);
        var roundTrip = PersistenceMapper.toDomain(entity);

        assertInstanceOf(GitSourceConfig.class, entity.getSourceConfig());
        assertEquals("https://example.com/repo.git", roundTrip.repository());
    }

    @Test
    void mapsEmptyZipSourceConfigBetweenDomainAndEntity() {
        com.github.wellch4n.oops.domain.application.ApplicationBuildConfig domain =
                new com.github.wellch4n.oops.domain.application.ApplicationBuildConfig();
        domain.setSourceType(ApplicationSourceType.ZIP);
        domain.setSourceConfig(new ZipSourceConfig());

        ApplicationBuildConfig entity = PersistenceMapper.toEntity(domain);
        var roundTrip = PersistenceMapper.toDomain(entity);

        assertInstanceOf(ZipSourceConfig.class, roundTrip.getSourceConfig());
        assertNull(roundTrip.repository());
    }

    @Test
    void mapsImageSourceConfigBetweenDomainAndEntity() {
        com.github.wellch4n.oops.domain.application.ApplicationBuildConfig domain =
                new com.github.wellch4n.oops.domain.application.ApplicationBuildConfig();
        domain.setSourceType(ApplicationSourceType.IMAGE);
        domain.setSourceConfig(new ImageSourceConfig("nginx"));

        ApplicationBuildConfig entity = PersistenceMapper.toEntity(domain);
        var roundTrip = PersistenceMapper.toDomain(entity);

        assertInstanceOf(ImageSourceConfig.class, entity.getSourceConfig());
        assertEquals(ApplicationSourceType.IMAGE, roundTrip.getSourceType());
        assertEquals("nginx", roundTrip.image());
    }

    @Test
    void sourceConfigConverterRoundTripsBothVariants() {
        SourceConfigConverter converter = new SourceConfigConverter();

        String imageJson = converter.convertToDatabaseColumn(new ImageSourceConfig("nginx"));
        assertEquals("{\"type\":\"IMAGE\",\"image\":\"nginx\"}", imageJson);
        assertEquals("nginx", ((ImageSourceConfig) converter.convertToEntityAttribute(imageJson)).image());

        String gitJson = converter.convertToDatabaseColumn(new GitSourceConfig("git@example.com:repo.git"));
        assertInstanceOf(GitSourceConfig.class, converter.convertToEntityAttribute(gitJson));
        assertEquals("git@example.com:repo.git",
                ((GitSourceConfig) converter.convertToEntityAttribute(gitJson)).repository());

        String zipJson = converter.convertToDatabaseColumn(new ZipSourceConfig());
        assertEquals("{\"type\":\"ZIP\"}", zipJson);
        assertInstanceOf(ZipSourceConfig.class, converter.convertToEntityAttribute(zipJson));
    }

    @Test
    void mapsDomainCertificateSecretsBetweenEntityAndDomain() {
        Domain entity = new Domain();
        entity.setId("domain-1");
        entity.setCreatedTime(LocalDateTime.now());
        entity.setHost("example.com");
        entity.setHttps(true);
        entity.setCertMode(DomainCertMode.UPLOADED);
        entity.setCertPem("-----BEGIN CERTIFICATE-----\ncert\n-----END CERTIFICATE-----");
        entity.setKeyPem("-----BEGIN PRIVATE KEY-----\nkey\n-----END PRIVATE KEY-----");
        entity.setCertSubject("CN=example.com");

        var domain = PersistenceMapper.toDomain(entity);
        Domain mappedEntity = PersistenceMapper.toEntity(domain);

        assertEquals(entity.getCertPem(), domain.getCertPem());
        assertEquals(entity.getKeyPem(), domain.getKeyPem());
        assertEquals(entity.getCertPem(), mappedEntity.getCertPem());
        assertEquals(entity.getKeyPem(), mappedEntity.getKeyPem());
    }

    @Test
    void mapsPipelineFinishedTimeBetweenEntityAndDomain() {
        LocalDateTime created = LocalDateTime.of(2026, 12, 10, 18, 0, 0);
        LocalDateTime finished = LocalDateTime.of(2026, 12, 10, 18, 2, 30);

        Pipeline entity = new Pipeline();
        entity.setId("pipe-1");
        entity.setCreatedTime(created);
        entity.setFinishedTime(finished);

        var domain = PersistenceMapper.toDomain(entity);
        Pipeline mappedEntity = PersistenceMapper.toEntity(domain);

        assertEquals(finished, domain.getFinishedTime());
        assertEquals(finished, mappedEntity.getFinishedTime());
    }
}
