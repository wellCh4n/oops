package com.github.wellch4n.oops.domain.application;

import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.BuildVariable;
import com.github.wellch4n.oops.domain.shared.DockerFileType;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.regex.Pattern;

public class ApplicationBuildConfigPolicy {

    private static final Pattern BUILD_VARIABLE_NAME = Pattern.compile("[A-Za-z_][A-Za-z0-9_]*");

    /** Practical upper bound so one environment's variables stay well inside a MySQL TEXT column. */
    public static final int MAX_BUILD_VARIABLES_PER_ENVIRONMENT = 50;
    public static final int MAX_BUILD_VARIABLE_NAME_LENGTH = 128;
    public static final int MAX_BUILD_VARIABLE_VALUE_LENGTH = 4096;

    /**
     * Names the compile step and the image build must not take from a caller: process wiring
     * ({@code PATH}, {@code HOME}, {@code SHELL}, {@code ENV}, {@code BASH_ENV}, {@code IFS}) and
     * the publish step's registry credentials file. {@code HTTP_PROXY} and similar build args stay
     * allowed — they are ordinary Dockerfile {@code ARG}s, not reserved process state.
     */
    public static final Set<String> RESERVED_BUILD_VARIABLE_NAMES = Set.of(
            "PATH", "HOME", "SHELL", "ENV", "BASH_ENV", "IFS", "REGISTRY_AUTH_FILE");

    /**
     * Prefixes that collide with the dynamic linker, Git, and the containers/buildah storage stack.
     */
    public static final List<String> RESERVED_BUILD_VARIABLE_PREFIXES = List.of(
            "LD_", "GIT_", "CONTAINERS_", "BUILDAH_", "STORAGE_");

    private static final String FOR_ENVIRONMENT = "' for environment ";

    public ApplicationSourceType normalizeSourceType(ApplicationSourceType sourceType) {
        return sourceType != null ? sourceType : ApplicationSourceType.GIT;
    }

    /**
     * {@code repository} is the Git URL and {@code image} the image name; they are separate fields
     * so that switching an application between the two sources keeps both, and only the one the
     * chosen source uses is validated.
     */
    public void validate(ApplicationSourceType sourceType,
                         String repository,
                         String image,
                         DockerFileType dockerFileType,
                         String dockerFileContent) {
        ApplicationSourceType normalized = normalizeSourceType(sourceType);
        if (normalized == ApplicationSourceType.GIT && isBlank(repository)) {
            throw new BizException("Repository is required when source type is GIT");
        }
        if (normalized == ApplicationSourceType.IMAGE) {
            ensureImageWithoutTag(image);
        }
        if (normalized != ApplicationSourceType.IMAGE
                && dockerFileType == DockerFileType.USER && isBlank(dockerFileContent)) {
            throw new BizException("Dockerfile content is required when type is USER");
        }
    }

    public SourceConfig buildSourceConfig(ApplicationSourceType sourceType, String repository, String image) {
        return switch (normalizeSourceType(sourceType)) {
            case GIT -> new GitSourceConfig(repository);
            case ZIP -> new ZipSourceConfig();
            case IMAGE -> new ImageSourceConfig(image.trim());
        };
    }

    /**
     * Cleans one environment's build variables: names trimmed, a {@code null} value stored as empty.
     * The name grammar is the shell's, because the same name has to work as an environment variable
     * of the compile step and as a Dockerfile {@code ARG}; a duplicate is refused rather than
     * resolved, since which of the two values wins would otherwise depend on the consumer.
     */
    public List<BuildVariable> normalizeBuildVariables(String environment, List<BuildVariable> buildVariables) {
        if (buildVariables == null) {
            return null;
        }
        List<BuildVariable> normalized = new ArrayList<>();
        Set<String> names = new HashSet<>();
        for (BuildVariable buildVariable : buildVariables) {
            if (buildVariable == null) {
                continue;
            }
            String name = buildVariable.name() == null ? "" : buildVariable.name().trim();
            if (name.length() > MAX_BUILD_VARIABLE_NAME_LENGTH) {
                throw new BizException("Build variable name '" + name + FOR_ENVIRONMENT + environment
                        + " exceeds " + MAX_BUILD_VARIABLE_NAME_LENGTH + " characters");
            }
            if (!BUILD_VARIABLE_NAME.matcher(name).matches()) {
                throw new BizException("Invalid build variable name '" + name + FOR_ENVIRONMENT + environment
                        + ": use letters, digits and underscores, not starting with a digit");
            }
            if (isReservedBuildVariableName(name)) {
                throw new BizException("Reserved build variable name '" + name + FOR_ENVIRONMENT + environment);
            }
            if (!names.add(name)) {
                throw new BizException("Duplicate build variable '" + name + FOR_ENVIRONMENT + environment);
            }
            String value = buildVariable.value() == null ? "" : buildVariable.value();
            if (value.length() > MAX_BUILD_VARIABLE_VALUE_LENGTH) {
                throw new BizException("Build variable '" + name + FOR_ENVIRONMENT + environment
                        + " exceeds " + MAX_BUILD_VARIABLE_VALUE_LENGTH + " characters");
            }
            normalized.add(new BuildVariable(name, value));
        }
        if (normalized.size() > MAX_BUILD_VARIABLES_PER_ENVIRONMENT) {
            throw new BizException("Environment " + environment + " has more than "
                    + MAX_BUILD_VARIABLES_PER_ENVIRONMENT + " build variables");
        }
        return normalized;
    }

    static boolean isReservedBuildVariableName(String name) {
        if (RESERVED_BUILD_VARIABLE_NAMES.contains(name)) {
            return true;
        }
        for (String prefix : RESERVED_BUILD_VARIABLE_PREFIXES) {
            if (name.startsWith(prefix)) {
                return true;
            }
        }
        return false;
    }

    /**
     * The tag is a publish-time choice, so an image name that already carries one (or a digest) would
     * either be silently doubled or override what the operator picks. The check looks only past the
     * last {@code /} because a registry host may legitimately carry a port ({@code host:5000/app}).
     */
    private void ensureImageWithoutTag(String image) {
        if (isBlank(image)) {
            throw new BizException("Image is required when source type is IMAGE");
        }
        String trimmed = image.trim();
        if (trimmed.chars().anyMatch(Character::isWhitespace)) {
            throw new BizException("Image must not contain whitespace");
        }
        String lastSegment = trimmed.substring(trimmed.lastIndexOf('/') + 1);
        if (lastSegment.isEmpty()) {
            throw new BizException("Image must not end with '/'");
        }
        if (lastSegment.indexOf(':') >= 0 || lastSegment.indexOf('@') >= 0) {
            throw new BizException("Image must not include a tag or digest; the tag is chosen when publishing");
        }
    }

    private boolean isBlank(String value) {
        return value == null || value.isBlank();
    }
}
