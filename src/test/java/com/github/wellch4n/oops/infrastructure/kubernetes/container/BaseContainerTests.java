package com.github.wellch4n.oops.infrastructure.kubernetes.container;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.github.wellch4n.oops.domain.shared.BuildVariable;
import io.fabric8.kubernetes.api.model.EnvVar;
import java.util.List;
import org.junit.jupiter.api.Test;

class BaseContainerTests {

    @Test
    void addBuildVariablesEscapesKubernetesExpansionAndKeepsNewlines() {
        BaseContainer container = new BaseContainer();
        container.addBuildVariables(List.of(
                new BuildVariable("GREETING", "hello $(WHO)\nnext"),
                new BuildVariable("EMPTY", null)));

        assertEquals("hello $$(WHO)\nnext", envValue(container, "GREETING"));
        assertEquals("", envValue(container, "EMPTY"));
    }

    @Test
    void escapeKubernetesExpansionPreservesDoubleDollarAndPlainDollarLiterals() {
        assertEquals("$FOO", BaseContainer.escapeKubernetesExpansion("$FOO"));
        assertEquals("price$", BaseContainer.escapeKubernetesExpansion("price$"));
        assertEquals("$$(FOO)", BaseContainer.escapeKubernetesExpansion("$(FOO)"));
        assertEquals("$$$$(FOO)", BaseContainer.escapeKubernetesExpansion("$$(FOO)"));
        assertEquals("$$$$$$(FOO)", BaseContainer.escapeKubernetesExpansion("$$$(FOO)"));
        assertEquals("$$$$FOO", BaseContainer.escapeKubernetesExpansion("$$FOO"));
        assertEquals("a$$(B)c$$$$(D)e$f", BaseContainer.escapeKubernetesExpansion("a$(B)c$$(D)e$f"));

        // Round-trip against kubelet's expansion.Expand rules (`$$` -> `$`, `$(VAR)` -> expanded).
        for (String original : List.of("", "$FOO", "price$", "$(FOO)", "$$(FOO)", "$$$(FOO)", "$$FOO", "$$", "a$(B)c$$(D)e$f")) {
            assertEquals(original, simulateKubeletExpand(BaseContainer.escapeKubernetesExpansion(original)));
        }
    }

    private static String simulateKubeletExpand(String input) {
        StringBuilder out = new StringBuilder();
        for (int i = 0; i < input.length(); i++) {
            char c = input.charAt(i);
            if (c == '$' && i + 1 < input.length()) {
                char next = input.charAt(i + 1);
                if (next == '$') {
                    out.append('$');
                    i++;
                } else if (next == '(') {
                    int close = input.indexOf(')', i + 2);
                    if (close >= 0) {
                        out.append("<EXPANDED>");
                        i = close;
                    } else {
                        out.append('$');
                    }
                } else {
                    out.append('$');
                }
            } else {
                out.append(c);
            }
        }
        return out.toString();
    }

    @Test
    void addBuildVariablesIsANoOpWhenTheListIsMissingOrEmpty() {
        BaseContainer unset = new BaseContainer();
        unset.addBuildVariables(null);
        assertTrue(unset.getEnv() == null || unset.getEnv().isEmpty());

        BaseContainer empty = new BaseContainer();
        empty.addBuildVariables(List.of());
        assertTrue(empty.getEnv() == null || empty.getEnv().isEmpty());
    }

    @Test
    void addBuildVariablesToleratesANullExistingEnvList() {
        BaseContainer container = new BaseContainer();
        container.setEnv(null);
        container.addBuildVariables(List.of(new BuildVariable("API_URL", "https://api.test")));
        assertEquals(List.of("API_URL"), container.getEnv().stream().map(EnvVar::getName).toList());
    }

    @Test
    void addBuildVariablesPlacesCallerValuesBeforeTheStepsOwn() {
        BaseContainer container = new BaseContainer();
        container.setEnv(List.of(new EnvVar("STEP", "own", null)));
        container.addBuildVariables(List.of(new BuildVariable("HTTP_PROXY", "http://proxy:3128")));

        assertEquals(List.of("HTTP_PROXY", "STEP"), container.getEnv().stream().map(EnvVar::getName).toList());
    }

    private static String envValue(BaseContainer container, String name) {
        return container.getEnv().stream()
                .filter(env -> name.equals(env.getName()))
                .map(EnvVar::getValue)
                .findFirst()
                .orElseThrow();
    }
}
