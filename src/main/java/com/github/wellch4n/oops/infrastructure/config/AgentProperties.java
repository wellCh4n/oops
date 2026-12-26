package com.github.wellch4n.oops.infrastructure.config;

import lombok.Data;
import org.apache.commons.lang3.StringUtils;
import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.context.annotation.Configuration;

/**
 * Optional free-form prompt injected directly into AI agent channels (MCP server instructions /
 * platform context and the Skill CLI script).
 */
@Data
@Configuration
@ConfigurationProperties(prefix = "oops.agent")
public class AgentProperties {

    public static final String PROP_PROMPT = "oops.agent.prompt";

    /** Optional extra instructions appended to agent prompts (blank by default). */
    private String prompt;

    public String resolvedPrompt() {
        return StringUtils.trimToNull(prompt);
    }
}
