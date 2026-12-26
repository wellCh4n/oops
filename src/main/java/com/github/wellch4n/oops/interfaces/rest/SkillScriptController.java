package com.github.wellch4n.oops.interfaces.rest;

import com.github.wellch4n.oops.infrastructure.config.AgentProperties;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.HexFormat;
import org.springframework.core.io.ClassPathResource;
import org.springframework.http.CacheControl;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** Serves the CLI bundled with this backend, behind the normal OpenAPI token authentication. */
@RestController
@RequestMapping("/openapi/skill/oops.py")
public class SkillScriptController {

    private static final String PROMPT_PLACEHOLDER = "SERVER_PROMPT = \"\"";

    private final byte[] source;
    private final String hash;

    public SkillScriptController(AgentProperties agentProperties) throws IOException, NoSuchAlgorithmException {
        byte[] rawSource;
        try (InputStream stream = new ClassPathResource("skill/oops.py").getInputStream()) {
            rawSource = stream.readAllBytes();
        }
        String prompt = agentProperties == null ? null : agentProperties.resolvedPrompt();
        if (prompt != null) {
            String script = new String(rawSource, StandardCharsets.UTF_8);
            script = script.replace(PROMPT_PLACEHOLDER, "SERVER_PROMPT = " + toPythonStringLiteral(prompt));
            source = script.getBytes(StandardCharsets.UTF_8);
        } else {
            source = rawSource;
        }
        hash = HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(source));
    }

    @GetMapping(value = "/hash", produces = "text/plain;charset=UTF-8")
    public ResponseEntity<String> hash() {
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).body(hash);
    }

    @GetMapping(produces = "text/plain;charset=UTF-8")
    public ResponseEntity<byte[]> source() {
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).body(source);
    }

    private static String toPythonStringLiteral(String value) {
        StringBuilder sb = new StringBuilder(value.length() + 16);
        sb.append('"');
        for (int i = 0; i < value.length(); i++) {
            char ch = value.charAt(i);
            switch (ch) {
                case '\\' -> sb.append("\\\\");
                case '"' -> sb.append("\\\"");
                case '\n' -> sb.append("\\n");
                case '\r' -> sb.append("\\r");
                case '\t' -> sb.append("\\t");
                default -> {
                    if (ch < 0x20) {
                        sb.append(String.format("\\u%04x", (int) ch));
                    } else {
                        sb.append(ch);
                    }
                }
            }
        }
        sb.append('"');
        return sb.toString();
    }
}
