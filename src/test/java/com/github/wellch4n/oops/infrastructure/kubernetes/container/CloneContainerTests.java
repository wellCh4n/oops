package com.github.wellch4n.oops.infrastructure.kubernetes.container;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;

import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.infrastructure.kubernetes.container.clone.GitCloneParam;
import io.fabric8.kubernetes.api.model.EnvVar;
import java.util.List;
import org.junit.jupiter.api.Test;

class CloneContainerTests {

    @Test
    void cloneKeepsOnlyItsOwnGitSshCommand() {
        Application application = new Application();
        application.setName("demo");
        CloneContainer container = new CloneContainer(
                application, new GitCloneParam("img", "https://host/repo.git", "main", true));

        assertEquals(List.of("GIT_SSH_COMMAND"), container.getEnv().stream().map(EnvVar::getName).toList());
        assertFalse(container.getEnv().stream().anyMatch(env -> "API_URL".equals(env.getName())));
        assertFalse(container.getEnv().stream().anyMatch(env -> "HTTP_PROXY".equals(env.getName())));
    }
}
