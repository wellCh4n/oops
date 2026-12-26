package com.github.wellch4n.oops.infrastructure.config;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.Map;
import org.junit.jupiter.api.Test;
import org.springframework.boot.SpringApplication;
import org.springframework.core.env.MapPropertySource;
import org.springframework.core.env.StandardEnvironment;

class AgentPropertiesTests {

    @Test
    void appendsConfiguredPromptToDefaultMcpInstructionsUnlessExplicitlyOverridden() {
        McpDefaultsEnvironmentPostProcessor processor = new McpDefaultsEnvironmentPostProcessor();
        SpringApplication app = new SpringApplication();

        StandardEnvironment emptyEnv = new StandardEnvironment();
        processor.postProcessEnvironment(emptyEnv, app);
        assertThat(emptyEnv.getProperty("spring.ai.mcp.server.instructions"))
                .contains("get_platform_context")
                .doesNotContain("国内源");

        StandardEnvironment customEnv = new StandardEnvironment();
        customEnv.getPropertySources().addFirst(new MapPropertySource("test", Map.of(
                "oops.agent.prompt", "  国内环境，Dockerfile 请使用 pip/apt 国内源。  "
        )));
        processor.postProcessEnvironment(customEnv, app);
        assertThat(customEnv.getProperty("spring.ai.mcp.server.instructions"))
                .contains("get_platform_context")
                .endsWith("\n国内环境，Dockerfile 请使用 pip/apt 国内源。\n");

        StandardEnvironment overrideEnv = new StandardEnvironment();
        overrideEnv.getPropertySources().addFirst(new MapPropertySource("test", Map.of(
                "oops.agent.prompt", "should not override explicit instructions",
                "spring.ai.mcp.server.instructions", "operator custom instructions"
        )));
        processor.postProcessEnvironment(overrideEnv, app);
        assertThat(overrideEnv.getProperty("spring.ai.mcp.server.instructions"))
                .isEqualTo("operator custom instructions");
    }
}
