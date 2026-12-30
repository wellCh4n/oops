package service

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/cronexpr"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/k8smeta"
)

// --- Application views and commands ---

type ApplicationView struct {
	ID                string                       `json:"id"`
	CreatedTime       time.Time                    `json:"createdTime"`
	Name              string                       `json:"name"`
	Description       string                       `json:"description"`
	Icon              *string                      `json:"icon"`
	Namespace         string                       `json:"namespace"`
	Owner             string                       `json:"owner"`
	OwnerName         *string                      `json:"ownerName"`
	Collaborators     []string                     `json:"collaborators"`
	CollaboratorNames map[string]string            `json:"collaboratorNames"`
	SourceType        domain.ApplicationSourceType `json:"sourceType"`
}

type ApplicationProfileCommand struct {
	Name          string                     `json:"name"`
	Description   string                     `json:"description"`
	Icon          *string                    `json:"icon"`
	Namespace     string                     `json:"namespace"`
	Owner         string                     `json:"owner"`
	Collaborators []string                   `json:"collaborators"`
	Environments  *[]EnvironmentBindingInput `json:"environments"`
}

type EnvironmentBindingInput struct {
	ID              string `json:"id,omitempty"`
	Namespace       string `json:"namespace,omitempty"`
	ApplicationName string `json:"applicationName,omitempty"`
	Environment     string `json:"environment"`
}

type BuildConfigInput struct {
	SourceType         domain.ApplicationSourceType     `json:"sourceType"`
	Repository         string                           `json:"repository"`
	Image              string                           `json:"image"`
	DockerFileConfig   *domain.DockerFileConfig         `json:"dockerFileConfig"`
	BuildImage         string                           `json:"buildImage"`
	EnvironmentConfigs *[]domain.BuildEnvironmentConfig `json:"environmentConfigs"`
}

type ServiceEnvironmentInput struct {
	Environment       string `json:"environment"`
	Host              string `json:"host"`
	HTTPS             *bool  `json:"https"`
	BasicAuthEnabled  *bool  `json:"basicAuthEnabled"`
	BasicAuthUsername string `json:"basicAuthUsername"`
	BasicAuthPassword string `json:"basicAuthPassword"`
}

type ServiceConfigInput struct {
	Port               *int                       `json:"port"`
	InternalPorts      []int                      `json:"internalPorts"`
	EnvironmentConfigs *[]ServiceEnvironmentInput `json:"environmentConfigs"`
}

type RuntimeSpecInput struct {
	EnvironmentConfigs []domain.RuntimeEnvironmentConfig `json:"environmentConfigs"`
	HealthCheck        *domain.HealthCheck               `json:"healthCheck"`
}

type ExpertConfigInput struct {
	EnvironmentConfigs []domain.ExpertEnvironmentConfig `json:"environmentConfigs"`
}

// --- ApplicationService ---

type ApplicationService struct {
	apps      ApplicationRepository
	envs      EnvironmentRepository
	domains   DomainRepository
	pipelines PipelineRepository
	users     *UserService
	runtimeGW ApplicationRuntimeGateway
	expertGW  ApplicationExpertConfigGateway
	metricsGW ApplicationMetricsGateway
	podLogGW  PodLogStreamGateway
}

func NewApplicationService(
	apps ApplicationRepository,
	envs EnvironmentRepository,
	domains DomainRepository,
	pipelines PipelineRepository,
	users *UserService,
	runtimeGW ApplicationRuntimeGateway,
	expertGW ApplicationExpertConfigGateway,
	metricsGW ApplicationMetricsGateway,
	podLogGW PodLogStreamGateway,
) *ApplicationService {
	return &ApplicationService{
		apps:      apps,
		envs:      envs,
		domains:   domains,
		pipelines: pipelines,
		users:     users,
		runtimeGW: runtimeGW,
		expertGW:  expertGW,
		metricsGW: metricsGW,
		podLogGW:  podLogGW,
	}
}

func (s *ApplicationService) GetAggregate(ctx context.Context, namespace, name string) (*domain.Application, error) {
	return s.apps.FindAggregate(ctx, namespace, name)
}

func (s *ApplicationService) GetApplicationView(ctx context.Context, namespace, name string) (*ApplicationView, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil || app == nil {
		return nil, err
	}
	var ownerName *string
	if strings.TrimSpace(app.Owner) != "" {
		if u, err := s.users.FindByID(ctx, app.Owner); err == nil && u != nil {
			nameCopy := u.Username
			ownerName = &nameCopy
		}
	}
	collabIDs := app.CollaboratorUserIDs()
	collabNames := map[string]string{}
	if len(collabIDs) > 0 {
		if m, err := s.users.GetUsernameMapByIDs(ctx, collabIDs); err == nil {
			collabNames = m
		}
	}
	return &ApplicationView{
		ID:                app.ID,
		CreatedTime:       app.CreatedTime,
		Name:              app.Name,
		Description:       app.Description,
		Icon:              app.Icon,
		Namespace:         app.Namespace,
		Owner:             app.Owner,
		OwnerName:         ownerName,
		Collaborators:     collabIDs,
		CollaboratorNames: collabNames,
		SourceType:        app.SourceType(),
	}, nil
}

func (s *ApplicationService) GetApplicationsPage(ctx context.Context, namespace, keyword string, page, size int, currentUserID string, ownerOnly bool) (domain.PageResult[ApplicationView], error) {
	ownerID := ""
	if ownerOnly {
		ownerID = currentUserID
	}
	res, err := s.apps.FindPageByNamespaceAndKeywordOrderedByOwner(ctx, namespace, strings.TrimSpace(keyword), currentUserID, ownerID, page, size)
	if err != nil {
		return domain.PageResult[ApplicationView]{}, err
	}
	views, err := s.toListViews(ctx, res.Data)
	if err != nil {
		return domain.PageResult[ApplicationView]{}, err
	}
	return domain.PageResult[ApplicationView]{
		Total:      res.Total,
		Data:       views,
		Size:       res.Size,
		TotalPages: res.TotalPages,
	}, nil
}

func (s *ApplicationService) SearchApplications(ctx context.Context, keyword string, size int) ([]ApplicationView, error) {
	if size <= 0 {
		return []ApplicationView{}, nil
	}
	apps, err := s.apps.FindByNameContainingIgnoreCase(ctx, strings.TrimSpace(keyword))
	if err != nil {
		return nil, err
	}
	if len(apps) > size {
		apps = apps[:size]
	}
	return s.toListViews(ctx, apps)
}

func (s *ApplicationService) toListViews(ctx context.Context, apps []*domain.Application) ([]ApplicationView, error) {
	if len(apps) == 0 {
		return []ApplicationView{}, nil
	}
	ownerIDSet := make(map[string]struct{})
	nsSet := make(map[string]struct{})
	nameSet := make(map[string]struct{})
	for _, app := range apps {
		if strings.TrimSpace(app.Owner) != "" {
			ownerIDSet[app.Owner] = struct{}{}
		}
		if app.Namespace != "" {
			nsSet[app.Namespace] = struct{}{}
		}
		if app.Name != "" {
			nameSet[app.Name] = struct{}{}
		}
	}
	ownerIDs := mapKeys(ownerIDSet)
	ownerNames, err := s.users.GetUsernameMapByIDs(ctx, ownerIDs)
	if err != nil {
		return nil, err
	}
	buildConfigs, err := s.apps.FindBuildConfigs(ctx, mapKeys(nsSet), mapKeys(nameSet))
	if err != nil {
		return nil, err
	}
	sourceTypes := make(map[string]domain.ApplicationSourceType, len(buildConfigs))
	for _, bc := range buildConfigs {
		st := bc.SourceType
		if st == "" {
			st = domain.SourceTypeGit
		}
		sourceTypes[bc.Namespace+"/"+bc.ApplicationName] = st
	}
	views := make([]ApplicationView, 0, len(apps))
	for _, app := range apps {
		var ownerName *string
		if name, ok := ownerNames[app.Owner]; ok {
			copyName := name
			ownerName = &copyName
		}
		st, ok := sourceTypes[app.Namespace+"/"+app.Name]
		if !ok {
			st = domain.SourceTypeGit
		}
		views = append(views, ApplicationView{
			ID:                app.ID,
			CreatedTime:       app.CreatedTime,
			Name:              app.Name,
			Description:       app.Description,
			Icon:              app.Icon,
			Namespace:         app.Namespace,
			Owner:             app.Owner,
			OwnerName:         ownerName,
			Collaborators:     []string{},
			CollaboratorNames: map[string]string{},
			SourceType:        st,
		})
	}
	return views, nil
}

func (s *ApplicationService) CreateApplication(ctx context.Context, namespace string, cmd ApplicationProfileCommand, creatorUserID string) (string, error) {
	if err := k8smeta.CheckResourceName(cmd.Name); err != nil {
		return "", err
	}
	owner, err := s.normalizeOwner(ctx, creatorUserID)
	if err != nil {
		return "", err
	}
	app := &domain.Application{
		Name:        cmd.Name,
		Description: cmd.Description,
		Namespace:   namespace,
		Owner:       owner,
	}
	if err := app.ChangeIcon(cmd.Icon); err != nil {
		return "", err
	}
	saved, err := s.apps.SaveBasic(ctx, app)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(err.Error(), "1062") {
			return "", apperr.New("Application name already exists")
		}
		return "", err
	}
	slog.Info("Application created", "namespace", namespace, "app", cmd.Name, "owner", owner)
	return saved.ID, nil
}

func (s *ApplicationService) UpdateApplication(ctx context.Context, namespace, name string, cmd ApplicationProfileCommand) error {
	app, err := s.requireAggregate(ctx, namespace, name)
	if err != nil {
		return err
	}
	owner, err := s.normalizeOwner(ctx, cmd.Owner)
	if err != nil {
		return err
	}
	app.Description = cmd.Description
	app.Owner = owner
	if err := app.ChangeIcon(cmd.Icon); err != nil {
		return err
	}
	collabs, err := s.normalizeCollaborators(ctx, cmd.Collaborators, owner)
	if err != nil {
		return err
	}
	app.SetCollaboratorUserIDs(collabs)
	if cmd.Environments != nil {
		envNames := make([]string, 0, len(*cmd.Environments))
		for _, item := range *cmd.Environments {
			envNames = append(envNames, item.Environment)
		}
		app.BindEnvironments(envNames)
	}
	_, err = s.apps.SaveAggregate(ctx, app)
	return err
}

func (s *ApplicationService) DeleteApplication(ctx context.Context, namespace, name, currentUserID string) error {
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil {
		return err
	}
	if app == nil {
		return apperr.New("Application not found")
	}
	u, err := s.users.FindByID(ctx, currentUserID)
	if err != nil {
		return err
	}
	isAdmin := u != nil && u.Role == domain.UserRoleAdmin
	if !isAdmin && currentUserID != app.Owner {
		return apperr.New("Permission denied")
	}
	if err := s.ensureNoActiveRollout(ctx, namespace, name, "Cannot delete application while a rollout is active"); err != nil {
		return err
	}
	for _, binding := range app.Environments {
		env, err := s.envs.FindByName(ctx, binding.Environment)
		if err != nil || env == nil {
			continue
		}
		if err := s.runtimeGW.DeleteWorkload(ctx, env, namespace, name); err != nil {
			slog.Error("Failed to delete K8s resources for application", "namespace", namespace, "app", name, "env", binding.Environment, "error", err)
			return apperr.New("Application deletion failed")
		}
	}
	if err := s.apps.DeleteAggregate(ctx, namespace, name); err != nil {
		return err
	}
	slog.Info("Application deleted", "namespace", namespace, "app", name, "operator", currentUserID, "envCount", len(app.Environments))
	return nil
}

func (s *ApplicationService) GetBuildConfig(ctx context.Context, namespace, name string) (*domain.ApplicationBuildConfig, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil || app == nil || app.BuildConfig == nil {
		return nil, err
	}
	if app.BuildConfig.SourceType == "" {
		app.BuildConfig.SourceType = domain.SourceTypeGit
	}
	return app.BuildConfig, nil
}

func (s *ApplicationService) UpdateBuildConfig(ctx context.Context, namespace, name string, cmd BuildConfigInput) error {
	app, err := s.requireAggregate(ctx, namespace, name)
	if err != nil {
		return err
	}
	sourceType := domain.NormalizeSourceType(cmd.SourceType)
	var dfType domain.DockerFileType
	var dfContent string
	if cmd.DockerFileConfig != nil {
		dfType = cmd.DockerFileConfig.Type
		dfContent = cmd.DockerFileConfig.Content
	}
	if err := domain.ValidateBuildConfig(sourceType, cmd.Repository, cmd.Image, dfType, dfContent); err != nil {
		return err
	}
	target := app.BuildConfig
	if target == nil {
		target = &domain.ApplicationBuildConfig{Namespace: namespace, ApplicationName: name}
	}
	target.SourceType = sourceType
	target.SourceConfig = domain.BuildSourceConfig(sourceType, cmd.Repository, cmd.Image)

	if sourceType == domain.SourceTypeImage {
		target.DockerFileConfig = nil
		target.BuildImage = ""
		target.EnvironmentConfigs = nil
	} else {
		target.DockerFileConfig = cmd.DockerFileConfig
		target.BuildImage = cmd.BuildImage
		if cmd.EnvironmentConfigs != nil {
			prevVars := make(map[string][]domain.BuildVariable, len(target.EnvironmentConfigs))
			for _, old := range target.EnvironmentConfigs {
				prevVars[old.Environment] = old.BuildVariables
			}
			merged := make([]domain.BuildEnvironmentConfig, 0, len(*cmd.EnvironmentConfigs))
			seenEnvs := make(map[string]struct{}, len(*cmd.EnvironmentConfigs))
			for _, entry := range *cmd.EnvironmentConfigs {
				envName := strings.TrimSpace(entry.Environment)
				if envName == "" {
					continue
				}
				if _, dup := seenEnvs[envName]; dup {
					return apperr.Newf("Duplicate environment config: %s", envName)
				}
				seenEnvs[envName] = struct{}{}
				var resolvedVars []domain.BuildVariable
				if entry.BuildVariables == nil {
					resolvedVars = prevVars[envName]
				} else {
					normalized, err := domain.NormalizeBuildVariables(envName, entry.BuildVariables)
					if err != nil {
						return err
					}
					resolvedVars = normalized
				}
				merged = append(merged, domain.BuildEnvironmentConfig{
					Environment:    envName,
					BuildCommand:   entry.BuildCommand,
					BuildVariables: resolvedVars,
				})
			}
			target.EnvironmentConfigs = merged
		}
	}
	app.BuildConfig = target
	_, err = s.apps.SaveAggregate(ctx, app)
	return err
}

func (s *ApplicationService) GetRuntimeSpec(ctx context.Context, namespace, name string) (*domain.ApplicationRuntimeSpec, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil {
		return nil, err
	}
	if app == nil || app.RuntimeSpec == nil {
		hc, _ := domain.NormalizeHealthCheck(nil)
		return &domain.ApplicationRuntimeSpec{
			Namespace:          namespace,
			ApplicationName:    name,
			EnvironmentConfigs: []domain.RuntimeEnvironmentConfig{},
			HealthCheck:        hc,
		}, nil
	}
	if app.RuntimeSpec.HealthCheck == nil {
		hc, _ := domain.NormalizeHealthCheck(nil)
		app.RuntimeSpec.HealthCheck = hc
	}
	if app.RuntimeSpec.EnvironmentConfigs == nil {
		app.RuntimeSpec.EnvironmentConfigs = []domain.RuntimeEnvironmentConfig{}
	}
	return app.RuntimeSpec, nil
}

func (s *ApplicationService) UpdateRuntimeSpec(ctx context.Context, namespace, name string, cmd RuntimeSpecInput) error {
	if err := s.ensureNoActiveRollout(ctx, namespace, name, "Cannot modify runtime spec while a rollout is active"); err != nil {
		return err
	}
	normalizedHC, err := domain.NormalizeHealthCheck(cmd.HealthCheck)
	if err != nil {
		return err
	}
	var existingConfigs []domain.RuntimeEnvironmentConfig
	res, err := s.apps.UpdateRuntimeSpecLocked(ctx, namespace, name, func(current *domain.ApplicationRuntimeSpec) (*domain.ApplicationRuntimeSpec, error) {
		if current != nil {
			existingConfigs = append([]domain.RuntimeEnvironmentConfig(nil), current.EnvironmentConfigs...)
		}
		target := current
		if target == nil {
			target = &domain.ApplicationRuntimeSpec{Namespace: namespace, ApplicationName: name}
		}
		if cmd.EnvironmentConfigs != nil {
			target.EnvironmentConfigs = cmd.EnvironmentConfigs
		} else {
			target.EnvironmentConfigs = []domain.RuntimeEnvironmentConfig{}
		}
		target.HealthCheck = normalizedHC
		return target, nil
	})
	if err != nil {
		return err
	}
	if !res.ApplicationFound {
		return apperr.New("Application not found")
	}
	if res.RuntimeSpec != nil {
		s.applyRuntimeSpecDiffs(ctx, namespace, name, res.RuntimeSpec.EnvironmentConfigs, existingConfigs)
	}
	return nil
}

func (s *ApplicationService) SyncRuntimeSpecFromRuntime(ctx context.Context, event RuntimeSpecChangedEvent) (bool, error) {
	if strings.TrimSpace(event.Environment) == "" || strings.TrimSpace(event.Namespace) == "" || strings.TrimSpace(event.ApplicationName) == "" {
		return false, nil
	}
	res, err := s.apps.UpdateRuntimeSpecLocked(ctx, event.Namespace, event.ApplicationName, func(current *domain.ApplicationRuntimeSpec) (*domain.ApplicationRuntimeSpec, error) {
		target := current
		if target == nil {
			target = &domain.ApplicationRuntimeSpec{Namespace: event.Namespace, ApplicationName: event.ApplicationName}
		}
		if !target.SyncEnvironmentConfig(event.Environment, event.Replicas, event.CPURequest, event.CPULimit, event.MemoryRequest, event.MemoryLimit) {
			return nil, nil
		}
		if target.HealthCheck == nil {
			hc, _ := domain.NormalizeHealthCheck(nil)
			target.HealthCheck = hc
		}
		return target, nil
	})
	return res.Updated, err
}

func (s *ApplicationService) applyRuntimeSpecDiffs(ctx context.Context, namespace, appName string, updated, existing []domain.RuntimeEnvironmentConfig) {
	prevByEnv := make(map[string]domain.RuntimeEnvironmentConfig, len(existing))
	for _, item := range existing {
		prevByEnv[item.Environment] = item
	}
	for i := range updated {
		cfg := updated[i]
		prev, hasPrev := prevByEnv[cfg.Environment]
		replicasChanged := cfg.Replicas != nil && (!hasPrev || prev.Replicas == nil || *cfg.Replicas != *prev.Replicas)
		resourceChanged := !hasPrev ||
			strings.TrimSpace(cfg.CPURequest) != strings.TrimSpace(prev.CPURequest) ||
			strings.TrimSpace(cfg.CPULimit) != strings.TrimSpace(prev.CPULimit) ||
			strings.TrimSpace(cfg.MemoryRequest) != strings.TrimSpace(prev.MemoryRequest) ||
			strings.TrimSpace(cfg.MemoryLimit) != strings.TrimSpace(prev.MemoryLimit)
		if !replicasChanged && !resourceChanged {
			continue
		}
		env, err := s.envs.FindByName(ctx, cfg.Environment)
		if err != nil || env == nil {
			continue
		}
		if err := s.runtimeGW.ApplyRuntimeSpec(ctx, env, namespace, appName, &cfg); err != nil {
			slog.Warn("Failed to apply runtime spec to cluster", "namespace", namespace, "app", appName, "env", cfg.Environment, "error", err)
		} else {
			replicas := -1
			if cfg.Replicas != nil {
				replicas = *cfg.Replicas
			}
			slog.Info("Runtime spec applied to cluster",
				"namespace", namespace,
				"app", appName,
				"env", cfg.Environment,
				"replicas", replicas,
				"cpuRequest", cfg.CPURequest,
				"cpuLimit", cfg.CPULimit,
				"memoryRequest", cfg.MemoryRequest,
				"memoryLimit", cfg.MemoryLimit,
			)
		}
	}
}

func (s *ApplicationService) GetExpertConfig(ctx context.Context, namespace, name string) (*domain.ApplicationExpertConfig, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil {
		return nil, err
	}
	if app == nil || app.ExpertConfig == nil {
		return &domain.ApplicationExpertConfig{
			Namespace:          namespace,
			ApplicationName:    name,
			EnvironmentConfigs: []domain.ExpertEnvironmentConfig{},
		}, nil
	}
	if app.ExpertConfig.EnvironmentConfigs == nil {
		app.ExpertConfig.EnvironmentConfigs = []domain.ExpertEnvironmentConfig{}
	}
	return app.ExpertConfig, nil
}

func (s *ApplicationService) UpdateExpertConfig(ctx context.Context, namespace, name string, cmd ExpertConfigInput) error {
	if err := s.ensureNoActiveRollout(ctx, namespace, name, "Cannot modify expert config while a rollout is active"); err != nil {
		return err
	}
	for _, cfg := range cmd.EnvironmentConfigs {
		if cfg.ScheduledRestartEnabled && !cronexpr.IsValid(cfg.ScheduledRestartCron) {
			return apperr.Newf("Invalid cron expression: %s", cfg.ScheduledRestartCron)
		}
	}
	var existingConfigs []domain.ExpertEnvironmentConfig
	res, err := s.apps.UpdateExpertConfigLocked(ctx, namespace, name, func(current *domain.ApplicationExpertConfig) (*domain.ApplicationExpertConfig, error) {
		if current != nil {
			existingConfigs = append([]domain.ExpertEnvironmentConfig(nil), current.EnvironmentConfigs...)
		}
		target := current
		if target == nil {
			target = &domain.ApplicationExpertConfig{Namespace: namespace, ApplicationName: name}
		}
		if cmd.EnvironmentConfigs != nil {
			target.EnvironmentConfigs = cmd.EnvironmentConfigs
		} else {
			target.EnvironmentConfigs = []domain.ExpertEnvironmentConfig{}
		}
		return target, nil
	})
	if err != nil {
		return err
	}
	if !res.ApplicationFound {
		return apperr.New("Application not found")
	}
	if res.ExpertConfig != nil {
		s.applyExpertConfigDiffs(ctx, namespace, name, res.ExpertConfig.EnvironmentConfigs, existingConfigs)
	}
	return nil
}

func (s *ApplicationService) SyncExpertConfigFromRuntime(ctx context.Context, event ExpertConfigChangedEvent) (bool, error) {
	if strings.TrimSpace(event.Environment) == "" || strings.TrimSpace(event.Namespace) == "" || strings.TrimSpace(event.ApplicationName) == "" {
		return false, nil
	}
	res, err := s.apps.UpdateExpertConfigLocked(ctx, event.Namespace, event.ApplicationName, func(current *domain.ApplicationExpertConfig) (*domain.ApplicationExpertConfig, error) {
		target := current
		if target == nil {
			target = &domain.ApplicationExpertConfig{Namespace: event.Namespace, ApplicationName: event.ApplicationName}
		}
		if !target.SyncEnvironmentConfig(event.Environment, event.ServiceAccountName, event.PriorityManaged, event.Priority, event.NodeNamesManaged, event.NodeNames) {
			return nil, nil
		}
		return target, nil
	})
	return res.Updated, err
}

func (s *ApplicationService) applyExpertConfigDiffs(ctx context.Context, namespace, appName string, updated, existing []domain.ExpertEnvironmentConfig) {
	prevByEnv := make(map[string]domain.ExpertEnvironmentConfig, len(existing))
	for _, item := range existing {
		prevByEnv[item.Environment] = item
	}
	for i := range updated {
		cfg := updated[i]
		prev, hasPrev := prevByEnv[cfg.Environment]
		saChanged := !hasPrev || domain.NormalizeServiceAccountName(cfg.ServiceAccountName) != domain.NormalizeServiceAccountName(prev.ServiceAccountName)
		prioChanged := !hasPrev || domain.ParseApplicationPriority(cfg.Priority) != domain.ParseApplicationPriority(prev.Priority)
		nodesChanged := !hasPrev || !sameStrings(domain.NormalizeNodeNames(cfg.NodeNames), domain.NormalizeNodeNames(prev.NodeNames))
		if !saChanged && !prioChanged && !nodesChanged {
			continue
		}
		env, err := s.envs.FindByName(ctx, cfg.Environment)
		if err != nil || env == nil {
			continue
		}
		if err := s.expertGW.ApplyExpertConfig(ctx, env, namespace, appName, &cfg); err != nil {
			slog.Warn("Failed to apply expert config to cluster", "namespace", namespace, "app", appName, "env", cfg.Environment, "error", err)
		} else {
			slog.Info("Expert config applied to cluster", "namespace", namespace, "app", appName, "env", cfg.Environment)
		}
	}
}

func (s *ApplicationService) GetEnvironments(ctx context.Context, namespace, name string) ([]domain.ApplicationEnvironment, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil {
		return nil, err
	}
	if app == nil || len(app.Environments) == 0 {
		return []domain.ApplicationEnvironment{}, nil
	}
	allEnvs, err := s.envs.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	validNames := make(map[string]struct{}, len(allEnvs))
	for _, e := range allEnvs {
		validNames[e.Name] = struct{}{}
	}
	out := make([]domain.ApplicationEnvironment, 0, len(app.Environments))
	for _, binding := range app.Environments {
		if _, ok := validNames[binding.Environment]; ok {
			out = append(out, binding)
		}
	}
	return out, nil
}

func (s *ApplicationService) UpdateEnvironments(ctx context.Context, namespace, name string, bindings []EnvironmentBindingInput) error {
	app, err := s.requireAggregate(ctx, namespace, name)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(bindings))
	for _, b := range bindings {
		names = append(names, b.Environment)
	}
	app.BindEnvironments(names)
	_, err = s.apps.SaveAggregate(ctx, app)
	return err
}

func (s *ApplicationService) GetServiceConfig(ctx context.Context, namespace, name string) (*domain.ApplicationServiceConfig, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil || app == nil {
		return nil, err
	}
	return app.ServiceConfig, nil
}

func (s *ApplicationService) FindHostConflict(ctx context.Context, namespace, name, host string) (*domain.ServiceHostConflictView, error) {
	if strings.TrimSpace(host) == "" {
		return nil, nil
	}
	configs, err := s.apps.FindServiceConfigsByHostLikeExcludingSelf(ctx, `"`+host+`"`, namespace, name)
	if err != nil {
		return nil, err
	}
	for _, sc := range configs {
		for _, ec := range sc.EnvironmentConfigs {
			if ec.Host == host {
				return &domain.ServiceHostConflictView{
					Namespace:       sc.Namespace,
					ApplicationName: sc.ApplicationName,
					Environment:     ec.Environment,
				}, nil
			}
		}
	}
	return nil, nil
}

func (s *ApplicationService) UpdateServiceConfig(ctx context.Context, namespace, name string, cmd ServiceConfigInput) error {
	if cmd.EnvironmentConfigs != nil {
		managedDomains, err := s.domains.FindAll(ctx)
		if err != nil {
			return err
		}
		for _, ec := range *cmd.EnvironmentConfigs {
			if strings.TrimSpace(ec.Host) == "" {
				continue
			}
			if err := domain.ValidateDomainHost(ec.Host); err != nil {
				return err
			}
			if governing := domain.FindBestDomainMatch(ec.Host, managedDomains); governing != nil && !governing.AllowsEnvironment(ec.Environment) {
				extra := ""
				if governing.Environment != "" {
					extra = " (its environment is " + governing.Environment + ")"
				}
				return apperr.Newf("Domain %s is not available in environment %s%s", governing.Host, ec.Environment, extra)
			}
			conflict, err := s.FindHostConflict(ctx, namespace, name, ec.Host)
			if err != nil {
				return err
			}
			if conflict != nil {
				return apperr.Newf("Host %s is already used by environment %s / namespace %s / application %s",
					ec.Host, conflict.Environment, conflict.Namespace, conflict.ApplicationName)
			}
		}
	}

	app, err := s.requireAggregate(ctx, namespace, name)
	if err != nil {
		return err
	}
	resolvedEnvs, err := resolveServiceBasicAuth(app.ServiceConfig, cmd.EnvironmentConfigs)
	if err != nil {
		return err
	}
	sc := app.ServiceConfig
	if sc == nil {
		sc = &domain.ApplicationServiceConfig{Namespace: namespace, ApplicationName: name}
	}
	sc.Port = cmd.Port
	sc.InternalPorts = cmd.InternalPorts
	sc.EnvironmentConfigs = resolvedEnvs
	app.ServiceConfig = sc
	if _, err = s.apps.SaveAggregate(ctx, app); err != nil {
		return err
	}
	slog.Info("Application service config updated", "namespace", namespace, "app", name, "port", sc.Port, "envCount", len(sc.EnvironmentConfigs))
	return nil
}

func resolveServiceBasicAuth(existing *domain.ApplicationServiceConfig, requested *[]ServiceEnvironmentInput) ([]domain.ServiceEnvironmentConfig, error) {
	if requested == nil {
		return nil, nil
	}
	storedHashes := make(map[string]string)
	if existing != nil {
		for _, item := range existing.EnvironmentConfigs {
			if strings.TrimSpace(item.BasicAuthPasswordHash) != "" {
				storedHashes[item.Environment+"\n"+item.Host] = item.BasicAuthPasswordHash
			}
		}
	}
	out := make([]domain.ServiceEnvironmentConfig, 0, len(*requested))
	for _, req := range *requested {
		item := domain.ServiceEnvironmentConfig{
			Environment: req.Environment,
			Host:        req.Host,
			HTTPS:       req.HTTPS,
		}
		if req.BasicAuthEnabled == nil || !*req.BasicAuthEnabled {
			out = append(out, item)
			continue
		}
		if strings.TrimSpace(req.BasicAuthUsername) == "" {
			return nil, apperr.Newf("Basic auth username is required for host %s", req.Host)
		}
		enabled := true
		item.BasicAuthEnabled = &enabled
		item.BasicAuthUsername = req.BasicAuthUsername
		if strings.TrimSpace(req.BasicAuthPassword) != "" {
			hashed, err := crypto.HashPassword(req.BasicAuthPassword)
			if err != nil {
				return nil, err
			}
			item.BasicAuthPasswordHash = hashed
		} else {
			prev := storedHashes[req.Environment+"\n"+req.Host]
			if strings.TrimSpace(prev) == "" {
				return nil, apperr.Newf("Basic auth password is required for host %s", req.Host)
			}
			item.BasicAuthPasswordHash = prev
		}
		out = append(out, item)
	}
	return out, nil
}

// Runtime read/control delegation methods
func (s *ApplicationService) GetApplicationResources(ctx context.Context, namespace, name, envName string) ([]domain.ApplicationResourceView, error) {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.expertGW.GetApplicationResources(ctx, env, namespace, name)
}

func (s *ApplicationService) GetApplicationMetrics(ctx context.Context, namespace, name, envName string) ([]domain.PodMetricSnapshot, error) {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.metricsGW.GetCurrentMetrics(ctx, env, namespace, name)
}

func (s *ApplicationService) GetApplicationStatus(ctx context.Context, namespace, name, envName string) ([]domain.ApplicationPodStatusView, error) {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.runtimeGW.GetPodStatuses(ctx, env, namespace, name)
}

func (s *ApplicationService) GetApplicationEvents(ctx context.Context, namespace, name, envName string, since *time.Time, limit int) ([]domain.ApplicationEventView, error) {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 200
	} else if limit > 500 {
		limit = 500
	}
	return s.runtimeGW.GetEvents(ctx, env, namespace, name, since, limit)
}

func (s *ApplicationService) GetCurrentImage(ctx context.Context, namespace, name, envName string) (string, error) {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return "", err
	}
	return s.runtimeGW.FindCurrentImage(ctx, env, namespace, name)
}

func (s *ApplicationService) WatchApplicationStatus(ctx context.Context, namespace, name, envName string, sink domain.EventStreamSink) (io.Closer, error) {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.runtimeGW.WatchPodStatuses(ctx, env, namespace, name, sink)
}

func (s *ApplicationService) StreamPodLog(ctx context.Context, namespace, podName, envName, lastEventID string, sink domain.EventStreamSink) (io.Closer, error) {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.podLogGW.Stream(ctx, env, namespace, podName, lastEventID, sink)
}

func (s *ApplicationService) DownloadPodLog(ctx context.Context, namespace, podName, envName string, since, until time.Time, output io.Writer) error {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return err
	}
	if !since.IsZero() && !until.IsZero() && until.Before(since) {
		return apperr.New("Log window end is before its start")
	}
	return s.podLogGW.Download(ctx, env, namespace, podName, since, until, output)
}

func (s *ApplicationService) GetPodLogRetention(ctx context.Context, namespace, podName, envName string) (domain.PodLogRetention, error) {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return domain.PodLogRetention{}, err
	}
	return s.podLogGW.Retention(ctx, env, namespace, podName), nil
}

func (s *ApplicationService) RestartPod(ctx context.Context, namespace, name, podName, envName string) error {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return err
	}
	if err := s.runtimeGW.RestartPod(ctx, env, namespace, podName); err != nil {
		return err
	}
	slog.Info("Pod restarted", "namespace", namespace, "app", name, "env", envName, "pod", podName)
	return nil
}

func (s *ApplicationService) GetClusterDomain(ctx context.Context, namespace, name, envName string) (*domain.ClusterDomainView, error) {
	env, err := s.requireEnvironment(ctx, envName)
	if err != nil {
		return nil, nil
	}
	internalDomain, err := s.runtimeGW.FindInternalServiceDomain(ctx, env, namespace, name)
	if err != nil {
		slog.Error("Failed to get cluster domain", "error", err)
		return nil, nil
	}
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil {
		return nil, nil
	}
	var external []string
	if app != nil && app.ServiceConfig != nil {
		external = make([]string, 0)
		for _, ec := range app.ServiceConfig.EnvironmentConfigsFor(envName) {
			if strings.TrimSpace(ec.Host) == "" {
				continue
			}
			scheme := "http"
			if ec.IsHTTPS() {
				scheme = "https"
			}
			external = append(external, scheme+"://"+ec.Host)
		}
	}
	return &domain.ClusterDomainView{
		InternalDomain:  internalDomain,
		ExternalDomains: external,
	}, nil
}

func (s *ApplicationService) requireAggregate(ctx context.Context, namespace, name string) (*domain.Application, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, apperr.New("Application not found")
	}
	return app, nil
}

func (s *ApplicationService) requireEnvironment(ctx context.Context, envName string) (*domain.Environment, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, apperr.Newf("Environment not found: %s", envName)
	}
	return env, nil
}

func (s *ApplicationService) ensureNoActiveRollout(ctx context.Context, namespace, name, msg string) error {
	active, err := s.pipelines.ExistsByAppAndStatusIn(ctx, namespace, name, domain.RolloutLockedStatuses())
	if err != nil {
		return err
	}
	if active {
		return apperr.New(msg)
	}
	return nil
}

func (s *ApplicationService) normalizeOwner(ctx context.Context, owner string) (string, error) {
	if strings.TrimSpace(owner) == "" {
		return "", nil
	}
	u, err := s.users.FindByID(ctx, owner)
	if err != nil {
		return "", err
	}
	if u == nil {
		return "", apperr.New("Owner user not found")
	}
	return owner, nil
}

func (s *ApplicationService) normalizeCollaborators(ctx context.Context, collabs []string, owner string) ([]string, error) {
	if len(collabs) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{})
	distinct := make([]string, 0, len(collabs))
	for _, raw := range collabs {
		uid := strings.TrimSpace(raw)
		if uid == "" || uid == owner {
			continue
		}
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		distinct = append(distinct, uid)
	}
	if len(distinct) == 0 {
		return nil, nil
	}
	nameMap, err := s.users.GetUsernameMapByIDs(ctx, distinct)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, uid := range distinct {
		if _, ok := nameMap[uid]; !ok {
			missing = append(missing, uid)
		}
	}
	if len(missing) > 0 {
		return nil, apperr.Newf("Collaborator user not found: %s", strings.Join(missing, ", "))
	}
	return distinct, nil
}

// --- ConfigMapService ---

type ConfigMapService struct {
	envs    EnvironmentRepository
	gateway ConfigMapGateway
}

func NewConfigMapService(envs EnvironmentRepository, gw ConfigMapGateway) *ConfigMapService {
	return &ConfigMapService{envs: envs, gateway: gw}
}

func (s *ConfigMapService) GetConfigMaps(ctx context.Context, namespace, appName, envName string) ([]domain.ConfigMapItem, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, apperr.Newf("Environment not found: %s", envName)
	}
	return s.gateway.GetConfigMaps(ctx, env, namespace, appName)
}

func (s *ConfigMapService) UpdateConfigMap(ctx context.Context, namespace, appName, envName string, items []domain.UpdateConfigMapCommand) error {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return err
	}
	if env == nil {
		return apperr.Newf("Environment not found: %s", envName)
	}
	if err := s.gateway.UpdateConfigMap(ctx, env, namespace, appName, items); err != nil {
		return err
	}
	secretCount := 0
	for _, item := range items {
		if item.Secret {
			secretCount++
		}
	}
	slog.Info("Application config updated",
		"namespace", namespace,
		"app", appName,
		"env", envName,
		"itemCount", len(items),
		"secretCount", secretCount,
	)
	return nil
}

// --- NamespaceMigrationService ---

type NamespaceMigrationService struct {
	apps       ApplicationRepository
	pipelines  PipelineRepository
	envs       EnvironmentRepository
	namespaces NamespaceRepository
	domains    DomainRepository
	users      *UserService
	runtimeGW  ApplicationRuntimeGateway
	cmGW       ConfigMapGateway
	deployer   ArtifactDeploymentExecutor
}

func NewNamespaceMigrationService(
	apps ApplicationRepository,
	pipelines PipelineRepository,
	envs EnvironmentRepository,
	namespaces NamespaceRepository,
	domains DomainRepository,
	users *UserService,
	runtimeGW ApplicationRuntimeGateway,
	cmGW ConfigMapGateway,
	deployer ArtifactDeploymentExecutor,
) *NamespaceMigrationService {
	return &NamespaceMigrationService{
		apps:       apps,
		pipelines:  pipelines,
		envs:       envs,
		namespaces: namespaces,
		domains:    domains,
		users:      users,
		runtimeGW:  runtimeGW,
		cmGW:       cmGW,
		deployer:   deployer,
	}
}

func (s *NamespaceMigrationService) MigrateNamespace(ctx context.Context, namespace, name, targetNamespace, currentUserID string) (*domain.NamespaceMigrationResult, error) {
	target := strings.TrimSpace(targetNamespace)
	if target == "" {
		return nil, apperr.New("Target namespace is required")
	}
	if target == namespace {
		return nil, apperr.New("Target namespace must be different from the current namespace")
	}
	app, err := s.apps.FindAggregate(ctx, namespace, name)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, apperr.New("Application not found")
	}
	u, err := s.users.FindByID(ctx, currentUserID)
	if err != nil {
		return nil, err
	}
	isAdmin := u != nil && u.Role == domain.UserRoleAdmin
	if !isAdmin && currentUserID != app.Owner {
		return nil, apperr.New("Permission denied")
	}
	targetNS, err := s.namespaces.FindByName(ctx, target)
	if err != nil {
		return nil, err
	}
	if targetNS == nil {
		return nil, apperr.Newf("Target namespace not found: %s", target)
	}
	conflict, err := s.apps.FindAggregate(ctx, target, name)
	if err != nil {
		return nil, err
	}
	if conflict != nil {
		return nil, apperr.Newf("An application named %s already exists in namespace %s", name, target)
	}
	active, err := s.pipelines.ExistsByAppAndStatusIn(ctx, namespace, name, domain.ActivePipelineStatuses())
	if err != nil {
		return nil, err
	}
	if active {
		return nil, apperr.New("Application is being deployed")
	}

	type migrationPlan struct {
		envName string
		env     *domain.Environment
		image   string
		cmItems []domain.ConfigMapItem
	}
	var plans []migrationPlan
	migratedEnvs := []string{}
	failedEnvs := []string{}

	for _, binding := range app.Environments {
		env, err := s.envs.FindByName(ctx, binding.Environment)
		if err != nil || env == nil {
			continue
		}
		img, err := s.runtimeGW.SnapshotDeployedImage(ctx, env, namespace, name)
		if err != nil {
			slog.Error("Failed to snapshot deployed image during namespace migration", "env", binding.Environment, "error", err)
			failedEnvs = append(failedEnvs, binding.Environment)
			continue
		}
		if strings.TrimSpace(img) == "" {
			continue
		}
		items, err := s.cmGW.GetConfigMaps(ctx, env, namespace, name)
		if err != nil {
			slog.Error("Failed to read configmaps during namespace migration", "env", binding.Environment, "error", err)
			failedEnvs = append(failedEnvs, binding.Environment)
			continue
		}
		plans = append(plans, migrationPlan{envName: binding.Environment, env: env, image: img, cmItems: items})
	}

	allDomains, err := s.domains.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	slog.Info("Application namespace migration started",
		"app", name,
		"fromNamespace", namespace,
		"toNamespace", target,
		"operator", currentUserID,
		"plannedEnvs", len(plans),
	)
	if err := s.apps.MigrateNamespace(ctx, namespace, target, name); err != nil {
		return nil, err
	}
	if _, err := s.pipelines.MigrateNamespace(ctx, namespace, target, name); err != nil {
		return nil, err
	}
	migratedApp, err := s.apps.FindAggregate(ctx, target, name)
	if err != nil {
		return nil, err
	}

	for _, plan := range plans {
		cmds := make([]domain.UpdateConfigMapCommand, 0, len(plan.cmItems))
		for _, item := range plan.cmItems {
			cmds = append(cmds, domain.UpdateConfigMapCommand{
				Key: item.Key, Value: item.Value, Secret: item.Secret,
				MountPath: item.MountPath, Group: item.Group, Comment: item.Comment,
			})
		}
		if len(cmds) > 0 {
			if err := s.cmGW.UpdateConfigMap(ctx, plan.env, target, name, cmds); err != nil {
				slog.Warn("Namespace migration failed to copy configmaps", "app", name, "toNamespace", target, "env", plan.envName, "error", err)
				failedEnvs = append(failedEnvs, plan.envName)
				continue
			}
		}
		p := domain.NewPipeline(target, name, plan.envName, migratedApp.SourceType(), domain.DeployModeImmediate, domain.RolloutStrategyFull, currentUserID)
		p.Artifact = plan.image
		var rtSpec *domain.RuntimeEnvironmentConfig
		var hc *domain.HealthCheck
		if migratedApp.RuntimeSpec != nil {
			rtSpec = migratedApp.RuntimeSpec.FindEnvironmentConfig(plan.envName)
			hc = migratedApp.RuntimeSpec.HealthCheck
		}
		var expCfg *domain.ExpertEnvironmentConfig
		if migratedApp.ExpertConfig != nil {
			expCfg = migratedApp.ExpertConfig.FindEnvironmentConfig(plan.envName)
		}
		if err := s.deployer.Deploy(ctx, p, migratedApp, plan.env, rtSpec, hc, migratedApp.ServiceConfig, expCfg, nil, allDomains); err != nil {
			slog.Warn("Namespace migration failed to deploy workload", "app", name, "toNamespace", target, "env", plan.envName, "error", err)
			failedEnvs = append(failedEnvs, plan.envName)
			continue
		}
		if len(cmds) > 0 {
			if err := s.cmGW.UpdateConfigMap(ctx, plan.env, target, name, cmds); err != nil {
				slog.Warn("Namespace migration failed to re-apply configmaps", "app", name, "toNamespace", target, "env", plan.envName, "error", err)
				failedEnvs = append(failedEnvs, plan.envName)
				continue
			}
		}
		if err := s.runtimeGW.DeleteWorkload(ctx, plan.env, namespace, name); err != nil {
			slog.Warn("Namespace migration failed to delete old workload", "app", name, "fromNamespace", namespace, "env", plan.envName, "error", err)
			failedEnvs = append(failedEnvs, plan.envName)
			continue
		}
		migratedEnvs = append(migratedEnvs, plan.envName)
	}

	slog.Info("Application namespace migration finished",
		"app", name,
		"fromNamespace", namespace,
		"toNamespace", target,
		"operator", currentUserID,
		"migratedEnvs", migratedEnvs,
		"failedEnvs", failedEnvs,
	)
	return &domain.NamespaceMigrationResult{
		SourceNamespace:      namespace,
		TargetNamespace:      target,
		MigratedEnvironments: migratedEnvs,
		FailedEnvironments:   failedEnvs,
	}, nil
}

// --- IndexService ---

type IndexService struct {
	apps      ApplicationRepository
	pipelines PipelineRepository
}

func NewIndexService(apps ApplicationRepository, pipelines PipelineRepository) *IndexService {
	return &IndexService{apps: apps, pipelines: pipelines}
}

func (s *IndexService) QueryPipelines(ctx context.Context, namespace, appName string) ([]*domain.Pipeline, error) {
	return s.pipelines.Query(ctx, namespace, appName)
}

func (s *IndexService) QueryApplications(ctx context.Context, namespace, name string) ([]*domain.Application, error) {
	return s.apps.Query(ctx, namespace, name)
}

func mapKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
