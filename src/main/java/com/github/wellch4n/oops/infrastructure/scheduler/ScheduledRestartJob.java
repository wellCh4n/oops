package com.github.wellch4n.oops.infrastructure.scheduler;

import com.github.wellch4n.oops.application.port.ApplicationRuntimeGateway;
import com.github.wellch4n.oops.application.port.repository.PipelineRepository;
import com.github.wellch4n.oops.application.service.EnvironmentService;
import com.github.wellch4n.oops.domain.delivery.DeploymentConcurrencyPolicy;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.infrastructure.persistence.jpa.ApplicationExpertConfig;
import com.github.wellch4n.oops.infrastructure.lock.NamedLockRegistry;
import com.github.wellch4n.oops.infrastructure.persistence.jpa.ApplicationExpertConfigRepository;
import com.github.wellch4n.oops.shared.util.CronSchedule;
import java.time.ZonedDateTime;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.stream.Collectors;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.lang3.StringUtils;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/**
 * Fires once per minute and rolling-restarts every application whose per-environment expert config has a
 * scheduled-restart cron that matches the current minute. Crons are evaluated in the server's default timezone.
 *
 * <p>The cheap cron matching runs inline; the blocking K8s rollout calls are fanned out across virtual threads so a
 * single slow or unreachable cluster cannot delay restarts for other applications (or push the whole scan past the
 * one-minute tick and cause occurrences to be skipped).
 *
 * <p>No last-run state is persisted: the minute-aligned tick matches each cron occurrence exactly once, and a
 * restart missed while every server is down is intentionally not backfilled. With several servers only the one
 * holding the {@value #LOCK_NAME} lock scans: it takes the lock on its first tick and keeps it, so the same server
 * leads until it goes away and another server's tick finds the lock free. Without that every server would fire
 * the same restart in the same minute.
 */
@Slf4j
@Component
public class ScheduledRestartJob {

    private record DueRestart(String namespace, String applicationName, Environment environment) {
    }

    private record RolloutLockKey(String namespace, String applicationName, String environment) {
    }

    static final String LOCK_NAME = "oops:job:scheduled-restart";

    private final AtomicBoolean scanInProgress = new AtomicBoolean(false);
    private final ApplicationExpertConfigRepository expertConfigRepository;
    private final EnvironmentService environmentService;
    private final ApplicationRuntimeGateway applicationRuntimeGateway;
    private final NamedLockRegistry lockRegistry;
    private final PipelineRepository pipelineRepository;
    private final DeploymentConcurrencyPolicy deploymentConcurrencyPolicy;

    public ScheduledRestartJob(ApplicationExpertConfigRepository expertConfigRepository,
                               EnvironmentService environmentService,
                               ApplicationRuntimeGateway applicationRuntimeGateway,
                               NamedLockRegistry lockRegistry,
                               PipelineRepository pipelineRepository,
                               DeploymentConcurrencyPolicy deploymentConcurrencyPolicy) {
        this.expertConfigRepository = expertConfigRepository;
        this.environmentService = environmentService;
        this.applicationRuntimeGateway = applicationRuntimeGateway;
        this.lockRegistry = lockRegistry;
        this.pipelineRepository = pipelineRepository;
        this.deploymentConcurrencyPolicy = deploymentConcurrencyPolicy;
    }

    @Scheduled(cron = "0 * * * * *")
    public void scanScheduledRestarts() {
        if (!scanInProgress.compareAndSet(false, true)) {
            return;
        }
        try {
            if (!lockRegistry.tryAcquire(LOCK_NAME)) {
                return;
            }
            ZonedDateTime now = ZonedDateTime.now();
            List<DueRestart> dueRestarts = collectDueRestarts(now);
            if (dueRestarts.isEmpty()) {
                return;
            }
            runRestarts(dueRestarts);
        } finally {
            scanInProgress.set(false);
        }
    }

    private List<DueRestart> collectDueRestarts(ZonedDateTime now) {
        // Resolve environments and active rollouts once here in the scan thread. The fan-out below must not touch
        // the database: an unbounded burst of due restarts (e.g. many apps sharing a "daily at 03:00" schedule)
        // would otherwise issue concurrent queries per virtual thread and exhaust the connection pool.
        Map<String, Environment> environmentsByName = environmentService.getEnvironments().stream()
                .collect(Collectors.toMap(
                        environment -> environment.getName(),
                        environment -> environment,
                        (first, second) -> first));
        Set<RolloutLockKey> lockedRollouts = pipelineRepository
                .findByStatusIn(deploymentConcurrencyPolicy.rolloutLockedStatuses()).stream()
                .map(pipeline -> new RolloutLockKey(
                        pipeline.getNamespace(), pipeline.getApplicationName(), pipeline.getEnvironment()))
                .collect(Collectors.toSet());
        List<DueRestart> dueRestarts = new ArrayList<>();
        for (ApplicationExpertConfig expertConfig : expertConfigRepository.findAll()) {
            List<ApplicationExpertConfig.EnvironmentConfig> environmentConfigs = expertConfig.getEnvironmentConfigs();
            if (environmentConfigs == null) {
                continue;
            }
            for (ApplicationExpertConfig.EnvironmentConfig environmentConfig : environmentConfigs) {
                if (!isDue(environmentConfig, now)) {
                    continue;
                }
                Environment environment = environmentsByName.get(environmentConfig.getEnvironment());
                if (environment == null) {
                    log.warn("Scheduled restart skipped, environment not found: {}",
                            environmentConfig.getEnvironment());
                    continue;
                }
                if (lockedRollouts.contains(new RolloutLockKey(
                        expertConfig.getNamespace(), expertConfig.getApplicationName(), environment.getName()))) {
                    log.info("Scheduled restart skipped for {}/{} on {} because a rollout is active",
                            expertConfig.getNamespace(), expertConfig.getApplicationName(), environment.getName());
                    continue;
                }
                dueRestarts.add(new DueRestart(
                        expertConfig.getNamespace(),
                        expertConfig.getApplicationName(),
                        environment));
            }
        }
        return dueRestarts;
    }

    private boolean isDue(ApplicationExpertConfig.EnvironmentConfig environmentConfig, ZonedDateTime now) {
        if (!environmentConfig.isScheduledRestartEnabled()
                || StringUtils.isBlank(environmentConfig.getScheduledRestartCron())) {
            return false;
        }
        String cron = environmentConfig.getScheduledRestartCron();
        return CronSchedule.isValid(cron) && CronSchedule.matchesMinute(cron, now);
    }

    private void runRestarts(List<DueRestart> dueRestarts) {
        try (ExecutorService executor = Executors.newVirtualThreadPerTaskExecutor()) {
            List<Future<?>> futures = new ArrayList<>(dueRestarts.size());
            for (DueRestart dueRestart : dueRestarts) {
                futures.add(executor.submit(() -> restart(dueRestart)));
            }
            for (Future<?> future : futures) {
                try {
                    future.get();
                } catch (Exception exception) {
                    log.error("Scheduled restart task failed: {}", exception.getMessage(), exception);
                }
            }
        }
    }

    private void restart(DueRestart dueRestart) {
        String environmentName = dueRestart.environment().getName();
        try {
            log.info("Scheduled restart firing for {}/{} on {}",
                    dueRestart.namespace(), dueRestart.applicationName(), environmentName);
            applicationRuntimeGateway.rolloutRestart(
                    dueRestart.environment(), dueRestart.namespace(), dueRestart.applicationName());
        } catch (Exception exception) {
            log.error("Scheduled restart failed for {}/{} on {}: {}",
                    dueRestart.namespace(), dueRestart.applicationName(), environmentName,
                    exception.getMessage(), exception);
        }
    }
}
