package com.github.wellch4n.oops.application.dto;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;

import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import java.util.Arrays;
import org.junit.jupiter.api.Test;

class ApplicationConfigDtoTests {

    @Test
    void buildConfigToDomainSkipsNullEnvironmentConfigElements() {
        ApplicationConfigDto.BuildConfig dto = new ApplicationConfigDto.BuildConfig(
                null, null, "default", "demo", ApplicationSourceType.GIT,
                "git@host:repo.git", null, null, null,
                Arrays.asList(null, new ApplicationConfigDto.BuildEnvironmentConfig("dev", "make", null)));

        ApplicationBuildConfig domain = dto.toDomain();
        assertEquals(1, domain.getEnvironmentConfigs().size());
        assertEquals("dev", domain.getEnvironmentConfigs().getFirst().getEnvironment());
        assertEquals("make", domain.getEnvironmentConfigs().getFirst().getBuildCommand());
        assertNull(domain.getEnvironmentConfigs().getFirst().getBuildVariables());
    }

    @Test
    void buildConfigToDomainKeepsANullEnvironmentConfigList() {
        ApplicationConfigDto.BuildConfig dto = new ApplicationConfigDto.BuildConfig(
                null, null, "default", "demo", ApplicationSourceType.GIT,
                "git@host:repo.git", null, null, null, null);
        assertNull(dto.toDomain().getEnvironmentConfigs());
    }
}
