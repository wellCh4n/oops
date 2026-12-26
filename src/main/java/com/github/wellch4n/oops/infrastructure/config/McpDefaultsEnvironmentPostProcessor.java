package com.github.wellch4n.oops.infrastructure.config;

import java.util.Map;
import org.apache.commons.lang3.StringUtils;
import org.springframework.boot.EnvironmentPostProcessor;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.core.env.ConfigurableEnvironment;
import org.springframework.core.env.MapPropertySource;

/**
 * Registers safe lowest-precedence defaults for Spring AI's MCP server so existing external
 * {@code application.yml} files automatically boot in stateless mode under {@code /mcp}
 * (protected by {@link OpenApiAuthFilter}) rather than Spring AI's default unauthenticated
 * {@code /sse} transport. Operators can still override any key (for example
 * {@code spring.ai.mcp.server.enabled=false}) in their external config.
 */
public class McpDefaultsEnvironmentPostProcessor implements EnvironmentPostProcessor {

    private static final String PROPERTY_SOURCE_NAME = "oopsMcpDefaults";

    private static final String SERVER_INSTRUCTIONS = """
            OOPS is a Kubernetes PaaS. Follow these operational rules:
            1. Call get_platform_context first to discover valid namespaces, environments, and domains; never guess them.
            2. Confirm with the user before executing any write or deployment tool.
            3. New applications need build, environments, service, and runtime (with replicas >= 1) before deploying; \
            leaving runtime unset keeps replicas at 0.
            4. For ZIP deployments, package the source directory locally, call prepare_zip_upload, upload the archive \
            via HTTP PUT to uploadUrl (for example with curl), then call deploy_application with sourceType='ZIP' and \
            the returned objectKey.
            5. Application deletion is intentionally not exposed via MCP and must be performed in the OOPS UI.
            """;

    @Override
    public void postProcessEnvironment(ConfigurableEnvironment environment, SpringApplication application) {
        String customPrompt = Binder.get(environment)
                .bind(AgentProperties.PROP_PROMPT, String.class)
                .orElse(null);
        String instructions = buildServerInstructions(customPrompt);
        Map<String, Object> defaults = Map.of(
                "spring.ai.mcp.server.protocol", "STATELESS",
                "spring.ai.mcp.server.type", "SYNC",
                "spring.ai.mcp.server.name", "oops",
                "spring.ai.mcp.server.version", "1.0.0",
                "spring.ai.mcp.server.streamable-http.mcp-endpoint", "/mcp",
                "spring.ai.mcp.server.instructions", instructions
        );
        environment.getPropertySources().addLast(new MapPropertySource(PROPERTY_SOURCE_NAME, defaults));
    }

    static String buildServerInstructions(String customPrompt) {
        String trimmed = StringUtils.trimToNull(customPrompt);
        if (trimmed == null) {
            return SERVER_INSTRUCTIONS;
        }
        return SERVER_INSTRUCTIONS + "\n" + trimmed + "\n";
    }
}
