package com.github.wellch4n.oops.interfaces.rest;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.request;

import com.github.wellch4n.oops.application.port.EventStreamSink;
import com.github.wellch4n.oops.application.service.ApplicationService;
import com.github.wellch4n.oops.application.service.GitBranchService;
import com.github.wellch4n.oops.application.service.NamespaceMigrationService;
import com.github.wellch4n.oops.application.service.PipelineService;
import com.github.wellch4n.oops.application.service.PodMetricHistoryService;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;

/**
 * Verifies the pod status watch endpoint uses the shared {@code SseEventStream} transport: emits
 * {@code status} SSE frames and closes its upstream handle when the stream finishes.
 */
class ApplicationStatusSseTests {

    private static final String WATCH_URL = "/api/namespaces/team/applications/shop/status/watch";

    private ApplicationService applicationService;
    private MockMvc mockMvc;

    @BeforeEach
    void setUp() {
        applicationService = mock(ApplicationService.class);
        ApplicationController controller = new ApplicationController(
                applicationService,
                mock(PipelineService.class),
                mock(NamespaceMigrationService.class),
                mock(PodMetricHistoryService.class),
                mock(GitBranchService.class)
        );
        mockMvc = MockMvcBuilders.standaloneSetup(controller).build();
    }

    @Test
    void statusWatchEmitsNamedStatusEventAndClosesUpstreamWhenFinished() throws Exception {
        AutoCloseable upstream = mock(AutoCloseable.class);
        when(applicationService.watchApplicationStatus(eq("team"), eq("shop"), eq("prod"), any())).thenAnswer(invocation -> {
            EventStreamSink sink = invocation.getArgument(3);
            sink.send("status", null, "[{\"name\":\"shop-0\",\"status\":\"Running\"}]");
            sink.close();
            return upstream;
        });

        MvcResult result = mockMvc.perform(get(WATCH_URL).param("environment", "prod"))
                .andExpect(request().asyncStarted())
                .andReturn();

        assertThat(result.getResponse().getContentType()).startsWith("text/event-stream");
        String body = result.getResponse().getContentAsString();
        assertThat(body).contains("event:status\ndata: [{\"name\":\"shop-0\",\"status\":\"Running\"}]\n\n");
        verify(upstream).close();
    }
}
