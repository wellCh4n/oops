package com.github.wellch4n.oops.interfaces.mcp;

import com.github.wellch4n.oops.application.dto.DomainDto;
import com.github.wellch4n.oops.application.dto.EnvironmentDto;
import com.github.wellch4n.oops.application.service.DomainService;
import com.github.wellch4n.oops.application.service.EnvironmentService;
import com.github.wellch4n.oops.application.service.NamespaceService;
import com.github.wellch4n.oops.domain.namespace.Namespace;
import java.util.List;
import org.springframework.ai.mcp.annotation.McpTool;
import org.springframework.stereotype.Component;

@Component
public class DiscoveryMcpTools {

    private final NamespaceService namespaceService;
    private final EnvironmentService environmentService;
    private final DomainService domainService;

    public DiscoveryMcpTools(NamespaceService namespaceService,
                             EnvironmentService environmentService,
                             DomainService domainService) {
        this.namespaceService = namespaceService;
        this.environmentService = environmentService;
        this.domainService = domainService;
    }

    public record PlatformContextResult(
            List<Namespace> namespaces,
            List<EnvironmentDto> environments,
            List<DomainDto> domains
    ) {
    }

    @McpTool(
            name = "get_platform_context",
            description = "List available OOPS namespaces, Kubernetes environments (credentials redacted), and managed "
                    + "domains with their bound environments. Call this first before creating or deploying applications.",
            annotations = @McpTool.McpAnnotations(
                    title = "Get Platform Context",
                    readOnlyHint = true,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public PlatformContextResult getPlatformContext() {
        List<Namespace> namespaces = namespaceService.getNamespaces();
        List<EnvironmentDto> environments = environmentService.getEnvironments().stream()
                .map(EnvironmentDto::fromRedacted)
                .toList();
        List<DomainDto> domains = domainService.list().stream()
                .map(DomainDto::from)
                .toList();
        return new PlatformContextResult(namespaces, environments, domains);
    }
}
