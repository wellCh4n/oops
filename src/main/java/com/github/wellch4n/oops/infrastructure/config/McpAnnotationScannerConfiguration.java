package com.github.wellch4n.oops.infrastructure.config;

import java.lang.annotation.Annotation;
import java.util.Set;
import org.springaicommunity.mcp.annotation.McpComplete;
import org.springaicommunity.mcp.annotation.McpPrompt;
import org.springaicommunity.mcp.annotation.McpResource;
import org.springaicommunity.mcp.annotation.McpTool;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.McpServerAnnotationScannerAutoConfiguration.ServerAnnotatedMethodBeanPostProcessor;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.McpServerAnnotationScannerAutoConfiguration.ServerMcpAnnotatedBeans;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.McpServerAnnotationScannerProperties;
import org.springframework.beans.factory.config.BeanDefinition;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Role;

/**
 * Overrides Spring AI 1.1.x's {@code McpServerAnnotationScannerAutoConfiguration} scanner beans
 * to avoid eager instantiation warnings from {@code BeanPostProcessorChecker} on startup.
 *
 * <p>In Spring AI 1.1.x, {@code serverAnnotatedMethodBeanPostProcessor} injects both a non-static,
 * non-infrastructure {@code serverAnnotatedBeanRegistry} bean and an unused
 * {@link McpServerAnnotationScannerProperties} parameter. Creating that {@code BeanPostProcessor}
 * prematurely instantiates the auto-configuration class, the registry, the properties bean, and
 * {@code @ConfigurationPropertiesBinding} converters (such as Flyway's) before other
 * {@code BeanPostProcessor}s are registered. Declaring both beans as {@code static}
 * {@link BeanDefinition#ROLE_INFRASTRUCTURE} methods without the unused properties parameter
 * prevents that eager initialization while keeping annotation scanning identical.
 */
@Configuration(proxyBeanMethods = false)
@ConditionalOnProperty(
        prefix = McpServerAnnotationScannerProperties.CONFIG_PREFIX,
        name = "enabled",
        havingValue = "true",
        matchIfMissing = true
)
public class McpAnnotationScannerConfiguration {

    private static final Set<Class<? extends Annotation>> SERVER_MCP_ANNOTATIONS = Set.of(
            McpTool.class,
            McpResource.class,
            McpPrompt.class,
            McpComplete.class
    );

    @Bean
    @Role(BeanDefinition.ROLE_INFRASTRUCTURE)
    public static ServerMcpAnnotatedBeans serverAnnotatedBeanRegistry() {
        return new ServerMcpAnnotatedBeans();
    }

    @Bean
    @Role(BeanDefinition.ROLE_INFRASTRUCTURE)
    public static ServerAnnotatedMethodBeanPostProcessor serverAnnotatedMethodBeanPostProcessor(
            ServerMcpAnnotatedBeans serverAnnotatedBeanRegistry) {
        return new ServerAnnotatedMethodBeanPostProcessor(serverAnnotatedBeanRegistry, SERVER_MCP_ANNOTATIONS);
    }
}
