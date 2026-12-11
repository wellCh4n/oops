package com.github.wellch4n.oops.interfaces.mcp;

import com.github.wellch4n.oops.application.dto.ConfigMapItem;
import com.github.wellch4n.oops.application.dto.UpdateConfigMapCommand;
import com.github.wellch4n.oops.application.service.ConfigMapService;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.util.List;
import java.util.Map;
import org.springframework.ai.mcp.annotation.McpTool;
import org.springframework.ai.mcp.annotation.McpToolParam;
import org.springframework.stereotype.Component;

@Component
public class ConfigMapMcpTools {

    private static final String FIELD_NAMESPACE = "namespace";
    private static final String FIELD_APPLICATION_NAME = "applicationName";
    private static final String FIELD_ENVIRONMENT = "environment";

    private final ConfigMapService configMapService;

    public ConfigMapMcpTools(ConfigMapService configMapService) {
        this.configMapService = configMapService;
    }

    public record ConfigItemInput(
            String key,
            String value,
            Boolean secret,
            String mountPath,
            String group,
            String comment
    ) {
    }

    @McpTool(
            name = "get_application_config_items",
            description = "Read ConfigMap and Secret environment variables and mounted config files for an application "
                    + "in an environment.",
            annotations = @McpTool.McpAnnotations(
                    title = "Get Application Config Items",
                    readOnlyHint = true,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public List<ConfigMapItem> getApplicationConfigItems(
            @McpToolParam(description = "Application namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Target environment name") String environment
    ) {
        return configMapService.getConfigMaps(
                McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE),
                McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME),
                McpToolContext.requireNonBlank(environment, FIELD_ENVIRONMENT)
        );
    }

    @McpTool(
            name = "update_application_config_items",
            description = "Replace all ConfigMap/Secret environment variables and mounted files for an application in an "
                    + "environment. Always call get_application_config_items first and include existing entries to keep.",
            annotations = @McpTool.McpAnnotations(
                    title = "Update Application Config Items",
                    readOnlyHint = false,
                    destructiveHint = false,
                    idempotentHint = true,
                    openWorldHint = false
            )
    )
    public Map<String, Object> updateApplicationConfigItems(
            @McpToolParam(description = "Target namespace") String namespace,
            @McpToolParam(description = "Application name") String applicationName,
            @McpToolParam(description = "Target environment name") String environment,
            @McpToolParam(description = "Full list of config items") List<ConfigItemInput> items
    ) {
        String validNamespace = McpToolContext.requireNonBlank(namespace, FIELD_NAMESPACE);
        String validAppName = McpToolContext.requireNonBlank(applicationName, FIELD_APPLICATION_NAME);
        String validEnv = McpToolContext.requireNonBlank(environment, FIELD_ENVIRONMENT);
        if (items == null) {
            throw new BizException("Missing required parameter: items");
        }
        List<UpdateConfigMapCommand> commands = items.stream().map(item -> {
            UpdateConfigMapCommand command = new UpdateConfigMapCommand();
            command.setKey(McpToolContext.requireNonBlank(item.key(), "items[].key"));
            command.setValue(item.value() != null ? item.value() : "");
            command.setSecret(Boolean.TRUE.equals(item.secret()));
            command.setMountPath(item.mountPath());
            command.setGroup(item.group());
            command.setComment(item.comment());
            return command;
        }).toList();
        boolean updated = configMapService.updateConfigMap(validNamespace, validAppName, validEnv, commands);
        return Map.of("updated", updated, "count", commands.size());
    }
}
