package com.github.wellch4n.oops.interfaces.mcp;

import com.github.wellch4n.oops.interfaces.dto.AuthUserPrincipal;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.io.ByteArrayOutputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.util.Arrays;
import java.util.Locale;
import org.apache.commons.lang3.StringUtils;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.context.SecurityContextHolder;

/**
 * Shared helpers for {@code @McpTool} components: authenticated operator resolution, basic
 * argument normalization, and bounded pod-log capture.
 */
final class McpToolContext {

    private McpToolContext() {
    }

    static String currentUserId() {
        Authentication authentication = SecurityContextHolder.getContext().getAuthentication();
        if (authentication != null && authentication.getPrincipal() instanceof AuthUserPrincipal principal) {
            return principal.userId();
        }
        throw new BizException("Unauthenticated MCP request");
    }

    static String requireNonBlank(String value, String fieldName) {
        if (StringUtils.isBlank(value)) {
            throw new BizException("Missing required parameter: " + fieldName);
        }
        return value.trim();
    }

    static int clamp(Integer value, int defaultValue, int min, int max) {
        if (value == null) {
            return defaultValue;
        }
        return Math.max(min, Math.min(value, max));
    }

    static <E extends Enum<E>> E parseEnum(String raw, Class<E> enumType, String fieldName) {
        if (StringUtils.isBlank(raw)) {
            return null;
        }
        try {
            return Enum.valueOf(enumType, raw.trim().toUpperCase(Locale.ROOT));
        } catch (IllegalArgumentException exception) {
            throw new BizException("Invalid value for " + fieldName + ": " + raw);
        }
    }

    static Instant parseInstant(String raw, String fieldName) {
        if (StringUtils.isBlank(raw)) {
            return null;
        }
        try {
            return Instant.parse(raw.trim());
        } catch (DateTimeParseException exception) {
            throw new BizException("Parameter must be an RFC3339 timestamp: " + fieldName);
        }
    }

    static TailLogCapture tailCapture(int maxBytes) {
        return new TailLogCapture(maxBytes);
    }

    /**
     * Retains only the trailing {@code maxBytes} written to it so large pod logs cannot exhaust
     * server memory or LLM context.
     */
    static final class TailLogCapture extends OutputStream {

        private final byte[] ringBuffer;
        private int writePosition;
        private long totalBytes;

        TailLogCapture(int maxBytes) {
            this.ringBuffer = new byte[Math.max(1024, maxBytes)];
        }

        @Override
        public void write(int singleByte) {
            ringBuffer[writePosition] = (byte) singleByte;
            writePosition = (writePosition + 1) % ringBuffer.length;
            totalBytes++;
        }

        @Override
        public void write(byte[] source, int offset, int length) {
            if (length <= 0) {
                return;
            }
            int remaining = length;
            int cursor = offset;
            if (remaining >= ringBuffer.length) {
                cursor += remaining - ringBuffer.length;
                remaining = ringBuffer.length;
                System.arraycopy(source, cursor, ringBuffer, 0, remaining);
                writePosition = 0;
                totalBytes += length;
                return;
            }
            int firstChunk = Math.min(remaining, ringBuffer.length - writePosition);
            System.arraycopy(source, cursor, ringBuffer, writePosition, firstChunk);
            int secondChunk = remaining - firstChunk;
            if (secondChunk > 0) {
                System.arraycopy(source, cursor + firstChunk, ringBuffer, 0, secondChunk);
            }
            writePosition = (writePosition + remaining) % ringBuffer.length;
            totalBytes += length;
        }

        boolean isTruncated() {
            return totalBytes > ringBuffer.length;
        }

        long totalBytes() {
            return totalBytes;
        }

        String tailText(int maxLines) {
            byte[] captured = snapshotBytes();
            String text = new String(captured, StandardCharsets.UTF_8);
            if (isTruncated()) {
                int firstNewline = text.indexOf('\n');
                if (firstNewline >= 0 && firstNewline + 1 < text.length()) {
                    text = text.substring(firstNewline + 1);
                }
            }
            if (maxLines <= 0 || text.isEmpty()) {
                return text;
            }
            String[] lines = text.split("\n", -1);
            if (lines.length <= maxLines) {
                return text;
            }
            return String.join("\n", Arrays.copyOfRange(lines, lines.length - maxLines, lines.length));
        }

        private byte[] snapshotBytes() {
            if (totalBytes == 0) {
                return new byte[0];
            }
            if (totalBytes <= ringBuffer.length) {
                return Arrays.copyOf(ringBuffer, (int) totalBytes);
            }
            ByteArrayOutputStream ordered = new ByteArrayOutputStream(ringBuffer.length);
            ordered.write(ringBuffer, writePosition, ringBuffer.length - writePosition);
            ordered.write(ringBuffer, 0, writePosition);
            return ordered.toByteArray();
        }
    }
}
