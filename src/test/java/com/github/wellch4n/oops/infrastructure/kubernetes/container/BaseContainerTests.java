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
