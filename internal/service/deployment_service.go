package service

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
)

// --- Deploy / Pipeline Commands & Views ---

type DeployStrategyInput struct {
	Type       domain.ApplicationSourceType `json:"type"`
	Branch     string                       `json:"branch"`
	ObjectKey  string                       `json:"objectKey"`
	URL        string                       `json:"url"`
	Repository string                       `json:"repository"`
	Tag        string                       `json:"tag"`
}

type DeployCommand struct {
	Environment     string                 `json:"environment"`
	DeployMode      domain.DeployMode      `json:"deployMode"`
	RolloutStrategy domain.RolloutStrategy `json:"rolloutStrategy"`
	Strategy        *DeployStrategyInput   `json:"strategy"`
}

type PipelineView struct {
	ID                     string                       `json:"id"`
	CreatedTime            time.Time                    `json:"createdTime"`
	FinishedTime           *time.Time                   `json:"finishedTime"`
	Namespace              string                       `json:"namespace"`
	ApplicationName        string                       `json:"applicationName"`
	Name                   string                       `json:"name"`
	Status                 domain.PipelineStatus        `json:"status"`
	Artifact               string                       `json:"artifact"`
	Environment            string                       `json:"environment"`
	PublishType            domain.ApplicationSourceType `json:"publishType"`
	PublishConfig          *domain.PublishConfig        `json:"publishConfig"`
	BuildConfig            *domain.PipelineBuildConfig  `json:"buildConfig"`
	DeployMode             domain.DeployMode            `json:"deployMode"`
	RolloutStrategy        domain.RolloutStrategy       `json:"rolloutStrategy"`
	RolloutState           *domain.RolloutState         `json:"rolloutState"`
	OperatorID             string                       `json:"operatorId"`
	OperatorName           *string                      `json:"operatorName"`
	Message                string                       `json:"message"`
	TriggerType            domain.PipelineTriggerType   `json:"triggerType"`
	RollbackFromPipelineID *string                      `json:"rollbackFromPipelineId"`
	ApplicationIcon        *string                      `json:"applicationIcon"`
	CanStop                bool                         `json:"canStop"`
	CanAdjustRollout       bool                         `json:"canAdjustRollout"`
	RolloutActive          bool                         `json:"rolloutActive"`
}

type ActiveDeploymentView struct {
	Namespace       string                `json:"namespace"`
	ApplicationName string                `json:"applicationName"`
	PipelineID      string                `json:"pipelineId"`
	Environment     string                `json:"environment"`
	Status          domain.PipelineStatus `json:"status"`
	CreatedTime     time.Time             `json:"createdTime"`
}

func toPipelineView(p *domain.Pipeline, operatorName, appIcon *string) PipelineView {
	return PipelineView{
		ID:                     p.ID,
		CreatedTime:            p.CreatedTime,
		FinishedTime:           p.FinishedTime,
		Namespace:              p.Namespace,
		ApplicationName:        p.ApplicationName,
		Name:                   p.JobName(),
		Status:                 p.Status,
		Artifact:               p.Artifact,
		Environment:            p.Environment,
		PublishType:            p.PublishType,
		PublishConfig:          p.PublishConfig,
		BuildConfig:            p.BuildConfig,
		DeployMode:             p.DeployMode,
		RolloutStrategy:        p.EffectiveRolloutStrategy(),
		RolloutState:           p.RolloutState,
		OperatorID:             p.OperatorID,
		OperatorName:           operatorName,
		Message:                p.Message,
		TriggerType:            p.TriggerType,
		RollbackFromPipelineID: p.RollbackFromPipelineID,
		ApplicationIcon:        appIcon,
		CanStop:                p.CanUserStop(),
		CanAdjustRollout:       p.CanAdjustRollout(),
		RolloutActive:          p.IsRolloutActive(),
	}
}

// --- ArtifactDeployRunner ---

type DeployMessages struct {
	Deploying      string
	RollingOut     string
	FailedFallback string
	FailurePrefix  string
}

type ArtifactDeployRunner struct {
	pipelines PipelineRepository
	envs      EnvironmentRepository
	domains   DomainRepository
	deployer  ArtifactDeploymentExecutor
	runtimeGW ApplicationRuntimeGateway
	notifier  *Notifier
}

func NewArtifactDeployRunner(
	pipelines PipelineRepository,
	envs EnvironmentRepository,
	domains DomainRepository,
	deployer ArtifactDeploymentExecutor,
	runtimeGW ApplicationRuntimeGateway,
	notifier *Notifier,
) *ArtifactDeployRunner {
	return &ArtifactDeployRunner{
		pipelines: pipelines,
		envs:      envs,
		domains:   domains,
		deployer:  deployer,
		runtimeGW: runtimeGW,
		notifier:  notifier,
	}
}

func (r *ArtifactDeployRunner) Run(ctx context.Context, p *domain.Pipeline, app *domain.Application, from domain.PipelineStatus, msgs DeployMessages) error {
	if err := domain.EnsurePipelineTransition(from, domain.PipelineStatusDeploying); err != nil {
		return err
	}
	claimed, err := r.pipelines.UpdateStatusIfMatch(ctx, p.ID, from, domain.PipelineStatusDeploying, nil)
	if err != nil {
		return err
	}
	if claimed == 0 {
		return apperr.New("Pipeline state changed concurrently, please retry")
	}
	_ = p.TransitionTo(domain.PipelineStatusDeploying)
	startedAt := time.Now()
	slog.Info("Pipeline deployment started",
		"pipelineId", p.ID,
		"namespace", p.Namespace,
		"app", p.ApplicationName,
		"env", p.Environment,
		"artifact", p.Artifact,
		"fromStatus", from,
		"rolloutStrategy", p.EffectiveRolloutStrategy(),
		"operator", p.OperatorID,
	)
	r.notifier.PublishPipelineNotification(NewPipelineNotification(p, NotifyDeploying, msgs.Deploying))

	deployCtx, deployCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
	defer deployCancel()

	var env *domain.Environment
	var rolloutState *domain.RolloutState
	deployErr := func() error {
		var err error
		env, err = r.envs.FindByName(deployCtx, p.Environment)
		if err != nil {
			return err
		}
		if env == nil {
			return apperr.Newf("Environment not found: %s", p.Environment)
		}
		var rtSpec *domain.RuntimeEnvironmentConfig
		var hc *domain.HealthCheck
		if app.RuntimeSpec != nil {
			rtSpec = app.RuntimeSpec.FindEnvironmentConfig(p.Environment)
			hc = app.RuntimeSpec.HealthCheck
		}
		if rtSpec == nil {
			rtSpec = &domain.RuntimeEnvironmentConfig{Environment: p.Environment}
		}
		if hc == nil {
			hc, _ = domain.NormalizeHealthCheck(nil)
		}
		svcCfg := app.ServiceConfig
		if svcCfg == nil {
			svcCfg = &domain.ApplicationServiceConfig{Namespace: app.Namespace, ApplicationName: app.Name}
		}
		var expCfg *domain.ExpertEnvironmentConfig
		if app.ExpertConfig != nil {
			expCfg = app.ExpertConfig.FindEnvironmentConfig(p.Environment)
		}

		allDomains, err := r.domains.FindAll(deployCtx)
		if err != nil {
			return err
		}
		rolloutState, err = r.planInitialRollout(deployCtx, p, env, rtSpec)
		if err != nil {
			return err
		}
		return r.deployer.Deploy(deployCtx, p, app, env, rtSpec, hc, svcCfg, expCfg, rolloutState, allDomains)
	}()

	finalizeCtx, finalizeCancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer finalizeCancel()

	if deployErr != nil {
		slog.Error("Pipeline deployment failed",
			"pipelineId", p.ID,
			"namespace", p.Namespace,
			"app", p.ApplicationName,
			"env", p.Environment,
			"artifact", p.Artifact,
			"durationMs", time.Since(startedAt).Milliseconds(),
			"error", deployErr,
		)
		if rolloutState != nil && env != nil {
			if abortState, err := rolloutState.AdvanceTo(0); err == nil {
				if revErr := r.runtimeGW.ApplyRolloutStep(finalizeCtx, env, p.Namespace, p.ApplicationName, p.ID, abortState); revErr != nil {
					slog.Warn("Failed to revert canary baseline after deploy error", "pipelineId", p.ID, "error", revErr)
				}
			}
		}
		msg := strings.TrimSpace(deployErr.Error())
		if msg == "" {
			msg = msgs.FailedFallback
		}
		now := time.Now()
		failed, _ := r.pipelines.UpdateStatusAndMessageIfMatch(finalizeCtx, p.ID, domain.PipelineStatusDeploying, domain.PipelineStatusError, msg, &now)
		if failed > 0 {
			p.Message = msg
			p.Status = domain.PipelineStatusError
			p.FinishedTime = &now
			r.notifier.PublishPipelineNotification(NewPipelineNotification(p, NotifyFailed, msg))
		}
		return apperr.Wrap(msgs.FailurePrefix+deployErr.Error(), deployErr)
	}

	var updated int64
	if rolloutState != nil {
		emptyMsg := ""
		updated, err = r.pipelines.UpdateStatusAndRolloutIfMatch(finalizeCtx, p.ID, domain.PipelineStatusDeploying, domain.PipelineStatusRollingOut, rolloutState, &emptyMsg, nil)
	} else {
		updated, err = r.pipelines.UpdateStatusIfMatch(finalizeCtx, p.ID, domain.PipelineStatusDeploying, domain.PipelineStatusRollingOut, nil)
	}
	if err != nil {
		return err
	}
	if updated == 0 {
		slog.Info("Pipeline left DEPLOYING while artifact was applied; not entering rollout", "pipelineId", p.ID)
		return nil
	}
	p.RolloutState = rolloutState
	p.Message = ""
	_ = p.TransitionTo(domain.PipelineStatusRollingOut)
	detail := msgs.RollingOut
	if p.EffectiveRolloutStrategy() == domain.RolloutStrategyCanary && rolloutState == nil {
		detail += "（当前基线不满足灰度条件，已自动转为全量发布）"
		if p.TriggerType != domain.TriggerTypeRollback {
			slog.Info("Canary rollout fell back to full rollout due to workload baseline",
				"pipelineId", p.ID,
				"namespace", p.Namespace,
				"app", p.ApplicationName,
				"env", p.Environment,
			)
		}
	}
	slog.Info("Pipeline entered rollout",
		"pipelineId", p.ID,
		"namespace", p.Namespace,
		"app", p.ApplicationName,
		"env", p.Environment,
		"artifact", p.Artifact,
		"canary", rolloutState != nil,
		"durationMs", time.Since(startedAt).Milliseconds(),
	)
	r.notifier.PublishPipelineNotification(NewPipelineNotification(p, NotifyRollingOut, detail))
	return nil
}

func (r *ArtifactDeployRunner) planInitialRollout(ctx context.Context, p *domain.Pipeline, env *domain.Environment, rtSpec *domain.RuntimeEnvironmentConfig) (*domain.RolloutState, error) {
	desired := 0
	if rtSpec != nil && rtSpec.Replicas != nil {
		desired = *rtSpec.Replicas
	}
	if p.EffectiveRolloutStrategy() != domain.RolloutStrategyCanary || p.TriggerType == domain.TriggerTypeRollback || desired <= 1 {
		return nil, nil
	}
	baseline, err := r.runtimeGW.GetWorkloadBaseline(ctx, env, p.Namespace, p.ApplicationName)
	if err != nil {
		return nil, err
	}
	return domain.PlanRolloutState(p.EffectiveRolloutStrategy(), p.TriggerType, desired, baseline), nil
}

// --- DeploymentService ---

type DeploymentService struct {
	apps          ApplicationRepository
	pipelines     PipelineRepository
	envs          EnvironmentRepository
	users         *UserService
	buildExecutor PipelineBuildExecutor
	jobGW         PipelineJobGateway
	deployRunner  *ArtifactDeployRunner
	notifier      *Notifier
}

func NewDeploymentService(
	apps ApplicationRepository,
	pipelines PipelineRepository,
	envs EnvironmentRepository,
	users *UserService,
	buildExecutor PipelineBuildExecutor,
	jobGW PipelineJobGateway,
	deployRunner *ArtifactDeployRunner,
	notifier *Notifier,
) *DeploymentService {
	return &DeploymentService{
		apps:          apps,
		pipelines:     pipelines,
		envs:          envs,
		users:         users,
		buildExecutor: buildExecutor,
		jobGW:         jobGW,
		deployRunner:  deployRunner,
		notifier:      notifier,
	}
}

func (s *DeploymentService) DeployApplication(ctx context.Context, namespace, appName string, cmd DeployCommand, operatorUserID string) (string, error) {
	if cmd.Strategy == nil {
		return "", apperr.New("Deploy strategy is required")
	}
	deployMode, err := domain.ParseDeployMode(cmd.DeployMode)
	if err != nil {
		return "", err
	}
	rolloutStrategy, err := domain.ParseRolloutStrategy(cmd.RolloutStrategy)
	if err != nil {
		return "", err
	}
	cmd.DeployMode = deployMode
	cmd.RolloutStrategy = rolloutStrategy
	app, err := s.apps.FindAggregate(ctx, namespace, appName)
	if err != nil {
		return "", err
	}
	if app == nil {
		return "", apperr.New("Application not found")
	}
	op, _, err := s.users.FindOperatorByID(ctx, operatorUserID)
	if err != nil {
		return "", err
	}
	if err := domain.EnsureCanOperate(app, op); err != nil {
		return "", err
	}
	active, err := s.pipelines.ExistsByAppAndStatusIn(ctx, namespace, appName, domain.ActivePipelineStatuses())
	if err != nil {
		return "", err
	}
	if active {
		return "", apperr.New("Application is being deployed")
	}
	env, err := s.envs.FindByName(ctx, cmd.Environment)
	if err != nil {
		return "", err
	}
	if env == nil {
		return "", apperr.Newf("Environment not found: %s", cmd.Environment)
	}
	if err := domain.EnsureStrategyMatches(app.SourceType(), cmd.Strategy.Type); err != nil {
		return "", err
	}

	if cmd.Strategy.Type == domain.SourceTypeImage {
		return s.publishImage(ctx, app, env, cmd, operatorUserID)
	}

	var publishCfg *domain.PublishConfig
	switch cmd.Strategy.Type {
	case domain.SourceTypeGit:
		repo := ""
		if app.BuildConfig != nil {
			repo = app.BuildConfig.Repository()
		}
		if strings.TrimSpace(repo) == "" {
			return "", apperr.New("Repository is required for GIT publish")
		}
		publishCfg = &domain.PublishConfig{
			Type:       domain.SourceTypeGit,
			Repository: repo,
			Branch:     domain.NormalizeGitBranch(cmd.Strategy.Branch),
		}
	case domain.SourceTypeZip:
		publishCfg, err = domain.ResolveZipPublishConfig(cmd.Strategy.ObjectKey, cmd.Strategy.URL, cmd.Strategy.Repository)
		if err != nil {
			return "", err
		}
	default:
		return "", apperr.Newf("Unsupported deploy strategy type: %s", cmd.Strategy.Type)
	}

	p := domain.NewPipeline(namespace, app.Name, env.Name, cmd.Strategy.Type, cmd.DeployMode, cmd.RolloutStrategy, operatorUserID)
	p.PublishConfig = publishCfg
	var vars []domain.BuildVariable
	if app.BuildConfig != nil {
		vars = app.BuildConfig.BuildVariablesOf(env.Name)
	}
	if vars == nil {
		vars = []domain.BuildVariable{}
	}
	p.BuildConfig = &domain.PipelineBuildConfig{BuildVariables: vars}

	p, err = s.pipelines.Save(ctx, p)
	if err != nil {
		return "", err
	}

	submitCtx, submitCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer submitCancel()

	submission, err := s.buildExecutor.Submit(submitCtx, p, app, app.BuildConfig, env)
	if err != nil {
		slog.Error("Failed to submit pipeline build job",
			"pipelineId", p.ID,
			"namespace", namespace,
			"app", app.Name,
			"env", env.Name,
			"sourceType", cmd.Strategy.Type,
			"operator", operatorUserID,
			"error", err,
		)
		msg := strings.TrimSpace(err.Error())
		if msg == "" {
			msg = "提交构建任务失败，请查看日志。"
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cleanupCancel()
		now := time.Now()
		_, _ = s.pipelines.UpdateStatusAndMessageIfMatch(cleanupCtx, p.ID, domain.PipelineStatusInitialized, domain.PipelineStatusError, msg, &now)
		return "", err
	}
	finalizeCtx, finalizeCancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer finalizeCancel()
	updated, err := s.pipelines.UpdateStatusAndArtifactIfMatch(finalizeCtx, p.ID, domain.PipelineStatusInitialized, domain.PipelineStatusRunning, submission.Artifact)
	if err != nil {
		return "", err
	}
	if updated == 0 {
		if s.jobGW != nil {
			if delErr := s.jobGW.Stop(finalizeCtx, env, p.JobName()); delErr != nil {
				slog.Warn("Failed to clean up build job after concurrent stop", "pipelineId", p.ID, "error", delErr)
			}
		}
		return "", apperr.New("Pipeline state changed concurrently, please retry")
	}
	p.Artifact = submission.Artifact
	_ = p.TransitionTo(domain.PipelineStatusRunning)
	slog.Info("Pipeline build started",
		"pipelineId", p.ID,
		"namespace", namespace,
		"app", app.Name,
		"env", env.Name,
		"sourceType", p.PublishType,
		"branch", publishCfg.Branch,
		"deployMode", p.DeployMode,
		"rolloutStrategy", p.EffectiveRolloutStrategy(),
		"artifact", p.Artifact,
		"operator", operatorUserID,
	)
	s.notifier.PublishPipelineNotification(NewPipelineNotification(p, NotifyCreated, "发布流程已经启动，正在构建镜像。"))
	return submission.PipelineID, nil
}

func (s *DeploymentService) publishImage(ctx context.Context, app *domain.Application, env *domain.Environment, cmd DeployCommand, operatorUserID string) (string, error) {
	image := ""
	if app.BuildConfig != nil {
		image = app.BuildConfig.Image()
	}
	publishCfg, err := domain.ResolveImagePublishConfig(image, cmd.Strategy.Tag)
	if err != nil {
		return "", err
	}
	p := domain.NewImagePipeline(app.Namespace, app.Name, env.Name, publishCfg, cmd.DeployMode, cmd.RolloutStrategy, operatorUserID)
	p, err = s.pipelines.Save(ctx, p)
	if err != nil {
		return "", err
	}
	slog.Info("Image publish pipeline created",
		"pipelineId", p.ID,
		"namespace", app.Namespace,
		"app", app.Name,
		"env", env.Name,
		"artifact", p.Artifact,
		"deployMode", p.DeployMode,
		"rolloutStrategy", p.EffectiveRolloutStrategy(),
		"operator", operatorUserID,
	)
	s.notifier.PublishPipelineNotification(NewPipelineNotification(p, NotifyCreated, "发布流程已经启动，镜像 "+p.Artifact+"。"))

	if p.DeployMode == domain.DeployModeManual {
		parked, err := s.pipelines.UpdateStatusIfMatch(ctx, p.ID, domain.PipelineStatusInitialized, domain.PipelineStatusBuildSucceeded, nil)
		if err != nil {
			return "", err
		}
		if parked == 0 {
			return "", apperr.New("Pipeline state changed concurrently, please retry")
		}
		_ = p.TransitionTo(domain.PipelineStatusBuildSucceeded)
		slog.Info("Image publish pipeline awaiting manual deploy",
			"pipelineId", p.ID,
			"namespace", app.Namespace,
			"app", app.Name,
			"env", env.Name,
			"artifact", p.Artifact,
		)
		return p.ID, nil
	}

	if err := s.deployRunner.Run(ctx, p, app, domain.PipelineStatusInitialized, DeployMessages{
		Deploying:      "发布任务已进入部署阶段。",
		RollingOut:     "正在等待新版本发布生效…",
		FailedFallback: "发布任务执行失败，请查看日志。",
		FailurePrefix:  "Deploy failed: ",
	}); err != nil {
		return "", err
	}
	return p.ID, nil
}

// --- PipelineService ---

type PipelineService struct {
	pipelines    PipelineRepository
	apps         ApplicationRepository
	envs         EnvironmentRepository
	users        *UserService
	deployRunner *ArtifactDeployRunner
	jobGW        PipelineJobGateway
	logGW        PipelineLogStreamGateway
	runtimeGW    ApplicationRuntimeGateway
	notifier     *Notifier
}

func NewPipelineService(
	pipelines PipelineRepository,
	apps ApplicationRepository,
	envs EnvironmentRepository,
	users *UserService,
	deployRunner *ArtifactDeployRunner,
	jobGW PipelineJobGateway,
	logGW PipelineLogStreamGateway,
	runtimeGW ApplicationRuntimeGateway,
	notifier *Notifier,
) *PipelineService {
	return &PipelineService{
		pipelines:    pipelines,
		apps:         apps,
		envs:         envs,
		users:        users,
		deployRunner: deployRunner,
		jobGW:        jobGW,
		logGW:        logGW,
		runtimeGW:    runtimeGW,
		notifier:     notifier,
	}
}

func (s *PipelineService) GetPipelinesPage(ctx context.Context, namespace, appName, environment, operatorID string, page, size int) (domain.PageResult[PipelineView], error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	res, err := s.pipelines.FindPage(ctx, namespace, appName, environment, operatorID, page, size)
	if err != nil {
		return domain.PageResult[PipelineView]{}, err
	}
	views, err := s.toViews(ctx, res.Data)
	if err != nil {
		return domain.PageResult[PipelineView]{}, err
	}
	return domain.PageResult[PipelineView]{
		Total:      res.Total,
		Data:       views,
		Size:       res.Size,
		TotalPages: res.TotalPages,
	}, nil
}

func (s *PipelineService) GetActiveDeployments(ctx context.Context, namespace string) ([]ActiveDeploymentView, error) {
	var list []*domain.Pipeline
	var err error
	if strings.EqualFold(namespace, "all") || strings.TrimSpace(namespace) == "" {
		list, err = s.pipelines.FindByStatusIn(ctx, domain.ActivePipelineStatuses())
	} else {
		list, err = s.pipelines.FindByNamespaceAndStatusIn(ctx, namespace, domain.ActivePipelineStatuses())
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedTime.After(list[j].CreatedTime)
	})
	out := make([]ActiveDeploymentView, 0, len(list))
	for _, p := range list {
		out = append(out, ActiveDeploymentView{
			Namespace:       p.Namespace,
			ApplicationName: p.ApplicationName,
			PipelineID:      p.ID,
			Environment:     p.Environment,
			Status:          p.Status,
			CreatedTime:     p.CreatedTime,
		})
	}
	return out, nil
}

func (s *PipelineService) GetPipelineDetail(ctx context.Context, namespace, appName, id string) (*PipelineView, error) {
	p, err := s.pipelines.FindByNamespaceAndApplicationNameAndID(ctx, namespace, appName, id)
	if err != nil || p == nil {
		return nil, err
	}
	views, err := s.toViews(ctx, []*domain.Pipeline{p})
	if err != nil || len(views) == 0 {
		return nil, err
	}
	return &views[0], nil
}

func (s *PipelineService) GetLastSuccessfulPipeline(ctx context.Context, namespace, appName string) (*domain.LastSuccessfulPipeline, error) {
	p, err := s.pipelines.FindLatestByStatus(ctx, namespace, appName, domain.PipelineStatusSucceeded)
	if err != nil || p == nil {
		return nil, err
	}
	return &domain.LastSuccessfulPipeline{
		DeployMode:      p.DeployMode,
		RolloutStrategy: p.EffectiveRolloutStrategy(),
		PublishType:     p.PublishType,
		PublishConfig:   p.PublishConfig,
	}, nil
}

func (s *PipelineService) WatchPipelineSteps(ctx context.Context, namespace, appName, id string, sink domain.EventStreamSink) (io.Closer, error) {
	p, err := s.requirePipeline(ctx, namespace, appName, id)
	if err != nil {
		return nil, err
	}
	env, err := s.requireEnv(ctx, p.Environment)
	if err != nil {
		return nil, err
	}
	return s.logGW.WatchSteps(ctx, p, env, sink)
}

func (s *PipelineService) StreamPipelineStepLog(ctx context.Context, namespace, appName, id, container, lastEventID string, sink domain.EventStreamSink) (io.Closer, error) {
	p, err := s.requirePipeline(ctx, namespace, appName, id)
	if err != nil {
		return nil, err
	}
	env, err := s.requireEnv(ctx, p.Environment)
	if err != nil {
		return nil, err
	}
	return s.logGW.StreamContainerLog(ctx, p, env, container, lastEventID, sink)
}

func (s *PipelineService) DeployPipeline(ctx context.Context, namespace, appName, id, operatorUserID string) error {
	p, err := s.requirePipeline(ctx, namespace, appName, id)
	if err != nil {
		return err
	}
	app, err := s.requireOperableApp(ctx, namespace, appName, operatorUserID)
	if err != nil {
		return err
	}
	if p.Status != domain.PipelineStatusBuildSucceeded {
		return apperr.New("Pipeline is not in BUILD_SUCCEEDED state")
	}
	active, err := s.pipelines.ExistsByAppAndStatusIn(ctx, namespace, appName, domain.ActivePipelineStatuses())
	if err != nil {
		return err
	}
	if active {
		return apperr.New("Application is being deployed")
	}
	slog.Info("Manual pipeline deployment triggered",
		"pipelineId", p.ID,
		"namespace", namespace,
		"app", appName,
		"env", p.Environment,
		"artifact", p.Artifact,
		"operator", operatorUserID,
	)
	return s.deployRunner.Run(ctx, p, app, domain.PipelineStatusBuildSucceeded, DeployMessages{
		Deploying:      "发布任务已进入部署阶段。",
		RollingOut:     "正在等待新版本发布生效…",
		FailedFallback: "发布任务执行失败，请查看日志。",
		FailurePrefix:  "Deploy failed: ",
	})
}

func (s *PipelineService) AdjustRollout(ctx context.Context, namespace, appName, id string, targetReplicas int, operatorUserID string) (*PipelineView, error) {
	p, err := s.requirePipeline(ctx, namespace, appName, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.requireOperableApp(ctx, namespace, appName, operatorUserID); err != nil {
		return nil, err
	}
	currentState := p.RolloutState
	nextState, err := p.PlanRolloutAdjustment(targetReplicas)
	if err != nil {
		return nil, err
	}
	if nextState.TargetReplicas == currentState.TargetReplicas {
		return s.GetPipelineDetail(ctx, namespace, appName, id)
	}
	env, err := s.requireEnv(ctx, p.Environment)
	if err != nil {
		return nil, err
	}
	prevMessage := p.Message
	claimed, err := s.pipelines.UpdateStatusIfMatchAndRolloutState(ctx, p.ID, domain.PipelineStatusPaused, currentState, domain.PipelineStatusDeploying, nil)
	if err != nil {
		return nil, err
	}
	if claimed == 0 {
		return nil, apperr.New("Pipeline state changed concurrently, please retry")
	}
	_ = p.TransitionTo(domain.PipelineStatusDeploying)

	rolloutCtx, rolloutCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer rolloutCancel()

	if err := s.runtimeGW.ApplyRolloutStep(rolloutCtx, env, namespace, appName, p.ID, nextState); err != nil {
		slog.Error("Failed to adjust canary rollout",
			"pipelineId", p.ID,
			"namespace", namespace,
			"app", appName,
			"env", p.Environment,
			"fromReplicas", currentState.TargetReplicas,
			"targetReplicas", nextState.TargetReplicas,
			"totalReplicas", nextState.TotalReplicas,
			"operator", operatorUserID,
			"error", err,
		)
		cleanupCtx, cleanupCancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cleanupCancel()
		_, _ = s.pipelines.UpdateStatusAndMessageIfMatch(cleanupCtx, p.ID, domain.PipelineStatusDeploying, domain.PipelineStatusPaused, prevMessage, nil)
		return nil, apperr.Wrap("Failed to adjust rollout: "+err.Error(), err)
	}
	finalizeCtx, finalizeCancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer finalizeCancel()
	emptyMsg := ""
	updated, err := s.pipelines.UpdateStatusAndRolloutIfMatch(finalizeCtx, p.ID, domain.PipelineStatusDeploying, domain.PipelineStatusRollingOut, nextState, &emptyMsg, nil)
	if err != nil {
		return nil, err
	}
	if updated == 0 {
		return nil, apperr.New("Pipeline state changed concurrently, please refresh")
	}
	p.RolloutState = nextState
	p.Message = ""
	_ = p.TransitionTo(domain.PipelineStatusRollingOut)
	slog.Info("Canary rollout adjusted",
		"pipelineId", p.ID,
		"namespace", namespace,
		"app", appName,
		"env", p.Environment,
		"fromReplicas", currentState.TargetReplicas,
		"targetReplicas", nextState.TargetReplicas,
		"totalReplicas", nextState.TotalReplicas,
		"aborting", nextState.IsAborting(),
		"fullRollout", nextState.IsFullRollout(),
		"operator", operatorUserID,
	)

	var detail string
	if nextState.IsAborting() {
		detail = "正在撤回至旧版本…"
	} else if nextState.IsFullRollout() {
		detail = fmt.Sprintf("正在全量发布新版本（%d/%d）…", targetReplicas, nextState.TotalReplicas)
	} else {
		detail = fmt.Sprintf("正在调整灰度副本数至 %d/%d…", targetReplicas, nextState.TotalReplicas)
	}
	s.notifier.PublishPipelineNotification(NewPipelineNotification(p, NotifyRollingOut, detail))
	return s.GetPipelineDetail(ctx, namespace, appName, id)
}

func (s *PipelineService) Rollback(ctx context.Context, namespace, appName, targetPipelineID, operatorUserID string) (string, error) {
	source, err := s.pipelines.FindByNamespaceAndApplicationNameAndID(ctx, namespace, appName, targetPipelineID)
	if err != nil {
		return "", err
	}
	if source == nil {
		return "", apperr.New("Target pipeline not found")
	}
	if source.Status != domain.PipelineStatusSucceeded {
		return "", apperr.New("Only succeeded pipelines can be rolled back to")
	}
	if strings.TrimSpace(source.Artifact) == "" {
		return "", apperr.New("Target pipeline has no artifact to deploy")
	}
	app, err := s.requireOperableApp(ctx, namespace, appName, operatorUserID)
	if err != nil {
		return "", err
	}
	active, err := s.pipelines.ExistsByAppAndStatusIn(ctx, namespace, appName, domain.ActivePipelineStatuses())
	if err != nil {
		return "", err
	}
	if active {
		return "", apperr.New("Application is being deployed")
	}

	rb := domain.NewRollbackPipeline(source, operatorUserID)
	rb, err = s.pipelines.Save(ctx, rb)
	if err != nil {
		return "", err
	}
	slog.Info("Rollback pipeline created",
		"pipelineId", rb.ID,
		"rollbackFrom", source.ID,
		"namespace", namespace,
		"app", appName,
		"env", rb.Environment,
		"artifact", rb.Artifact,
		"operator", operatorUserID,
	)
	s.notifier.PublishPipelineNotification(NewPipelineNotification(rb, NotifyCreated, "回滚任务已创建。"))

	if err := s.deployRunner.Run(ctx, rb, app, domain.PipelineStatusInitialized, DeployMessages{
		Deploying:      "回滚任务已进入部署阶段。",
		RollingOut:     "正在等待回滚版本发布生效…",
		FailedFallback: "回滚任务执行失败，请查看日志。",
		FailurePrefix:  "Rollback failed: ",
	}); err != nil {
		return "", err
	}
	return rb.ID, nil
}

func (s *PipelineService) StopPipeline(ctx context.Context, namespace, appName, id, operatorUserID string) error {
	p, err := s.requirePipeline(ctx, namespace, appName, id)
	if err != nil {
		return err
	}
	if _, err := s.requireOperableApp(ctx, namespace, appName, operatorUserID); err != nil {
		return err
	}
	if err := domain.EnsureCanUserStopPipeline(p); err != nil {
		return err
	}
	current := p.Status
	var env *domain.Environment
	if current != domain.PipelineStatusBuildSucceeded {
		env, err = s.envs.FindByName(ctx, p.Environment)
		if err != nil {
			return err
		}
		if current != domain.PipelineStatusPaused && env == nil {
			return apperr.Newf("Environment not found: %s", p.Environment)
		}
	}
	now := time.Now()
	stopped, err := s.pipelines.UpdateStatusIfMatch(ctx, p.ID, current, domain.PipelineStatusStopped, &now)
	if err != nil {
		return err
	}
	if stopped == 0 {
		return apperr.New("Pipeline state changed concurrently, please refresh")
	}
	if env != nil && current != domain.PipelineStatusPaused {
		if err := s.jobGW.Stop(ctx, env, p.JobName()); err != nil {
			slog.Warn("Pipeline marked STOPPED, but failed to stop build job", "pipelineId", p.ID, "job", p.JobName(), "error", err)
		}
	}
	p.Status = domain.PipelineStatusStopped
	p.FinishedTime = &now
	slog.Info("Pipeline stopped by user",
		"pipelineId", p.ID,
		"namespace", namespace,
		"app", appName,
		"env", p.Environment,
		"fromStatus", current,
		"operator", operatorUserID,
	)
	s.notifier.PublishPipelineNotification(NewPipelineNotification(p, NotifyStopped, "发布任务已被手动停止。"))
	return nil
}

func (s *PipelineService) toViews(ctx context.Context, list []*domain.Pipeline) ([]PipelineView, error) {
	if len(list) == 0 {
		return []PipelineView{}, nil
	}
	opIDSet := make(map[string]struct{})
	nsSet := make(map[string]struct{})
	appSet := make(map[string]struct{})
	for _, p := range list {
		if strings.TrimSpace(p.OperatorID) != "" {
			opIDSet[p.OperatorID] = struct{}{}
		}
		nsSet[p.Namespace] = struct{}{}
		appSet[p.ApplicationName] = struct{}{}
	}
	opNames, _ := s.users.GetUsernameMapByIDs(ctx, mapKeys(opIDSet))
	apps, _ := s.apps.FindByNamespacesAndNames(ctx, mapKeys(nsSet), mapKeys(appSet))
	icons := make(map[string]*string, len(apps))
	for _, a := range apps {
		if a.Icon != nil && strings.TrimSpace(*a.Icon) != "" {
			icons[a.Namespace+"/"+a.Name] = a.Icon
		}
	}
	out := make([]PipelineView, 0, len(list))
	for _, p := range list {
		var opName *string
		if n, ok := opNames[p.OperatorID]; ok {
			copyName := n
			opName = &copyName
		}
		out = append(out, toPipelineView(p, opName, icons[p.Namespace+"/"+p.ApplicationName]))
	}
	return out, nil
}

func (s *PipelineService) requirePipeline(ctx context.Context, namespace, appName, id string) (*domain.Pipeline, error) {
	p, err := s.pipelines.FindByNamespaceAndApplicationNameAndID(ctx, namespace, appName, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, apperr.New("Pipeline not found")
	}
	return p, nil
}

func (s *PipelineService) requireEnv(ctx context.Context, envName string) (*domain.Environment, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, apperr.Newf("Environment not found: %s", envName)
	}
	return env, nil
}

func (s *PipelineService) requireOperableApp(ctx context.Context, namespace, appName, operatorUserID string) (*domain.Application, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, appName)
	if err != nil {
		return nil, err
	}
	op, _, err := s.users.FindOperatorByID(ctx, operatorUserID)
	if err != nil {
		return nil, err
	}
	if err := domain.EnsureCanOperate(app, op); err != nil {
		return nil, err
	}
	return app, nil
}
