package com.github.wellch4n.oops.infrastructure.config;

import java.lang.annotation.Annotation;
import java.util.Set;
import org.springframework.ai.mcp.annotation.McpComplete;
import org.springframework.ai.mcp.annotation.McpPrompt;
import org.springframework.ai.mcp.annotation.McpResource;
import org.springframework.ai.mcp.annotation.McpTool;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.McpServerAnnotationScannerAutoConfiguration.ServerMcpAnnotatedBeans;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.McpServerAnnotationScannerProperties;
import org.springframework.beans.factory.config.BeanDefinition;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Role;

/**
 * Overrides Spring AI's {@code McpServerAnnotationScannerAutoConfiguration#serverAnnotatedBeanRegistry}
 * bean as a {@code static} {@link BeanDefinition#ROLE_INFRASTRUCTURE} factory method.
 *
 * <p>In Spring AI 2.1.x, {@link ServerMcpAnnotatedBeans} is a {@code BeanFactoryPostProcessor},
 * yet the auto-configuration declares {@code serverAnnotatedBeanRegistry()} as a non-static
 * {@code @Bean} method without infrastructure role. Declaring it {@code static} and
 * {@link BeanDefinition#ROLE_INFRASTRUCTURE} avoids eager instantiation of the configuration class
 * and prevents startup {@code BeanPostProcessorChecker} warnings while keeping annotation scanning
 * identical.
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
        return new ServerMcpAnnotatedBeans(SERVER_MCP_ANNOTATIONS);
    }
}
