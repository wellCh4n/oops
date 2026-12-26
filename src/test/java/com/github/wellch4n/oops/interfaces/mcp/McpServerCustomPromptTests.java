package com.github.wellch4n.oops.interfaces.mcp;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.github.wellch4n.oops.application.port.repository.UserRepository;
import com.github.wellch4n.oops.application.service.DomainService;
import com.github.wellch4n.oops.application.service.EnvironmentService;
import com.github.wellch4n.oops.application.service.NamespaceService;
import com.github.wellch4n.oops.domain.identity.User;
import com.github.wellch4n.oops.domain.shared.UserRole;
import com.github.wellch4n.oops.infrastructure.config.OpenApiAuthFilter;
import java.util.List;
import java.util.Optional;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.Mockito;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.context.WebApplicationContext;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

@SpringBootTest(
        classes = McpServerTests.TestConfiguration.class,
        properties = "oops.agent.prompt=Use China mirrors for apt and pip inside Dockerfiles."
)
class McpServerCustomPromptTests {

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

    private MockMvc mockMvc;

    @BeforeEach
    void setUp() {
        Mockito.reset(userRepository, namespaceService, environmentService, domainService);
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
    void injectsConfiguredPromptIntoInitializeInstructionsAndPlatformContext() throws Exception {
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
        assertThat(initResponse.path("result").path("instructions").asString())
                .contains("get_platform_context")
                .contains("Use China mirrors for apt and pip inside Dockerfiles.");

        when(namespaceService.getNamespaces()).thenReturn(List.of());
        when(environmentService.getEnvironments()).thenReturn(List.of());
        when(domainService.list()).thenReturn(List.of());

        JsonNode contextResponse = postRpc("""
                {"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_platform_context","arguments":{}}}
                """);
        assertThat(contextResponse.path("result").path("isError").asBoolean()).isFalse();
        JsonNode payload = objectMapper.readTree(
                contextResponse.path("result").path("content").get(0).path("text").asString());
        assertThat(payload.path("prompt").asString())
                .isEqualTo("Use China mirrors for apt and pip inside Dockerfiles.");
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
}
