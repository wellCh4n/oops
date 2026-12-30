package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

const (
	PipelineLockPrefix = "oops:pipeline:"
	RolloutTimeout     = 5 * time.Minute
	DeployTimeout      = 10 * time.Minute
)

var scanActiveStatuses = []domain.PipelineStatus{
	domain.PipelineStatusRunning,
	domain.PipelineStatusDeploying,
	domain.PipelineStatusRollingOut,
}

type workloadTarget struct {
	env       string
	namespace string
	appName   string
}

type PipelineScanJob struct {
	apps         ApplicationStore
	pipelines    PipelineStore
	envs         EnvironmentStore
	jobGW        PipelineJobGateway
	runtimeGW    RuntimeGateway
	deployRunner *service.ArtifactDeployRunner
	locks        NamedLockRegistry
	notifier     *service.Notifier

	buildScanning   atomic.Bool
	fullBuildPend   atomic.Bool
	rolloutScanning atomic.Bool
	fullRolloutPend atomic.Bool
	shuttingDown    atomic.Bool

	mu              sync.Mutex
	pendingBuildIDs map[string]struct{}
	pendingTargets  map[workloadTarget]struct{}
	deployingSince  map[string]time.Time
}

func NewPipelineScanJob(
	apps ApplicationStore,
	pipelines PipelineStore,
	envs EnvironmentStore,
	jobGW PipelineJobGateway,
	runtimeGW RuntimeGateway,
	deployRunner *service.ArtifactDeployRunner,
	locks NamedLockRegistry,
	notifier *service.Notifier,
) *PipelineScanJob {
	return &PipelineScanJob{
		apps:            apps,
		pipelines:       pipelines,
		envs:            envs,
		jobGW:           jobGW,
		runtimeGW:       runtimeGW,
		deployRunner:    deployRunner,
		locks:           locks,
		notifier:        notifier,
		pendingBuildIDs: make(map[string]struct{}),
		pendingTargets:  make(map[workloadTarget]struct{}),
		deployingSince:  make(map[string]time.Time),
	}
}

// Start runs the periodic build and rollout scan loops until ctx is cancelled.
func (j *PipelineScanJob) Start(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				j.shuttingDown.Store(true)
				return
			case <-ticker.C:
				j.ScanPipelineJobs(ctx)
				j.ScanRollingOutPipelines(ctx)
			}
		}
	}()
}

func (j *PipelineScanJob) OnBuildJobEvent(pipelineID string) {
	if j.shuttingDown.Load() {
		return
	}
	if strings.TrimSpace(pipelineID) != "" {
		j.mu.Lock()
		j.pendingBuildIDs[pipelineID] = struct{}{}
		j.mu.Unlock()
	} else {
		j.fullBuildPend.Store(true)
	}
	if !j.buildScanning.Load() {
		go j.drainBuildScans(context.Background())
	}
}

func (j *PipelineScanJob) OnWorkloadEvent(env, namespace, appName string) {
	if j.shuttingDown.Load() {
		return
	}
	if strings.TrimSpace(env) != "" && strings.TrimSpace(namespace) != "" && strings.TrimSpace(appName) != "" {
		j.mu.Lock()
		j.pendingTargets[workloadTarget{env: env, namespace: namespace, appName: appName}] = struct{}{}
		j.mu.Unlock()
	} else {
		j.fullRolloutPend.Store(true)
	}
	if !j.rolloutScanning.Load() {
		go j.drainRolloutScans(context.Background())
	}
}

func (j *PipelineScanJob) ScanPipelineJobs(ctx context.Context) {
	j.fullBuildPend.Store(true)
	j.drainBuildScans(ctx)
}

func (j *PipelineScanJob) ScanRollingOutPipelines(ctx context.Context) {
	j.fullRolloutPend.Store(true)
	j.drainRolloutScans(ctx)
}

func (j *PipelineScanJob) drainBuildScans(ctx context.Context) {
	if !j.buildScanning.CompareAndSwap(false, true) {
		return
	}
	defer func() {
		j.buildScanning.Store(false)
		if !j.shuttingDown.Load() && j.hasPendingBuildWork() {
			go j.drainBuildScans(context.Background())
		}
	}()
	for !j.shuttingDown.Load() && j.hasPendingBuildWork() {
		full := j.fullBuildPend.Swap(false)
		ids := j.drainBuildIDs()
		if full {
			j.runPipelineJobScan(ctx, nil)
		} else if len(ids) > 0 {
			j.runPipelineJobScan(ctx, ids)
		}
	}
}

func (j *PipelineScanJob) drainRolloutScans(ctx context.Context) {
	if !j.rolloutScanning.CompareAndSwap(false, true) {
		return
	}
	defer func() {
		j.rolloutScanning.Store(false)
		if !j.shuttingDown.Load() && j.hasPendingRolloutWork() {
			go j.drainRolloutScans(context.Background())
		}
	}()
	for !j.shuttingDown.Load() && j.hasPendingRolloutWork() {
		full := j.fullRolloutPend.Swap(false)
		targets := j.drainRolloutTargets()
		if full {
			j.runRollingOutScan(ctx, nil)
		} else if len(targets) > 0 {
			j.runRollingOutScan(ctx, targets)
		}
	}
}

func (j *PipelineScanJob) hasPendingBuildWork() bool {
	if j.fullBuildPend.Load() {
		return true
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.pendingBuildIDs) > 0
}

func (j *PipelineScanJob) hasPendingRolloutWork() bool {
	if j.fullRolloutPend.Load() {
		return true
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.pendingTargets) > 0
}

func (j *PipelineScanJob) drainBuildIDs() map[string]struct{} {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.pendingBuildIDs) == 0 {
		return nil
	}
	out := j.pendingBuildIDs
	j.pendingBuildIDs = make(map[string]struct{})
	return out
}

func (j *PipelineScanJob) drainRolloutTargets() map[workloadTarget]struct{} {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.pendingTargets) == 0 {
		return nil
	}
	out := j.pendingTargets
	j.pendingTargets = make(map[workloadTarget]struct{})
	return out
}

func (j *PipelineScanJob) runPipelineJobScan(ctx context.Context, targetIDs map[string]struct{}) {
	running, err := j.pipelines.FindAllByStatus(ctx, domain.PipelineStatusRunning)
	if err != nil {
		slog.Error("Failed to list running pipelines", "error", err)
		return
	}
	byEnv := make(map[string][]*domain.Pipeline)
	for _, p := range running {
		if targetIDs != nil {
			if _, ok := targetIDs[p.ID]; !ok {
				continue
			}
		}
		if domain.IsTerminalPipelineStatus(p.Status) {
			continue
		}
		if !j.claim(ctx, p) {
			continue
		}
		byEnv[p.Environment] = append(byEnv[p.Environment], p)
	}

	for envName, list := range byEnv {
		env, err := j.envs.FindByName(ctx, envName)
		if err != nil {
			slog.Warn("Cannot read environment during build scan, retrying next scan", "env", envName, "error", err)
			continue
		}
		if env == nil {
			failErr := fmt.Errorf("Environment not found: %s", envName)
			for _, p := range list {
				j.failPipeline(ctx, p, failErr)
			}
			continue
		}
		ids := make([]string, 0, len(list))
		for _, p := range list {
			ids = append(ids, p.ID)
		}
		statuses, err := j.jobGW.GetStatuses(ctx, env, ids)
		if err != nil {
			slog.Warn("Cannot read build status in environment, retrying next scan", "env", envName, "error", err)
			continue
		}

		for _, p := range list {
			j.processBuildPipeline(ctx, p, statuses)
		}
	}
}

func (j *PipelineScanJob) processBuildPipeline(ctx context.Context, p *domain.Pipeline, statuses map[string]domain.PipelineJobStatus) {
	defer j.releaseWhenFinished(ctx, p)

	status, exists := statuses[p.ID]
	if !exists {
		slog.Warn("Build job of pipeline no longer exists in cluster",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
		)
		j.failBuild(ctx, p, "构建任务已不存在，无法继续。")
		return
	}
	switch status {
	case domain.PipelineJobStatusSucceeded:
		if p.DeployMode == domain.DeployModeManual {
			updated, err := j.pipelines.UpdateStatusIfMatch(ctx, p.ID, domain.PipelineStatusRunning, domain.PipelineStatusBuildSucceeded, nil)
			if err != nil {
				j.failPipeline(ctx, p, err)
				return
			}
			if updated > 0 {
				_ = p.TransitionTo(domain.PipelineStatusBuildSucceeded)
				slog.Info("Pipeline build succeeded, awaiting manual deploy",
					"pipelineId", p.ID,
					"namespace", p.Namespace,
					"app", p.ApplicationName,
					"env", p.Environment,
					"artifact", p.Artifact,
				)
				j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifyBuildSucceeded, "镜像构建完成，等待手动发布。"))
			}
			return
		}
		slog.Info("Pipeline build succeeded, starting automatic deploy",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
			"artifact", p.Artifact,
		)
		app, err := j.apps.FindAggregate(ctx, p.Namespace, p.ApplicationName)
		if err != nil || app == nil {
			j.failPipeline(ctx, p, fmt.Errorf("Application not found: %s/%s", p.Namespace, p.ApplicationName))
			return
		}
		if err := j.deployRunner.Run(ctx, p, app, domain.PipelineStatusRunning, service.DeployMessages{
			Deploying:      "发布任务已进入部署阶段。",
			RollingOut:     "正在等待新版本发布生效…",
			FailedFallback: "发布任务执行失败，请查看日志。",
			FailurePrefix:  "Deploy failed: ",
		}); err != nil {
			slog.Warn("Post-build deploy did not complete",
				"pipelineId", p.ID,
				"namespace", p.Namespace,
				"app", p.ApplicationName,
				"env", p.Environment,
				"error", err,
			)
		}
	case domain.PipelineJobStatusFailed:
		slog.Warn("Pipeline build failed",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
		)
		j.failBuild(ctx, p, "镜像构建失败，请查看流水线日志。")
	}
}

func (j *PipelineScanJob) runRollingOutScan(ctx context.Context, targets map[workloadTarget]struct{}) {
	fullScan := targets == nil
	// Snapshot held locks BEFORE querying active pipelines so a lock acquired concurrently by the build scan is never swept.
	var locksHeldBefore []string
	if fullScan {
		locksHeldBefore = j.locks.HeldLocks()
	}

	active, err := j.pipelines.FindByStatusIn(ctx, scanActiveStatuses)
	if err != nil {
		slog.Error("Failed to list active pipelines for rollout scan", "error", err)
		return
	}

	for _, p := range active {
		if p.Status == domain.PipelineStatusDeploying {
			if fullScan {
				j.failStuckDeploy(ctx, p)
			}
			continue
		}
		if p.Status != domain.PipelineStatusRollingOut {
			continue
		}
		if !fullScan {
			if _, ok := targets[workloadTarget{env: p.Environment, namespace: p.Namespace, appName: p.ApplicationName}]; !ok {
				continue
			}
		}
		if !j.claim(ctx, p) {
			continue
		}
		j.processRollingOutPipeline(ctx, p)
	}

	if fullScan {
		j.releaseLocksOfInactivePipelines(ctx, locksHeldBefore, active)
		j.forgetDeploysNoLongerActive(active)
	}
}

func (j *PipelineScanJob) processRollingOutPipeline(ctx context.Context, p *domain.Pipeline) {
	defer func() { j.releaseWhenFinished(ctx, p) }()

	fresh, err := j.pipelines.FindByNamespaceAndApplicationNameAndID(ctx, p.Namespace, p.ApplicationName, p.ID)
	if err != nil || fresh == nil || fresh.Status != domain.PipelineStatusRollingOut {
		j.locks.Release(ctx, lockNameForPipeline(p))
		return
	}
	p = fresh

	env, err := j.envs.FindByName(ctx, p.Environment)
	if err != nil || env == nil {
		slog.Error("Environment not found during rollout scan", "pipelineId", p.ID, "env", p.Environment)
		return
	}
	health, err := j.runtimeGW.GetDeploymentHealth(ctx, env, p.Namespace, p.ApplicationName, p.ID, p.RolloutState)
	if err != nil {
		slog.Error("Error reading deployment health", "pipelineId", p.ID, "error", err)
		return
	}
	obs := health.ToObservation(time.Now(), RolloutTimeout)
	switch p.EvaluateRollout(obs) {
	case domain.RolloutOutcomeWait:
	case domain.RolloutOutcomePause:
		j.pauseRollout(ctx, p)
	case domain.RolloutOutcomePauseWithError:
		j.pauseRolloutWithFailure(ctx, p, failureMessageOf(health))
	case domain.RolloutOutcomeSucceed:
		j.succeedRollout(ctx, p)
	case domain.RolloutOutcomeSucceedNoChange:
		if p.RolloutState != nil {
			if err := j.runtimeGW.ApplyRolloutStep(ctx, env, p.Namespace, p.ApplicationName, p.ID, p.RolloutState.WithFull()); err != nil {
				slog.Error("Failed to clear partition on no-change rollout", "pipelineId", p.ID, "error", err)
				return
			}
		}
		j.succeedNoChangeRollout(ctx, p)
	case domain.RolloutOutcomeAborted:
		j.completeAbortRollout(ctx, p)
	case domain.RolloutOutcomeFail:
		j.failRollout(ctx, p, failureMessageOf(health))
	}
}

func (j *PipelineScanJob) failStuckDeploy(ctx context.Context, p *domain.Pipeline) {
	j.mu.Lock()
	firstSeen, exists := j.deployingSince[p.ID]
	if !exists {
		firstSeen = time.Now()
		j.deployingSince[p.ID] = firstSeen
	}
	j.mu.Unlock()

	if time.Since(firstSeen) < DeployTimeout || !j.claim(ctx, p) {
		return
	}
	defer j.releaseWhenFinished(ctx, p)

	if p.IsCanaryAdjustmentDeploying() {
		msg := "灰度调整过程中断，已退回暂停状态，请核对后继续放量或撤回旧版本。"
		updated, err := j.pipelines.UpdateStatusAndMessageIfMatch(ctx, p.ID, domain.PipelineStatusDeploying, domain.PipelineStatusPaused, msg, nil)
		if err == nil && updated > 0 {
			p.Message = msg
			p.Status = domain.PipelineStatusPaused
			slog.Warn("Stuck canary adjustment timed out, reverted to PAUSED",
				"pipelineId", p.ID,
				"namespace", p.Namespace,
				"app", p.ApplicationName,
				"env", p.Environment,
				"elapsed", time.Since(firstSeen).Round(time.Second),
			)
			j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifyFailed, msg))
		}
		return
	}
	msg := "部署过程中断，未能进入发布阶段。"
	now := time.Now()
	updated, err := j.pipelines.UpdateStatusAndMessageIfMatch(ctx, p.ID, domain.PipelineStatusDeploying, domain.PipelineStatusError, msg, &now)
	if err == nil && updated > 0 {
		p.Message = msg
		p.Status = domain.PipelineStatusError
		p.FinishedTime = &now
		slog.Warn("Stuck deployment timed out, marked ERROR",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
			"elapsed", time.Since(firstSeen).Round(time.Second),
		)
		j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifyFailed, msg))
	}
}

func (j *PipelineScanJob) failPipeline(ctx context.Context, p *domain.Pipeline, cause error) {
	msg := "发布任务执行失败，请查看日志。"
	if cause != nil && strings.TrimSpace(cause.Error()) != "" {
		msg = cause.Error()
	}
	now := time.Now()
	dUpd, _ := j.pipelines.UpdateStatusAndMessageIfMatch(ctx, p.ID, domain.PipelineStatusDeploying, domain.PipelineStatusError, msg, &now)
	rUpd, _ := j.pipelines.UpdateStatusAndMessageIfMatch(ctx, p.ID, domain.PipelineStatusRunning, domain.PipelineStatusError, msg, &now)
	if dUpd > 0 || rUpd > 0 {
		p.Message = msg
		p.Status = domain.PipelineStatusError
		p.FinishedTime = &now
		j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifyFailed, msg))
	}
	j.releaseWhenFinished(ctx, p)
}

func (j *PipelineScanJob) failBuild(ctx context.Context, p *domain.Pipeline, msg string) {
	now := time.Now()
	updated, err := j.pipelines.UpdateStatusAndMessageIfMatch(ctx, p.ID, domain.PipelineStatusRunning, domain.PipelineStatusError, msg, &now)
	if err == nil && updated > 0 {
		p.Message = msg
		p.Status = domain.PipelineStatusError
		p.FinishedTime = &now
		j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifyFailed, msg))
	}
}

func (j *PipelineScanJob) pauseRollout(ctx context.Context, p *domain.Pipeline) {
	updated, err := j.pipelines.UpdateStatusAndMessageIfMatch(ctx, p.ID, domain.PipelineStatusRollingOut, domain.PipelineStatusPaused, "", nil)
	if err == nil && updated > 0 {
		p.Message = ""
		p.Status = domain.PipelineStatusPaused
		slog.Info("Canary rollout paused, awaiting verification",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
			"targetReplicas", p.RolloutState.TargetReplicas,
			"totalReplicas", p.RolloutState.TotalReplicas,
		)
		detail := fmt.Sprintf("灰度发布已就绪（%d/%d 副本），请验证后继续调整发布进度。",
			p.RolloutState.TargetReplicas, p.RolloutState.TotalReplicas)
		j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifyRolloutPaused, detail))
	}
}

func (j *PipelineScanJob) pauseRolloutWithFailure(ctx context.Context, p *domain.Pipeline, msg string) {
	updated, err := j.pipelines.UpdateStatusAndMessageIfMatch(ctx, p.ID, domain.PipelineStatusRollingOut, domain.PipelineStatusPaused, msg, nil)
	if err == nil && updated > 0 {
		p.Message = msg
		p.Status = domain.PipelineStatusPaused
		slog.Warn("Canary rollout paused with failure",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
			"reason", msg,
		)
		j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifyFailed, msg+" 灰度已暂停，可查看日志后撤回旧版本。"))
	}
}

func (j *PipelineScanJob) completeAbortRollout(ctx context.Context, p *domain.Pipeline) {
	msg := "已撤回至旧版本。"
	now := time.Now()
	updated, err := j.pipelines.UpdateStatusAndMessageIfMatch(ctx, p.ID, domain.PipelineStatusRollingOut, domain.PipelineStatusStopped, msg, &now)
	if err == nil && updated > 0 {
		p.Message = msg
		p.Status = domain.PipelineStatusStopped
		p.FinishedTime = &now
		slog.Info("Canary rollout aborted and reverted to previous version",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
			"durationMs", pipelineDurationMs(p, now),
		)
		j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifyStopped, msg))
	}
}

func (j *PipelineScanJob) succeedNoChangeRollout(ctx context.Context, p *domain.Pipeline) {
	now := time.Now()
	emptyMsg := ""
	updated, err := j.pipelines.UpdateStatusAndRolloutIfMatch(ctx, p.ID, domain.PipelineStatusRollingOut, domain.PipelineStatusSucceeded, nil, &emptyMsg, &now)
	if err == nil && updated > 0 {
		p.RolloutState = nil
		p.Message = ""
		p.Status = domain.PipelineStatusSucceeded
		p.FinishedTime = &now
		slog.Info("Pipeline succeeded with no workload change",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
			"artifact", p.Artifact,
			"durationMs", pipelineDurationMs(p, now),
		)
		j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifySucceeded, "应用已经成功发布。"))
	}
}

func (j *PipelineScanJob) succeedRollout(ctx context.Context, p *domain.Pipeline) {
	now := time.Now()
	updated, err := j.pipelines.UpdateStatusIfMatch(ctx, p.ID, domain.PipelineStatusRollingOut, domain.PipelineStatusSucceeded, &now)
	if err == nil && updated > 0 {
		p.Status = domain.PipelineStatusSucceeded
		p.FinishedTime = &now
		slog.Info("Pipeline rollout succeeded",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
			"artifact", p.Artifact,
			"durationMs", pipelineDurationMs(p, now),
		)
		j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifySucceeded, "应用已经成功发布。"))
	}
}

func (j *PipelineScanJob) failRollout(ctx context.Context, p *domain.Pipeline, msg string) {
	now := time.Now()
	updated, err := j.pipelines.UpdateStatusAndMessageIfMatch(ctx, p.ID, domain.PipelineStatusRollingOut, domain.PipelineStatusError, msg, &now)
	if err == nil && updated > 0 {
		p.Message = msg
		p.Status = domain.PipelineStatusError
		p.FinishedTime = &now
		slog.Warn("Pipeline rollout failed",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
			"artifact", p.Artifact,
			"reason", msg,
			"durationMs", pipelineDurationMs(p, now),
		)
		j.notifier.PublishPipelineNotification(service.NewPipelineNotification(p, service.NotifyFailed, msg))
	}
}

func (j *PipelineScanJob) claim(ctx context.Context, p *domain.Pipeline) bool {
	return j.locks.TryAcquire(ctx, lockNameForPipeline(p))
}

func (j *PipelineScanJob) releaseWhenFinished(ctx context.Context, p *domain.Pipeline) {
	if p.Finished() || p.Status == domain.PipelineStatusPaused {
		j.locks.Release(ctx, lockNameForPipeline(p))
	}
}

func (j *PipelineScanJob) releaseLocksOfInactivePipelines(ctx context.Context, locksBefore []string, active []*domain.Pipeline) {
	activeSet := make(map[string]struct{}, len(active))
	for _, p := range active {
		activeSet[lockNameForPipeline(p)] = struct{}{}
	}
	for _, lock := range locksBefore {
		if strings.HasPrefix(lock, PipelineLockPrefix) {
			if _, stillActive := activeSet[lock]; !stillActive {
				j.locks.Release(ctx, lock)
			}
		}
	}
}

func (j *PipelineScanJob) forgetDeploysNoLongerActive(active []*domain.Pipeline) {
	deploying := make(map[string]struct{})
	for _, p := range active {
		if p.Status == domain.PipelineStatusDeploying {
			deploying[p.ID] = struct{}{}
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	for id := range j.deployingSince {
		if _, ok := deploying[id]; !ok {
			delete(j.deployingSince, id)
		}
	}
}

func lockNameForPipeline(p *domain.Pipeline) string {
	return PipelineLockPrefix + p.ID
}

func failureMessageOf(h *domain.DeploymentHealth) string {
	if h == nil || h.WorkloadMissing {
		return "新版本部署失败：StatefulSet 不存在。"
	}
	if h.HasFailure() {
		return "新版本部署失败：" + h.FailureReason
	}
	return "发布生效超时，新版本未在规定时间内就绪。"
}

func pipelineDurationMs(p *domain.Pipeline, finished time.Time) int64 {
	if p == nil || p.CreatedTime.IsZero() {
		return 0
	}
	return finished.Sub(p.CreatedTime).Milliseconds()
}
