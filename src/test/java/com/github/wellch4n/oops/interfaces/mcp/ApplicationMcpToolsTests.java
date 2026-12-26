package com.github.wellch4n.oops.interfaces.mcp;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.dto.ApplicationConfigDto;
import com.github.wellch4n.oops.application.service.ApplicationService;
import com.github.wellch4n.oops.application.service.PipelineService;
import com.github.wellch4n.oops.domain.shared.BuildVariable;
import java.util.Arrays;
import java.util.List;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

class ApplicationMcpToolsTests {

    @Test
    void updateApplicationBuildSkipsNullEnvironmentConfigEntries() {
        ApplicationService applicationService = mock(ApplicationService.class);
        when(applicationService.updateApplicationBuildConfig(eq("default"), eq("demo"), any())).thenReturn(true);
        ApplicationMcpTools tools = new ApplicationMcpTools(applicationService, mock(PipelineService.class));

        tools.updateApplicationBuild(
                "default", "demo", "GIT", "git@host:repo.git", null, null, null, null, null,
                Arrays.asList(
                        null,
                        new ApplicationMcpTools.BuildEnvironmentInput(
                                "dev", "make", List.of(new BuildVariable("API_URL", "x")))));

        ArgumentCaptor<ApplicationConfigDto.BuildConfig> captor =
                ArgumentCaptor.forClass(ApplicationConfigDto.BuildConfig.class);
        verify(applicationService).updateApplicationBuildConfig(eq("default"), eq("demo"), captor.capture());
        assertEquals(1, captor.getValue().environmentConfigs().size());
        assertEquals("dev", captor.getValue().environmentConfigs().getFirst().environment());
        assertEquals(List.of(new BuildVariable("API_URL", "x")),
                captor.getValue().environmentConfigs().getFirst().buildVariables());
    }

    @Test
    void updateApplicationBuildPassesThroughOmittedAndEmptyBuildVariables() {
        ApplicationService applicationService = mock(ApplicationService.class);
        when(applicationService.updateApplicationBuildConfig(eq("default"), eq("demo"), any())).thenReturn(true);
        ApplicationMcpTools tools = new ApplicationMcpTools(applicationService, mock(PipelineService.class));

        tools.updateApplicationBuild(
                "default", "demo", "GIT", "git@host:repo.git", null, null, null, null, null,
                List.of(new ApplicationMcpTools.BuildEnvironmentInput("dev", "make", null)));
        tools.updateApplicationBuild(
                "default", "demo", "GIT", "git@host:repo.git", null, null, null, null, null,
                List.of(new ApplicationMcpTools.BuildEnvironmentInput("dev", "make", List.of())));

        ArgumentCaptor<ApplicationConfigDto.BuildConfig> captor =
                ArgumentCaptor.forClass(ApplicationConfigDto.BuildConfig.class);
        verify(applicationService, times(2))
                .updateApplicationBuildConfig(eq("default"), eq("demo"), captor.capture());
        assertNull(captor.getAllValues().get(0).environmentConfigs().getFirst().buildVariables());
        assertEquals(List.of(), captor.getAllValues().get(1).environmentConfigs().getFirst().buildVariables());
    }
}
