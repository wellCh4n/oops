package com.github.wellch4n.oops.interfaces.mcp;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import com.github.wellch4n.oops.application.dto.ApplicationConfigDto;
import com.github.wellch4n.oops.application.dto.DeployCommand;
import com.github.wellch4n.oops.application.dto.ObjectStorageUploadCommand;
import com.github.wellch4n.oops.application.dto.ObjectStorageUploadResult;
import com.github.wellch4n.oops.application.dto.ZipDeployStrategyParam;
import com.github.wellch4n.oops.application.port.ObjectStorage;
import com.github.wellch4n.oops.application.port.repository.UserRepository;
import com.github.wellch4n.oops.application.service.ApplicationService;
import com.github.wellch4n.oops.application.service.ConfigMapService;
import com.github.wellch4n.oops.application.service.DeploymentService;
import com.github.wellch4n.oops.application.service.DomainService;
import com.github.wellch4n.oops.application.service.EnvironmentService;
import com.github.wellch4n.oops.application.service.NamespaceService;
import com.github.wellch4n.oops.application.service.PipelineService;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.identity.User;
import com.github.wellch4n.oops.domain.namespace.Namespace;
import com.github.wellch4n.oops.domain.shared.DeployMode;
import com.github.wellch4n.oops.domain.shared.UserRole;
import com.github.wellch4n.oops.infrastructure.config.AgentProperties;
import com.github.wellch4n.oops.infrastructure.config.McpAnnotationScannerConfiguration;
import com.github.wellch4n.oops.infrastructure.config.OpenApiAuthFilter;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.mockito.Mockito;
import org.springframework.ai.mcp.server.common.autoconfigure.McpServerJsonMapperAutoConfiguration;
import org.springframework.ai.mcp.server.common.autoconfigure.McpServerStatelessAutoConfiguration;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.McpServerAnnotationScannerAutoConfiguration;
import org.springframework.ai.mcp.server.common.autoconfigure.annotations.StatelessServerSpecificationFactoryAutoConfiguration;
import org.springframework.ai.mcp.server.webmvc.autoconfigure.McpServerStatelessWebMvcAutoConfiguration;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.boot.http.converter.autoconfigure.HttpMessageConvertersAutoConfiguration;
import org.springframework.boot.jackson.autoconfigure.JacksonAutoConfiguration;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.autoconfigure.DispatcherServletAutoConfiguration;
import org.springframework.boot.webmvc.autoconfigure.WebMvcAutoConfiguration;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Import;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.context.WebApplicationContext;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;

@SpringBootTest(classes = McpServerTests.TestConfiguration.class)
class McpServerTests {

    private static final String MCP_PATH = "/mcp";
    private static final String AUTH_HEADER = "Authorization";
    private static final String VALID_TOKEN = "Bearer sk-oops-valid";
    private static final String STREAMABLE_ACCEPT = MediaType.APPLICATION_JSON_VALUE + ", " + MediaType.TEXT_EVENT_STREAM_VALUE;

    @Autowired
    private WebApplicationContext webApplicationContext;

    @Autowired
    private ObjectMapper objectMapper;

    @Autowired
    private UserRepository userRepository;

    @Autowired
    private NamespaceService namespaceService;

    @Autowired
    private EnvironmentService environmentService;

    @Autowired
    private DomainService domainService;

    @Autowired
    private ApplicationService applicationService;

    @Autowired
    private DeploymentService deploymentService;

    @Autowired
    private PipelineService pipelineService;

    @Autowired
    private ObjectStorage objectStorage;

    private MockMvc mockMvc;

    @BeforeEach
    void setUp() {
        Mockito.reset(
                userRepository, namespaceService, environmentService, domainService,
                applicationService, deploymentService, pipelineService, objectStorage
        );
        User operator = new User();
        operator.setId("user-1");
        operator.setUsername("operator");
        operator.setRole(UserRole.USER);
        operator.setEnabled(true);
        when(userRepository.findByAccessToken("sk-oops-valid")).thenReturn(Optional.of(operator));

        OpenApiAuthFilter authFilter = new OpenApiAuthFilter(userRepository, mock(RequestMappingHandlerMapping.class));
        mockMvc = MockMvcBuilders.webAppContextSetup(webApplicationContext)
                .addFilters(authFilter)
                .build();
    }

    @Test
    void enforcesOpenApiAuthAndStatelessMethodRules() throws Exception {
        User disabled = new User();
        disabled.setEnabled(false);
        when(userRepository.findByAccessToken("sk-oops-disabled")).thenReturn(Optional.of(disabled));

        mockMvc.perform(post(MCP_PATH)
                        .header(HttpHeaders.ACCEPT, STREAMABLE_ACCEPT)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{}"))
                .andExpect(status().isUnauthorized());

        mockMvc.perform(post(MCP_PATH)
                        .header(AUTH_HEADER, "Bearer sk-oops-disabled")
                        .header(HttpHeaders.ACCEPT, STREAMABLE_ACCEPT)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{}"))
                .andExpect(status().isUnauthorized());

        mockMvc.perform(get(MCP_PATH).header(AUTH_HEADER, VALID_TOKEN))
                .andExpect(status().isMethodNotAllowed());
    }

    @Test
    void initializesAndListsAnnotatedToolsWithoutDelete() throws Exception {
        JsonNode initResponse = postRpc("""
                {
                  "jsonrpc":"2.0",
                  "id":1,
                  "method":"initialize",
                  "params":{
                    "protocolVersion":"2025-03-26",
                    "capabilities":{},
                    "clientInfo":{"name":"test-client","version":"1.0.0"}
                  }
                }
                """);
        assertThat(initResponse.path("result").path("serverInfo").path("name").asString()).isEqualTo("oops");
        assertThat(initResponse.path("result").path("instructions").asString()).contains("prepare_zip_upload");

        JsonNode listResponse = postRpc("""
                {"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}
                """);
        List<String> toolNames = new ArrayList<>();
        for (JsonNode tool : listResponse.path("result").path("tools")) {
            toolNames.add(tool.path("name").asString());
        }
        assertThat(toolNames)
                .contains("get_platform_context", "list_applications", "get_application_overview",
                        "get_application_status", "get_pod_logs", "prepare_zip_upload", "deploy_application",
                        "list_pipelines", "get_pipeline", "deploy_pipeline", "rollback_pipeline", "stop_pipeline")
                .doesNotContain("delete_application");
    }

    @Test
    void getPlatformContextRedactsEnvironmentCredentials() throws Exception {
        Namespace namespace = new Namespace();
        namespace.setName("default");
        Environment environment = new Environment();
        environment.setName("dev");
        Environment.KubernetesApiServer apiServer = new Environment.KubernetesApiServer();
        apiServer.setUrl("https://k8s.local:6443");
        apiServer.setToken("super-secret-k8s-token");
        environment.setKubernetesApiServer(apiServer);

        when(namespaceService.getNamespaces()).thenReturn(List.of(namespace));
        when(environmentService.getEnvironments()).thenReturn(List.of(environment));
        when(domainService.list()).thenReturn(List.of());

        JsonNode response = postRpc("""
                {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_platform_context","arguments":{}}}
                """);
        assertThat(response.path("result").path("isError").asBoolean()).isFalse();
        String text = response.path("result").path("content").get(0).path("text").asString();
        assertThat(text).contains("default").contains("dev").doesNotContain("super-secret-k8s-token");
        assertThat(objectMapper.readTree(text).has("prompt")).isFalse();
    }

    @Test
    void prepareZipUploadAndDeployApplicationWorkWithAuthenticatedOperator() throws Exception {
        when(objectStorage.createUpload(eq("default"), eq("demo"), any(ObjectStorageUploadCommand.class)))
                .thenReturn(new ObjectStorageUploadResult(
                        "oops-package/default/demo/1-app.zip",
                        "https://s3.local/bucket/oops-package/default/demo/1-app.zip",
                        "https://s3.local/bucket/oops-package/default/demo/1-app.zip?sig=abc",
                        Map.of("Content-Type", "application/zip")
                ));

        JsonNode prepareResponse = postRpc("""
                {
                  "jsonrpc":"2.0",
                  "id":10,
                  "method":"tools/call",
                  "params":{
                    "name":"prepare_zip_upload",
                    "arguments":{"namespace":"default","applicationName":"demo","fileName":"app.zip","fileSize":1024}
                  }
                }
                """);
        JsonNode preparePayload = objectMapper.readTree(
                prepareResponse.path("result").path("content").get(0).path("text").asString());
        assertThat(preparePayload.path("objectKey").asString()).isEqualTo("oops-package/default/demo/1-app.zip");
        assertThat(preparePayload.path("curlTemplate").asString())
                .contains("curl -fsSL -X PUT")
                .contains("https://s3.local/bucket/oops-package/default/demo/1-app.zip?sig=abc");

        when(deploymentService.deployApplication(eq("default"), eq("demo"), any(DeployCommand.class), eq("user-1")))
                .thenReturn("pipe-123");

        JsonNode deployResponse = postRpc("""
                {
                  "jsonrpc":"2.0",
                  "id":11,
                  "method":"tools/call",
                  "params":{
                    "name":"deploy_application",
                    "arguments":{
                      "namespace":"default",
                      "applicationName":"demo",
                      "environment":"dev",
                      "sourceType":"ZIP",
                      "objectKey":"oops-package/default/demo/1-app.zip"
                    }
                  }
                }
                """);
        JsonNode deployPayload = objectMapper.readTree(
                deployResponse.path("result").path("content").get(0).path("text").asString());
        assertThat(deployPayload.path("pipelineId").asString()).isEqualTo("pipe-123");

        ArgumentCaptor<DeployCommand> commandCaptor = ArgumentCaptor.forClass(DeployCommand.class);
        verify(deploymentService).deployApplication(eq("default"), eq("demo"), commandCaptor.capture(), eq("user-1"));
        assertThat(commandCaptor.getValue().environment()).isEqualTo("dev");
        assertThat(commandCaptor.getValue().deployMode()).isEqualTo(DeployMode.IMMEDIATE);
        assertThat(commandCaptor.getValue().strategy())
                .isInstanceOf(ZipDeployStrategyParam.class)
                .extracting(strategy -> ((ZipDeployStrategyParam) strategy).objectKey())
                .isEqualTo("oops-package/default/demo/1-app.zip");
    }

    @Test
    void getPodLogsCapsLinesAndSurfacesBizExceptionsAsToolErrors() throws Exception {
        doAnswer(invocation -> {
            OutputStream output = invocation.getArgument(5);
            output.write("line1\nline2\nline3\nline4".getBytes(StandardCharsets.UTF_8));
            return null;
        }).when(applicationService).downloadPodLog(eq("default"), eq("demo-0"), eq("dev"), isNull(), isNull(), any());

        JsonNode logResponse = postRpc("""
                {
                  "jsonrpc":"2.0",
                  "id":30,
                  "method":"tools/call",
                  "params":{
                    "name":"get_pod_logs",
                    "arguments":{"namespace":"default","applicationName":"demo","environment":"dev","podName":"demo-0","maxLines":2}
                  }
                }
                """);
        JsonNode logPayload = objectMapper.readTree(
                logResponse.path("result").path("content").get(0).path("text").asString());
        assertThat(logPayload.path("logs").asString()).isEqualTo("line3\nline4");

        when(pipelineService.stopPipeline("default", "demo", "p1", "user-1"))
                .thenThrow(new BizException("Pipeline state changed concurrently"));
        JsonNode errorResponse = postRpc("""
                {
                  "jsonrpc":"2.0",
                  "id":31,
                  "method":"tools/call",
                  "params":{
                    "name":"stop_pipeline",
                    "arguments":{"namespace":"default","applicationName":"demo","pipelineId":"p1"}
                  }
                }
                """);
        assertThat(errorResponse.path("result").path("isError").asBoolean()).isTrue();
        assertThat(errorResponse.path("result").path("content").get(0).path("text").asString())
                .contains("Pipeline state changed concurrently");
    }

    @Test
    void updateApplicationBuildOmitsBuildVariablesToPreserveAndEmptyArrayToClear() throws Exception {
        when(applicationService.updateApplicationBuildConfig(eq("default"), eq("demo"), any()))
                .thenReturn(true);

        JsonNode omittedResponse = postRpc("""
                {
                  "jsonrpc":"2.0",
                  "id":40,
                  "method":"tools/call",
                  "params":{
                    "name":"update_application_build",
                    "arguments":{
                      "namespace":"default",
                      "applicationName":"demo",
                      "sourceType":"GIT",
                      "repository":"git@host:repo.git",
                      "environmentConfigs":[{"environment":"dev","buildCommand":"make"}]
                    }
                  }
                }
                """);
        assertThat(omittedResponse.path("result").path("isError").asBoolean()).isFalse();

        JsonNode clearedResponse = postRpc("""
                {
                  "jsonrpc":"2.0",
                  "id":41,
                  "method":"tools/call",
                  "params":{
                    "name":"update_application_build",
                    "arguments":{
                      "namespace":"default",
                      "applicationName":"demo",
                      "sourceType":"GIT",
                      "repository":"git@host:repo.git",
                      "environmentConfigs":[{"environment":"dev","buildCommand":"make","buildVariables":[]}]
                    }
                  }
                }
                """);
        assertThat(clearedResponse.path("result").path("isError").asBoolean()).isFalse();

        ArgumentCaptor<ApplicationConfigDto.BuildConfig> configCaptor =
                ArgumentCaptor.forClass(ApplicationConfigDto.BuildConfig.class);
        verify(applicationService, times(2))
                .updateApplicationBuildConfig(eq("default"), eq("demo"), configCaptor.capture());
        assertThat(configCaptor.getAllValues().get(0).environmentConfigs().getFirst().buildVariables()).isNull();
        assertThat(configCaptor.getAllValues().get(1).environmentConfigs().getFirst().buildVariables()).isEmpty();
    }

    private JsonNode postRpc(String body) throws Exception {
        String responseText = mockMvc.perform(post(MCP_PATH)
                        .header(AUTH_HEADER, VALID_TOKEN)
                        .header(HttpHeaders.ACCEPT, STREAMABLE_ACCEPT)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(body))
                .andExpect(status().isOk())
                .andReturn().getResponse().getContentAsString();
        return objectMapper.readTree(responseText);
    }

    @Configuration
    @EnableConfigurationProperties(AgentProperties.class)
    @ImportAutoConfiguration({
            DispatcherServletAutoConfiguration.class,
            WebMvcAutoConfiguration.class,
            HttpMessageConvertersAutoConfiguration.class,
            JacksonAutoConfiguration.class,
            McpServerJsonMapperAutoConfiguration.class,
            McpServerAnnotationScannerAutoConfiguration.class,
            StatelessServerSpecificationFactoryAutoConfiguration.class,
            McpServerStatelessAutoConfiguration.class,
            McpServerStatelessWebMvcAutoConfiguration.class
    })
    @Import({
            McpAnnotationScannerConfiguration.class,
            DiscoveryMcpTools.class,
            ApplicationMcpTools.class,
            ConfigMapMcpTools.class,
            DeploymentMcpTools.class,
            PipelineMcpTools.class
    })
    static class TestConfiguration {

        @Bean
        UserRepository userRepository() {
            return mock(UserRepository.class);
        }

        @Bean
        NamespaceService namespaceService() {
            return mock(NamespaceService.class);
        }

        @Bean
        EnvironmentService environmentService() {
            return mock(EnvironmentService.class);
        }

        @Bean
        DomainService domainService() {
            return mock(DomainService.class);
        }

        @Bean
        ApplicationService applicationService() {
            return mock(ApplicationService.class);
        }

        @Bean
        ConfigMapService configMapService() {
            return mock(ConfigMapService.class);
        }

        @Bean
        DeploymentService deploymentService() {
            return mock(DeploymentService.class);
        }

        @Bean
        PipelineService pipelineService() {
            return mock(PipelineService.class);
        }

        @Bean
        ObjectStorage objectStorage() {
            return mock(ObjectStorage.class);
        }
    }
}
