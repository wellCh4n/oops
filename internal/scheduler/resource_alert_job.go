package scheduler

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/k8smeta"
	"github.com/wellch4n/oops/internal/service"
)

const ResourceAlertLockName = "oops:job:resource-alert"

type ResourceAlertScanJob struct {
	apps       ApplicationStore
	envs       EnvironmentStore
	alertStore AlertStateStore
	probe      ResourceAlertProbe
	cfg        config.MetricsAlertConfig
	locks      NamedLockRegistry
	notifier   *service.Notifier

	inProgress atomic.Bool
}

func NewResourceAlertScanJob(
	apps ApplicationStore,
	envs EnvironmentStore,
	alertStore AlertStateStore,
	probe ResourceAlertProbe,
	cfg config.MetricsAlertConfig,
	locks NamedLockRegistry,
	notifier *service.Notifier,
) *ResourceAlertScanJob {
	return &ResourceAlertScanJob{
		apps:       apps,
		envs:       envs,
		alertStore: alertStore,
		probe:      probe,
		cfg:        cfg,
		locks:      locks,
		notifier:   notifier,
	}
}

func (j *ResourceAlertScanJob) Start(ctx context.Context) {
	if !j.cfg.Enabled {
		return
	}
	go runOnMinuteBoundary(ctx, func(tickCtx context.Context) {
		j.Scan(tickCtx)
	})
}

func (j *ResourceAlertScanJob) Scan(ctx context.Context) {
	if !j.cfg.Enabled {
		return
	}
	if !j.inProgress.CompareAndSwap(false, true) {
		return
	}
	defer j.inProgress.Store(false)

	if !j.locks.TryAcquire(ctx, ResourceAlertLockName) {
		return
	}

	type alertTarget struct {
		namespace        string
		appName          string
		ownerUserID      string
		env              *domain.Environment
		metric           domain.ResourceMetric
		threshold        int64
		thresholdPercent int
		sustainedMinutes int
		window           time.Duration
	}

	envs, err := j.envs.FindAll(ctx)
	if err != nil {
		slog.Error("Resource alert scan: failed to list environments", "error", err)
		return
	}
	var targets []alertTarget
	for _, env := range envs {
		apps, err := j.apps.FindByEnvironmentWithRuntimeSpec(ctx, env.Name)
		if err != nil {
			continue
		}
		for _, app := range apps {
			if app.RuntimeSpec == nil {
				continue
			}
			ec := app.RuntimeSpec.FindEnvironmentConfig(env.Name)
			if ec == nil {
				continue
			}
			if limit, ok := k8smeta.ToMillicores(ec.CPULimit); ok && limit > 0 {
				th := limit * int64(j.cfg.CPU.ThresholdPercent) / 100
				if th > 0 {
					mins := max(1, j.cfg.CPU.SustainedMinutes)
					targets = append(targets, alertTarget{
						namespace: app.Namespace, appName: app.Name, ownerUserID: app.Owner,
						env: env, metric: domain.ResourceMetricCPU,
						threshold: th, thresholdPercent: j.cfg.CPU.ThresholdPercent,
						sustainedMinutes: mins, window: time.Duration(mins) * time.Minute,
					})
				}
			}
			if limit, ok := k8smeta.ToMemoryBytes(ec.MemoryLimit); ok && limit > 0 {
				th := limit * int64(j.cfg.Memory.ThresholdPercent) / 100
				if th > 0 {
					mins := max(1, j.cfg.Memory.SustainedMinutes)
					targets = append(targets, alertTarget{
						namespace: app.Namespace, appName: app.Name, ownerUserID: app.Owner,
						env: env, metric: domain.ResourceMetricMemory,
						threshold: th, thresholdPercent: j.cfg.Memory.ThresholdPercent,
						sustainedMinutes: mins, window: time.Duration(mins) * time.Minute,
					})
				}
			}
		}
	}
	if len(targets) == 0 {
		return
	}

	type outcome struct {
		target            alertTarget
		firingPods        []string
		err               error
		monitoringMissing bool
	}
	outcomes := make([]outcome, len(targets))
	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Add(1)
		go func(idx int, t alertTarget) {
			defer wg.Done()
			pods, err := j.probe.PodsSustainedAbove(ctx, t.env, t.namespace, t.appName, t.metric, t.threshold, t.window)
			outcomes[idx] = outcome{
				target:            t,
				firingPods:        pods,
				err:               err,
				monitoringMissing: apperr.IsCode(err, apperr.CodeMonitoringNotAvailable),
			}
		}(i, target)
	}
	wg.Wait()

	existingStates, err := j.alertStore.FindAll(ctx)
	if err != nil {
		slog.Error("Resource alert scan: failed to load alert states", "error", err)
		return
	}
	stateByKey := make(map[string]*domain.ApplicationAlertState, len(existingStates))
	for _, st := range existingStates {
		stateByKey[alertStateKey(st.Namespace, st.ApplicationName, st.Environment, st.Metric)] = st
	}

	now := time.Now()
	repeatInterval := time.Duration(max(1, j.cfg.RepeatIntervalMinutes)) * time.Minute
	var changed []*domain.ApplicationAlertState
	var events []service.ApplicationAlertEvent

	warnedEnvs := make(map[string]struct{})
	for _, o := range outcomes {
		if o.err != nil {
			if !o.monitoringMissing {
				if _, seen := warnedEnvs[o.target.env.Name]; !seen {
					warnedEnvs[o.target.env.Name] = struct{}{}
					slog.Warn("Resource alert probe failed for environment", "env", o.target.env.Name, "error", o.err)
				}
			}
			continue
		}
		t := o.target
		key := alertStateKey(t.namespace, t.appName, t.env.Name, t.metric)
		st := stateByKey[key]
		firing := len(o.firingPods) > 0

		if firing && (st == nil || !st.Firing) {
			if st == nil {
				st = &domain.ApplicationAlertState{
					Namespace:       t.namespace,
					ApplicationName: t.appName,
					Environment:     t.env.Name,
					Metric:          t.metric,
				}
			}
			st.Firing = true
			st.FiringSince = &now
			st.LastNotifiedTime = &now
			changed = append(changed, st)
			events = append(events, service.ApplicationAlertEvent{
				Type: service.AlertFiring, Namespace: t.namespace, ApplicationName: t.appName,
				Environment: t.env.Name, Metric: t.metric, ThresholdPercent: t.thresholdPercent,
				SustainedMinutes: t.sustainedMinutes, OffendingPods: o.firingPods,
				OwnerUserID: t.ownerUserID, OccurredAt: now,
			})
		} else if firing && st != nil && st.Firing && (st.LastNotifiedTime == nil || now.Sub(*st.LastNotifiedTime) >= repeatInterval) {
			st.LastNotifiedTime = &now
			changed = append(changed, st)
			events = append(events, service.ApplicationAlertEvent{
				Type: service.AlertFiring, Namespace: t.namespace, ApplicationName: t.appName,
				Environment: t.env.Name, Metric: t.metric, ThresholdPercent: t.thresholdPercent,
				SustainedMinutes: t.sustainedMinutes, OffendingPods: o.firingPods,
				OwnerUserID: t.ownerUserID, OccurredAt: now,
			})
		} else if !firing && st != nil && st.Firing {
			st.Firing = false
			st.LastNotifiedTime = &now
			changed = append(changed, st)
			events = append(events, service.ApplicationAlertEvent{
				Type: service.AlertResolved, Namespace: t.namespace, ApplicationName: t.appName,
				Environment: t.env.Name, Metric: t.metric, ThresholdPercent: t.thresholdPercent,
				SustainedMinutes: t.sustainedMinutes, OffendingPods: nil,
				OwnerUserID: t.ownerUserID, OccurredAt: now,
			})
		}
	}

	if len(changed) > 0 {
		if err := j.alertStore.SaveAll(ctx, changed); err != nil {
			slog.Error("Resource alert scan: failed to persist alert state changes", "error", err)
			return
		}
	}
	for _, ev := range events {
		if ev.Type == service.AlertFiring {
			slog.Warn("Resource alert firing",
				"namespace", ev.Namespace,
				"app", ev.ApplicationName,
				"env", ev.Environment,
				"metric", ev.Metric,
				"thresholdPercent", ev.ThresholdPercent,
				"sustainedMinutes", ev.SustainedMinutes,
				"pods", ev.OffendingPods,
			)
		} else {
			slog.Info("Resource alert resolved",
				"namespace", ev.Namespace,
				"app", ev.ApplicationName,
				"env", ev.Environment,
				"metric", ev.Metric,
				"thresholdPercent", ev.ThresholdPercent,
			)
		}
		j.notifier.PublishApplicationAlert(ev)
	}
}

func alertStateKey(ns, app, env string, metric domain.ResourceMetric) string {
	return ns + "|" + app + "|" + env + "|" + string(metric)
}
