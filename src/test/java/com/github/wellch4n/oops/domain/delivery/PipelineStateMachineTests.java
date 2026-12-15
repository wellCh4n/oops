package com.github.wellch4n.oops.domain.delivery;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertThrows;

import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import com.github.wellch4n.oops.shared.exception.BizException;
import org.junit.jupiter.api.Test;

class PipelineStateMachineTests {

    private final PipelineStateMachine stateMachine = PipelineStateMachine.getInstance();

    @Test
    void allowsInitializedToDeployingForRollback() {
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.INITIALIZED, PipelineStatus.DEPLOYING));
    }

    @Test
    void allowsInitializedToBuildSucceededForManualImagePublish() {
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.INITIALIZED, PipelineStatus.BUILD_SUCCEEDED));
    }

    @Test
    void stillAllowsNormalBuildPath() {
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.INITIALIZED, PipelineStatus.RUNNING));
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.RUNNING, PipelineStatus.BUILD_SUCCEEDED));
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.BUILD_SUCCEEDED, PipelineStatus.DEPLOYING));
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.DEPLOYING, PipelineStatus.ROLLING_OUT));
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.ROLLING_OUT, PipelineStatus.SUCCEEDED));
    }

    @Test
    void allowsDeployingToRollingOutThenSucceeded() {
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.DEPLOYING, PipelineStatus.ROLLING_OUT));
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.ROLLING_OUT, PipelineStatus.SUCCEEDED));
    }

    @Test
    void rejectsDeployingToSucceededDirectly() {
        assertThrows(BizException.class, () -> stateMachine.ensureCanTransition(
                PipelineStatus.DEPLOYING, PipelineStatus.SUCCEEDED));
    }

    @Test
    void allowsRollingOutToError() {
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.ROLLING_OUT, PipelineStatus.ERROR));
    }

    @Test
    void rejectsUserStopWhileRollingOut() {
        Pipeline rollingOut = new Pipeline();
        rollingOut.setStatus(PipelineStatus.ROLLING_OUT);
        assertThrows(BizException.class, () -> stateMachine.ensureCanUserStop(rollingOut));
    }

    @Test
    void rejectsIllegalTransitionFromInitialized() {
        assertThrows(BizException.class, () -> stateMachine.ensureCanTransition(
                PipelineStatus.INITIALIZED, PipelineStatus.SUCCEEDED));
        assertThrows(BizException.class, () -> stateMachine.ensureCanTransition(
                PipelineStatus.INITIALIZED, PipelineStatus.ROLLING_OUT));
    }

    @Test
    void allowsCanaryPauseResumeEscapeStopAndAbortCompletion() {
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.ROLLING_OUT, PipelineStatus.PAUSED));
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.PAUSED, PipelineStatus.DEPLOYING));
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.DEPLOYING, PipelineStatus.PAUSED));
        assertDoesNotThrow(() -> stateMachine.ensureCanTransition(
                PipelineStatus.PAUSED, PipelineStatus.STOPPED));
        assertThrows(BizException.class, () -> stateMachine.ensureCanTransition(
                PipelineStatus.ROLLING_OUT, PipelineStatus.DEPLOYING));

        Pipeline paused = new Pipeline();
        paused.setStatus(PipelineStatus.PAUSED);
        paused.setRolloutState(new RolloutState(4, 1, "app-rev1", "img:v1"));
        assertDoesNotThrow(() -> stateMachine.ensureCanUserStop(paused));

        Pipeline initialCanaryDeploying = new Pipeline();
        initialCanaryDeploying.setStatus(PipelineStatus.DEPLOYING);
        initialCanaryDeploying.setRolloutStrategy(com.github.wellch4n.oops.domain.shared.RolloutStrategy.CANARY);
        assertThrows(BizException.class, () -> stateMachine.ensureCanUserStop(initialCanaryDeploying));

        Pipeline adjusting = new Pipeline();
        adjusting.setStatus(PipelineStatus.DEPLOYING);
        adjusting.setRolloutState(new RolloutState(4, 1, "app-rev1", "img:v1"));
        assertThrows(BizException.class, () -> stateMachine.ensureCanUserStop(adjusting));

        RolloutState aborting = new RolloutState(4, 0, "app-rev1", "img:v1");
        assertDoesNotThrow(() -> stateMachine.ensureCanCompleteAbort(PipelineStatus.ROLLING_OUT, aborting));
        RolloutState nonAborting = new RolloutState(4, 1, "app-rev1", "img:v1");
        assertThrows(BizException.class, () -> stateMachine.ensureCanCompleteAbort(PipelineStatus.ROLLING_OUT, nonAborting));
    }

    @Test
    void terminalStatesCannotTransition() {
        assertThrows(BizException.class, () -> stateMachine.ensureCanTransition(
                PipelineStatus.SUCCEEDED, PipelineStatus.DEPLOYING));
        assertThrows(BizException.class, () -> stateMachine.ensureCanTransition(
                PipelineStatus.ERROR, PipelineStatus.DEPLOYING));
        assertThrows(BizException.class, () -> stateMachine.ensureCanTransition(
                PipelineStatus.STOPPED, PipelineStatus.DEPLOYING));
    }
}
