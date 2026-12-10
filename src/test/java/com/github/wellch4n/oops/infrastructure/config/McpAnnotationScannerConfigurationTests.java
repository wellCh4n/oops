package com.github.wellch4n.oops.infrastructure.config;

import static org.assertj.core.api.Assertions.assertThat;

import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.springaicommunity.mcp.annotation.McpTool;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.McpServerAnnotationScannerAutoConfiguration;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.McpServerAnnotationScannerAutoConfiguration.ServerAnnotatedMethodBeanPostProcessor;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.McpServerAnnotationScannerAutoConfiguration.ServerMcpAnnotatedBeans;
import org.springframework.beans.factory.config.BeanDefinition;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.autoconfigure.aop.AopAutoConfiguration;
import org.springframework.boot.autoconfigure.context.ConfigurationPropertiesAutoConfiguration;
import org.springframework.boot.context.properties.ConfigurationPropertiesBinding;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.convert.converter.Converter;

@ExtendWith(OutputCaptureExtension.class)
class McpAnnotationScannerConfigurationTests {

    private final ApplicationContextRunner contextRunner = new ApplicationContextRunner()
            .withUserConfiguration(McpAnnotationScannerConfiguration.class, SampleToolConfiguration.class)
            .withConfiguration(AutoConfigurations.of(
                    ConfigurationPropertiesAutoConfiguration.class,
                    AopAutoConfiguration.class,
                    McpServerAnnotationScannerAutoConfiguration.class
            ));

    @Test
    void scansMcpToolsWithoutBeanPostProcessorCheckerWarnings(CapturedOutput output) {
        contextRunner.run(context -> {
            assertThat(context).hasBean("samplePropertyConverter");
            assertThat(context).hasSingleBean(ServerMcpAnnotatedBeans.class);
            assertThat(context).hasSingleBean(ServerAnnotatedMethodBeanPostProcessor.class);
            assertThat(context.getBeanFactory().getBeanDefinition("serverAnnotatedBeanRegistry").getRole())
                    .isEqualTo(BeanDefinition.ROLE_INFRASTRUCTURE);
            assertThat(context.getBeanFactory().getBeanDefinition("serverAnnotatedMethodBeanPostProcessor").getRole())
                    .isEqualTo(BeanDefinition.ROLE_INFRASTRUCTURE);
            assertThat(context.getBean(ServerMcpAnnotatedBeans.class).getBeansByAnnotation(McpTool.class))
                    .hasSize(1)
                    .first()
                    .isInstanceOf(SampleTools.class);
            assertThat(output.getAll()).doesNotContain("BeanPostProcessorChecker");
        });
    }

    @Test
    void backsOffWhenAnnotationScannerIsDisabled() {
        contextRunner
                .withPropertyValues("spring.ai.mcp.server.annotation-scanner.enabled=false")
                .run(context -> {
                    assertThat(context).doesNotHaveBean(ServerMcpAnnotatedBeans.class);
                    assertThat(context).doesNotHaveBean(ServerAnnotatedMethodBeanPostProcessor.class);
                });
    }

    @Configuration(proxyBeanMethods = false)
    static class SampleToolConfiguration {

        @Bean
        SampleTools sampleTools() {
            return new SampleTools();
        }

        @Bean
        @ConfigurationPropertiesBinding
        Converter<String, SampleValue> samplePropertyConverter() {
            return SampleValue::new;
        }
    }

    record SampleValue(String value) {
    }

    static class SampleTools {

        @McpTool(name = "sample_tool", description = "Sample tool")
        public String sampleTool() {
            return "ok";
        }
    }
}
