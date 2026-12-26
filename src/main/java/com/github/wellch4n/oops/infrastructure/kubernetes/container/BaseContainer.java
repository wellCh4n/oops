package com.github.wellch4n.oops.infrastructure.kubernetes.container;

import com.github.wellch4n.oops.domain.shared.BuildVariable;
import io.fabric8.kubernetes.api.model.Container;
import io.fabric8.kubernetes.api.model.EnvVar;
import io.fabric8.kubernetes.api.model.VolumeMount;
import java.util.ArrayList;
import java.util.List;
import org.apache.commons.lang3.StringUtils;

/**
 * @author wellCh4n
 * @date 2025/7/7
 */
public class BaseContainer extends Container {

    @SafeVarargs
    public final void addVolumeMounts(List<VolumeMount>... volumeMounts) {

        for (List<VolumeMount> mounts : volumeMounts) {
            for (VolumeMount mount : mounts) {
                this.getVolumeMounts().add(mount);
            }
        }
    }

    /**
     * Kubelet expands {@code $(VAR_NAME)} and unescapes {@code $$} to {@code $} in
     * {@code container.env} values and {@code container.command} args before {@code execve}.
     * Any run of two or more {@code $} characters, or any run of {@code $} immediately followed by
     * {@code (}, is doubled so the exact characters reach the process literally (a single {@code $}
     * not followed by {@code (} is already left untouched by kubelet).
     */
    public static String escapeKubernetesExpansion(String value) {
        String raw = StringUtils.defaultString(value);
        if (raw.indexOf('$') < 0) {
            return raw;
        }
        StringBuilder escaped = new StringBuilder(raw.length() + 8);
        int i = 0;
        while (i < raw.length()) {
            if (raw.charAt(i) != '$') {
                escaped.append(raw.charAt(i));
                i++;
                continue;
            }
            int runStart = i;
            while (i < raw.length() && raw.charAt(i) == '$') {
                i++;
            }
            int runLength = i - runStart;
            boolean followedByOpenParen = i < raw.length() && raw.charAt(i) == '(';
            int count = (runLength >= 2 || followedByOpenParen) ? runLength * 2 : runLength;
            for (int k = 0; k < count; k++) {
                escaped.append('$');
            }
        }
        return escaped.toString();
    }

    /**
     * Exposes the pipeline's build variables to this step as environment variables. They go in
     * front of the variables the step sets for itself: Kubernetes lets the last entry of a repeated
     * name win. Only the compile step calls this — fetch mounts SSH keys and publish is privileged
     * with registry credentials, so neither receives caller-supplied environment variables.
     */
    public final void addBuildVariables(List<BuildVariable> buildVariables) {
        if (buildVariables == null || buildVariables.isEmpty()) {
            return;
        }
        List<EnvVar> environmentVariables = new ArrayList<>();
        for (BuildVariable buildVariable : buildVariables) {
            if (buildVariable == null) {
                continue;
            }
            environmentVariables.add(new EnvVar(
                    buildVariable.name(), escapeKubernetesExpansion(buildVariable.value()), null));
        }
        if (this.getEnv() != null) {
            environmentVariables.addAll(this.getEnv());
        }
        this.setEnv(environmentVariables);
    }
}
