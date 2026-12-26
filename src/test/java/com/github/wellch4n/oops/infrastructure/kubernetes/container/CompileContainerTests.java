package com.github.wellch4n.oops.infrastructure.kubernetes.container;

import static org.junit.jupiter.api.Assertions.assertEquals;

import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig;
import com.github.wellch4n.oops.domain.shared.BuildVariable;
import io.fabric8.kubernetes.api.model.EnvVar;
import java.util.List;
import org.junit.jupiter.api.Test;

class CompileContainerTests {

    @Test
    void compileReceivesBuildVariablesWithKubernetesExpansionEscaped() {
        Application application = new Application();
        application.setName("demo");
        ApplicationBuildConfig buildConfig = new ApplicationBuildConfig();
        buildConfig.setBuildImage("maven:3");

        CompileContainer container = new CompileContainer(application, buildConfig, "mvn -q package");
        container.addBuildVariables(List.of(
                new BuildVariable("API_URL", "https://api.test/$(PATH)"),
                new BuildVariable("NOTE", "line1\nline2")));

        assertEquals(List.of("API_URL", "NOTE"), container.getEnv().stream().map(EnvVar::getName).toList());
        assertEquals("https://api.test/$$(PATH)", container.getEnv().getFirst().getValue());
        assertEquals("line1\nline2", container.getEnv().get(1).getValue());
    }
}
