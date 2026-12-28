package scheduler

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wellch4n/oops/internal/cronutil"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

const ScheduledRestartLockName = "oops:job:scheduled-restart"

type ScheduledRestartJob struct {
	apps      port.ApplicationRepository
	envs      port.EnvironmentRepository
	pipelines port.PipelineRepository
	runtimeGW port.ApplicationRuntimeGateway
	locks     port.NamedLockRegistry

	inProgress atomic.Bool
}

func NewScheduledRestartJob(
	apps port.ApplicationRepository,
	envs port.EnvironmentRepository,
	pipelines port.PipelineRepository,
	runtimeGW port.ApplicationRuntimeGateway,
	locks port.NamedLockRegistry,
) *ScheduledRestartJob {
	return &ScheduledRestartJob{
		apps:      apps,
		envs:      envs,
		pipelines: pipelines,
		runtimeGW: runtimeGW,
		locks:     locks,
	}
}

func (j *ScheduledRestartJob) Start(ctx context.Context) {
	go runOnMinuteBoundary(ctx, func(tickCtx context.Context) {
		j.Scan(tickCtx, time.Now())
	})
}

func (j *ScheduledRestartJob) Scan(ctx context.Context, now time.Time) {
	if !j.inProgress.CompareAndSwap(false, true) {
		return
	}
	defer j.inProgress.Store(false)

	if !j.locks.TryAcquire(ctx, ScheduledRestartLockName) {
		return
	}

	envs, err := j.envs.FindAll(ctx)
	if err != nil {
		slog.Error("Scheduled restart: failed to list environments", "error", err)
		return
	}
	envByName := make(map[string]*domain.Environment, len(envs))
	for _, e := range envs {
		envByName[e.Name] = e
	}

	lockedPipelines, err := j.pipelines.FindByStatusIn(ctx, domain.RolloutLockedStatuses())
	if err != nil {
		slog.Error("Scheduled restart: failed to check active rollouts", "error", err)
		return
	}
	type lockKey struct{ ns, app, env string }
	locked := make(map[lockKey]struct{}, len(lockedPipelines))
	for _, p := range lockedPipelines {
		locked[lockKey{ns: p.Namespace, app: p.ApplicationName, env: p.Environment}] = struct{}{}
	}

	configs, err := j.apps.FindAllExpertConfigs(ctx)
	if err != nil {
		slog.Error("Scheduled restart: failed to load expert configs", "error", err)
		return
	}

	type dueRestart struct {
		namespace string
		appName   string
		env       *domain.Environment
	}
	var due []dueRestart
	for _, cfg := range configs {
		for _, ec := range cfg.EnvironmentConfigs {
			if !ec.ScheduledRestartEnabled || strings.TrimSpace(ec.ScheduledRestartCron) == "" {
				continue
			}
			matched, err := cronutil.MatchesMinute(ec.ScheduledRestartCron, now)
			if err != nil || !matched {
				continue
			}
			env, ok := envByName[ec.Environment]
			if !ok {
				continue
			}
			if _, isLocked := locked[lockKey{ns: cfg.Namespace, app: cfg.ApplicationName, env: env.Name}]; isLocked {
				slog.Info("Scheduled restart skipped because rollout is active", "namespace", cfg.Namespace, "app", cfg.ApplicationName, "env", env.Name)
				continue
			}
			due = append(due, dueRestart{namespace: cfg.Namespace, appName: cfg.ApplicationName, env: env})
		}
	}

	var wg sync.WaitGroup
	for _, item := range due {
		wg.Add(1)
		go func(d dueRestart) {
			defer wg.Done()
			slog.Info("Scheduled restart firing", "namespace", d.namespace, "app", d.appName, "env", d.env.Name)
			if err := j.runtimeGW.RolloutRestart(ctx, d.env, d.namespace, d.appName); err != nil {
				slog.Error("Scheduled restart failed", "namespace", d.namespace, "app", d.appName, "env", d.env.Name, "error", err)
			}
		}(item)
	}
	wg.Wait()
}

func runOnMinuteBoundary(ctx context.Context, fn func(context.Context)) {
	for {
		now := time.Now()
		next := now.Truncate(time.Minute).Add(time.Minute)
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			fn(ctx)
		}
	}
}
