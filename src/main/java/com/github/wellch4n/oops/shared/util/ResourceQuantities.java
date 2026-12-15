package com.github.wellch4n.oops.shared.util;

import java.util.Map;
import java.util.Objects;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Parses Kubernetes resource quantity strings ({@code 500m}, {@code 2}, {@code 512Mi}, {@code 1Gi}) into plain
 * numbers.
 *
 * <p>Fabric8 has {@code Quantity} for this, but the application layer is not allowed to import Fabric8 — and the
 * alert evaluator needs to turn a configured limit into a comparable number before it can build a PromQL threshold.
 *
 * <p>Every method returns {@code null} rather than throwing when the input is blank or malformed. The only caller
 * treats "no usable limit" and "no limit configured" identically: both mean the application cannot be alerted on,
 * which is the agreed behaviour when an application has no resource limits set.
 */
public final class ResourceQuantities {

    private static final Pattern QUANTITY = Pattern.compile("^(\\d+(?:\\.\\d+)?(?:[eE][-+]?\\d+)?)\\s*([a-zA-Z]*)$");
    private static final Pattern PLAIN_NUMBER = Pattern.compile("^\\d+(?:\\.\\d+)?$");
    private static final double BYTES_PER_MIB = 1024d * 1024d;

    private static final Map<String, Double> MULTIPLIERS = Map.ofEntries(
            Map.entry("", 1d),
            Map.entry("m", 1e-3),
            Map.entry("k", 1e3),
            Map.entry("K", 1e3),
            Map.entry("M", 1e6),
            Map.entry("G", 1e9),
            Map.entry("T", 1e12),
            Map.entry("P", 1e15),
            Map.entry("E", 1e18),
            Map.entry("Ki", 1024d),
            Map.entry("Mi", 1024d * 1024),
            Map.entry("Gi", 1024d * 1024 * 1024),
            Map.entry("Ti", 1024d * 1024 * 1024 * 1024),
            Map.entry("Pi", 1024d * 1024 * 1024 * 1024 * 1024),
            Map.entry("Ei", 1024d * 1024 * 1024 * 1024 * 1024 * 1024));

    private ResourceQuantities() {
    }

    /** {@code 500m} → 500, {@code 2} → 2000. Null when unparseable. */
    public static Long toMillicores(String quantity) {
        Double cores = parse(quantity);
        return cores == null ? null : Math.round(cores * 1000d);
    }

    /** {@code 512Mi} → 536870912. Null when unparseable. */
    public static Long toBytes(String quantity) {
        Double bytes = parse(quantity);
        return bytes == null ? null : Math.round(bytes);
    }

    /**
     * Parses a memory quantity into bytes. Bare numbers ({@code 512}) are interpreted as MiB to match OOPS's stored
     * runtime-spec convention; suffixed quantities ({@code 1Gi}, {@code 512Mi}) use their explicit unit.
     */
    public static Long toMemoryBytes(String quantity) {
        String trimmed = trimToNull(quantity);
        if (trimmed == null) {
            return null;
        }
        String normalized = PLAIN_NUMBER.matcher(trimmed).matches() ? trimmed + "Mi" : trimmed;
        return toBytes(normalized);
    }

    /**
     * Parses a memory quantity into whole MiB. Bare numbers ({@code 512}) are interpreted as MiB to match OOPS's
     * stored runtime-spec convention; suffixed quantities ({@code 1Gi}, {@code 512Mi}) are converted to MiB.
     */
    public static Long toMemoryMib(String quantity) {
        String trimmed = trimToNull(quantity);
        if (trimmed == null) {
            return null;
        }
        String normalized = PLAIN_NUMBER.matcher(trimmed).matches() ? trimmed + "Mi" : trimmed;
        Long bytes = toBytes(normalized);
        if (bytes == null) {
            return null;
        }
        if (bytes <= 0L) {
            return 0L;
        }
        long mib = Math.round(bytes / BYTES_PER_MIB);
        return mib == 0L ? 1L : mib;
    }

    /** True when both CPU strings are unset or represent the same millicore value (e.g. {@code 500m} and {@code 0.5}). */
    public static boolean sameCpu(String left, String right) {
        String a = trimToNull(left);
        String b = trimToNull(right);
        if (Objects.equals(a, b)) {
            return true;
        }
        if (a == null || b == null) {
            return false;
        }
        Long aMillis = toMillicores(a);
        Long bMillis = toMillicores(b);
        return aMillis != null && aMillis.equals(bMillis);
    }

    /** True when both memory strings are unset or represent the same MiB value (e.g. {@code 1024} and {@code 1Gi}). */
    public static boolean sameMemoryMib(String left, String right) {
        String a = trimToNull(left);
        String b = trimToNull(right);
        if (Objects.equals(a, b)) {
            return true;
        }
        if (a == null || b == null) {
            return false;
        }
        Long aMib = toMemoryMib(a);
        Long bMib = toMemoryMib(b);
        return aMib != null && aMib.equals(bMib);
    }

    private static String trimToNull(String value) {
        if (value == null) {
            return null;
        }
        String trimmed = value.trim();
        return trimmed.isEmpty() ? null : trimmed;
    }

    private static Double parse(String quantity) {
        if (quantity == null || quantity.isBlank()) {
            return null;
        }
        Matcher matcher = QUANTITY.matcher(quantity.trim());
        if (!matcher.matches()) {
            return null;
        }
        Double multiplier = MULTIPLIERS.get(matcher.group(2));
        if (multiplier == null) {
            return null;
        }
        try {
            return Double.parseDouble(matcher.group(1)) * multiplier;
        } catch (NumberFormatException exception) {
            return null;
        }
    }
}
