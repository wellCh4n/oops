package httpapi

import (
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

type pageResponse[T any] struct {
	Total      int64 `json:"total"`
	Data       []T   `json:"data"`
	Size       int   `json:"size"`
	TotalPages int   `json:"totalPages"`
}

func convertPage[S any, T any](page domain.PageResult[S], convert func(S) T) pageResponse[T] {
	data := make([]T, 0, len(page.Data))
	for _, item := range page.Data {
		data = append(data, convert(item))
	}
	return pageResponse[T]{
		Total:      page.Total,
		Data:       data,
		Size:       page.Size,
		TotalPages: page.TotalPages,
	}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token    string          `json:"token"`
	ID       string          `json:"id"`
	Username string          `json:"username"`
	Role     domain.UserRole `json:"role"`
}

type userResponse struct {
	ID          string          `json:"id"`
	CreatedTime LocalTimestamp  `json:"createdTime"`
	Username    string          `json:"username"`
	Email       string          `json:"email"`
	Password    string          `json:"password,omitempty"`
	Role        domain.UserRole `json:"role"`
	AccessToken *string         `json:"accessToken"`
	Enabled     bool            `json:"enabled"`
}

func newUserResponse(user *domain.User, includeAccessToken bool) userResponse {
	if user == nil {
		return userResponse{}
	}
	var token *string
	if includeAccessToken {
		token = user.AccessToken
	}
	return userResponse{
		ID:          user.ID,
		CreatedTime: NewLocalTimestamp(user.CreatedTime),
		Username:    user.Username,
		Email:       user.Email,
		Role:        user.Role,
		AccessToken: token,
		Enabled:     user.Enabled,
	}
}

type namespaceResponse struct {
	ID          string         `json:"id"`
	CreatedTime LocalTimestamp `json:"createdTime"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
}

func newNamespaceResponse(ns *domain.Namespace) namespaceResponse {
	if ns == nil {
		return namespaceResponse{}
	}
	return namespaceResponse{
		ID:          ns.ID,
		CreatedTime: NewLocalTimestamp(ns.CreatedTime),
		Name:        ns.Name,
		Description: ns.Description,
	}
}

type kubernetesAPIServerResponse struct {
	URL   string  `json:"url"`
	Token *string `json:"token"`
}

type imageRepositoryResponse struct {
	URL      string  `json:"url"`
	Username string  `json:"username"`
	Password *string `json:"password"`
}

type environmentResponse struct {
	ID                  string                       `json:"id"`
	Name                string                       `json:"name"`
	KubernetesAPIServer *kubernetesAPIServerResponse `json:"kubernetesApiServer"`
	WorkNamespace       string                       `json:"workNamespace"`
	BuildStorageClass   string                       `json:"buildStorageClass"`
	ImageRepository     *imageRepositoryResponse     `json:"imageRepository"`
	GitCredential       *domain.GitCredential        `json:"gitCredential"`
}

func newEnvironmentResponse(env *domain.Environment, redacted bool) *environmentResponse {
	if env == nil {
		return nil
	}
	resp := &environmentResponse{
		ID:                env.ID,
		Name:              env.Name,
		WorkNamespace:     env.WorkNamespace,
		BuildStorageClass: env.BuildStorageClass,
	}
	if env.KubernetesApiServer != nil {
		view := &kubernetesAPIServerResponse{URL: env.KubernetesApiServer.URL}
		if !redacted {
			token := env.KubernetesApiServer.Token
			view.Token = &token
		}
		resp.KubernetesAPIServer = view
	}
	if env.ImageRepository != nil {
		view := &imageRepositoryResponse{
			URL:      env.ImageRepository.URL,
			Username: env.ImageRepository.Username,
		}
		if !redacted {
			password := env.ImageRepository.Password
			view.Password = &password
		}
		resp.ImageRepository = view
	}
	if !redacted {
		resp.GitCredential = env.GitCredential
	}
	return resp
}

type domainResponse struct {
	ID              string                 `json:"id"`
	Host            string                 `json:"host"`
	Description     string                 `json:"description"`
	HTTPS           bool                   `json:"https"`
	CertMode        *domain.DomainCertMode `json:"certMode"`
	HasUploadedCert bool                   `json:"hasUploadedCert"`
	CertSubject     *string                `json:"certSubject"`
	CertNotAfter    *LocalTimestamp        `json:"certNotAfter"`
	CreatedTime     LocalTimestamp         `json:"createdTime"`
	Environment     string                 `json:"environment"`
}

func newDomainResponse(d *domain.Domain) domainResponse {
	if d == nil {
		return domainResponse{}
	}
	hasCert := d.CertPEM != nil && strings.TrimSpace(*d.CertPEM) != ""
	return domainResponse{
		ID:              d.ID,
		Host:            d.Host,
		Description:     d.Description,
		HTTPS:           d.HTTPS,
		CertMode:        d.CertMode,
		HasUploadedCert: hasCert,
		CertSubject:     d.CertSubject,
		CertNotAfter:    NewLocalTimestampPtr(d.CertNotAfter),
		CreatedTime:     NewLocalTimestamp(d.CreatedTime),
		Environment:     d.Environment,
	}
}

type applicationResponse struct {
	ID                string                       `json:"id"`
	CreatedTime       LocalTimestamp               `json:"createdTime"`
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

func newApplicationResponse(view service.ApplicationView) applicationResponse {
	collaborators := view.Collaborators
	if collaborators == nil {
		collaborators = []string{}
	}
	names := view.CollaboratorNames
	if names == nil {
		names = map[string]string{}
	}
	return applicationResponse{
		ID:                view.ID,
		CreatedTime:       NewLocalTimestamp(view.CreatedTime),
		Name:              view.Name,
		Description:       view.Description,
		Icon:              view.Icon,
		Namespace:         view.Namespace,
		Owner:             view.Owner,
		OwnerName:         view.OwnerName,
		Collaborators:     collaborators,
		CollaboratorNames: names,
		SourceType:        view.SourceType,
	}
}

type applicationIndexResponse struct {
	ID            string                           `json:"id"`
	CreatedTime   LocalTimestamp                   `json:"createdTime"`
	Name          string                           `json:"name"`
	Description   string                           `json:"description"`
	Icon          *string                          `json:"icon"`
	Namespace     string                           `json:"namespace"`
	Owner         string                           `json:"owner"`
	BuildConfig   *buildConfigResponse             `json:"buildConfig"`
	RuntimeSpec   *runtimeSpecResponse             `json:"runtimeSpec"`
	ServiceConfig *serviceConfigResponse           `json:"serviceConfig"`
	ExpertConfig  *expertConfigResponse            `json:"expertConfig"`
	Environments  []environmentBindingResponse     `json:"environments"`
	Collaborators []domain.ApplicationCollaborator `json:"collaborators"`
}

func newApplicationIndexResponse(app *domain.Application) applicationIndexResponse {
	if app == nil {
		return applicationIndexResponse{}
	}
	envs := make([]environmentBindingResponse, 0, len(app.Environments))
	for _, binding := range app.Environments {
		envs = append(envs, newEnvironmentBindingResponse(binding))
	}
	return applicationIndexResponse{
		ID:            app.ID,
		CreatedTime:   NewLocalTimestamp(app.CreatedTime),
		Name:          app.Name,
		Description:   app.Description,
		Icon:          app.Icon,
		Namespace:     app.Namespace,
		Owner:         app.Owner,
		BuildConfig:   newBuildConfigResponse(app.BuildConfig),
		RuntimeSpec:   newRuntimeSpecResponse(app.RuntimeSpec),
		ServiceConfig: newServiceConfigResponse(app.ServiceConfig),
		ExpertConfig:  newExpertConfigResponse(app.ExpertConfig),
		Environments:  envs,
		Collaborators: app.Collaborators,
	}
}

type buildConfigResponse struct {
	ID                 string                          `json:"id"`
	CreatedTime        LocalTimestamp                  `json:"createdTime"`
	Namespace          string                          `json:"namespace"`
	ApplicationName    string                          `json:"applicationName"`
	SourceType         domain.ApplicationSourceType    `json:"sourceType"`
	Repository         string                          `json:"repository"`
	Image              string                          `json:"image"`
	DockerFileConfig   *domain.DockerFileConfig        `json:"dockerFileConfig"`
	BuildImage         string                          `json:"buildImage"`
	EnvironmentConfigs []domain.BuildEnvironmentConfig `json:"environmentConfigs"`
}

func newBuildConfigResponse(cfg *domain.ApplicationBuildConfig) *buildConfigResponse {
	if cfg == nil {
		return nil
	}
	sourceType := cfg.SourceType
	if sourceType == "" {
		sourceType = domain.SourceTypeGit
	}
	return &buildConfigResponse{
		ID:                 cfg.ID,
		CreatedTime:        NewLocalTimestamp(cfg.CreatedTime),
		Namespace:          cfg.Namespace,
		ApplicationName:    cfg.ApplicationName,
		SourceType:         sourceType,
		Repository:         cfg.Repository(),
		Image:              cfg.Image(),
		DockerFileConfig:   cfg.DockerFileConfig,
		BuildImage:         cfg.BuildImage,
		EnvironmentConfigs: cfg.EnvironmentConfigs,
	}
}

type runtimeSpecResponse struct {
	ID                 string                            `json:"id"`
	CreatedTime        LocalTimestamp                    `json:"createdTime"`
	Namespace          string                            `json:"namespace"`
	ApplicationName    string                            `json:"applicationName"`
	EnvironmentConfigs []domain.RuntimeEnvironmentConfig `json:"environmentConfigs"`
	HealthCheck        *domain.HealthCheck               `json:"healthCheck"`
}

func newRuntimeSpecResponse(spec *domain.ApplicationRuntimeSpec) *runtimeSpecResponse {
	if spec == nil {
		return nil
	}
	return &runtimeSpecResponse{
		ID:                 spec.ID,
		CreatedTime:        NewLocalTimestamp(spec.CreatedTime),
		Namespace:          spec.Namespace,
		ApplicationName:    spec.ApplicationName,
		EnvironmentConfigs: spec.EnvironmentConfigs,
		HealthCheck:        spec.HealthCheck,
	}
}

type expertConfigResponse struct {
	ID                 string                           `json:"id"`
	CreatedTime        LocalTimestamp                   `json:"createdTime"`
	Namespace          string                           `json:"namespace"`
	ApplicationName    string                           `json:"applicationName"`
	EnvironmentConfigs []domain.ExpertEnvironmentConfig `json:"environmentConfigs"`
}

func newExpertConfigResponse(cfg *domain.ApplicationExpertConfig) *expertConfigResponse {
	if cfg == nil {
		return nil
	}
	return &expertConfigResponse{
		ID:                 cfg.ID,
		CreatedTime:        NewLocalTimestamp(cfg.CreatedTime),
		Namespace:          cfg.Namespace,
		ApplicationName:    cfg.ApplicationName,
		EnvironmentConfigs: cfg.EnvironmentConfigs,
	}
}

type environmentBindingResponse struct {
	ID              string         `json:"id"`
	CreatedTime     LocalTimestamp `json:"createdTime"`
	Namespace       string         `json:"namespace"`
	ApplicationName string         `json:"applicationName"`
	Environment     string         `json:"environment"`
}

func newEnvironmentBindingResponse(binding domain.ApplicationEnvironment) environmentBindingResponse {
	return environmentBindingResponse{
		ID:              binding.ID,
		CreatedTime:     NewLocalTimestamp(binding.CreatedTime),
		Namespace:       binding.Namespace,
		ApplicationName: binding.ApplicationName,
		Environment:     binding.Environment,
	}
}

type serviceEnvironmentConfigResponse struct {
	Environment          string  `json:"environment"`
	Host                 string  `json:"host"`
	HTTPS                *bool   `json:"https"`
	BasicAuthEnabled     *bool   `json:"basicAuthEnabled"`
	BasicAuthUsername    string  `json:"basicAuthUsername"`
	BasicAuthPassword    *string `json:"basicAuthPassword"`
	BasicAuthPasswordSet bool    `json:"basicAuthPasswordSet"`
}

type serviceConfigResponse struct {
	ID                 string                             `json:"id"`
	CreatedTime        LocalTimestamp                     `json:"createdTime"`
	Namespace          string                             `json:"namespace"`
	ApplicationName    string                             `json:"applicationName"`
	Port               *int                               `json:"port"`
	InternalPorts      []int                              `json:"internalPorts"`
	EnvironmentConfigs []serviceEnvironmentConfigResponse `json:"environmentConfigs"`
}

func newServiceConfigResponse(cfg *domain.ApplicationServiceConfig) *serviceConfigResponse {
	if cfg == nil {
		return nil
	}
	envs := make([]serviceEnvironmentConfigResponse, 0, len(cfg.EnvironmentConfigs))
	for _, item := range cfg.EnvironmentConfigs {
		envs = append(envs, serviceEnvironmentConfigResponse{
			Environment:          item.Environment,
			Host:                 item.Host,
			HTTPS:                item.HTTPS,
			BasicAuthEnabled:     item.BasicAuthEnabled,
			BasicAuthUsername:    item.BasicAuthUsername,
			BasicAuthPassword:    nil,
			BasicAuthPasswordSet: strings.TrimSpace(item.BasicAuthPasswordHash) != "",
		})
	}
	return &serviceConfigResponse{
		ID:                 cfg.ID,
		CreatedTime:        NewLocalTimestamp(cfg.CreatedTime),
		Namespace:          cfg.Namespace,
		ApplicationName:    cfg.ApplicationName,
		Port:               cfg.Port,
		InternalPorts:      cfg.InternalPorts,
		EnvironmentConfigs: envs,
	}
}

type pipelineResponse struct {
	ID                     string                       `json:"id"`
	CreatedTime            LocalTimestamp               `json:"createdTime"`
	FinishedTime           *LocalTimestamp              `json:"finishedTime"`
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

func newPipelineResponse(view service.PipelineView) pipelineResponse {
	return pipelineResponse{
		ID:                     view.ID,
		CreatedTime:            NewLocalTimestamp(view.CreatedTime),
		FinishedTime:           NewLocalTimestampPtr(view.FinishedTime),
		Namespace:              view.Namespace,
		ApplicationName:        view.ApplicationName,
		Name:                   view.Name,
		Status:                 view.Status,
		Artifact:               view.Artifact,
		Environment:            view.Environment,
		PublishType:            view.PublishType,
		PublishConfig:          view.PublishConfig,
		BuildConfig:            view.BuildConfig,
		DeployMode:             view.DeployMode,
		RolloutStrategy:        view.RolloutStrategy,
		RolloutState:           view.RolloutState,
		OperatorID:             view.OperatorID,
		OperatorName:           view.OperatorName,
		Message:                view.Message,
		TriggerType:            view.TriggerType,
		RollbackFromPipelineID: view.RollbackFromPipelineID,
		ApplicationIcon:        view.ApplicationIcon,
		CanStop:                view.CanStop,
		CanAdjustRollout:       view.CanAdjustRollout,
		RolloutActive:          view.RolloutActive,
	}
}

func newPipelineIndexResponse(p *domain.Pipeline) pipelineResponse {
	if p == nil {
		return pipelineResponse{}
	}
	return pipelineResponse{
		ID:                     p.ID,
		CreatedTime:            NewLocalTimestamp(p.CreatedTime),
		FinishedTime:           NewLocalTimestampPtr(p.FinishedTime),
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
		Message:                p.Message,
		TriggerType:            p.TriggerType,
		RollbackFromPipelineID: p.RollbackFromPipelineID,
		CanStop:                p.CanUserStop(),
		CanAdjustRollout:       p.CanAdjustRollout(),
		RolloutActive:          p.IsRolloutActive(),
	}
}

type activeDeploymentResponse struct {
	Namespace       string                `json:"namespace"`
	ApplicationName string                `json:"applicationName"`
	PipelineID      string                `json:"pipelineId"`
	Environment     string                `json:"environment"`
	Status          domain.PipelineStatus `json:"status"`
	CreatedTime     LocalTimestamp        `json:"createdTime"`
}

func newActiveDeploymentResponse(view service.ActiveDeploymentView) activeDeploymentResponse {
	return activeDeploymentResponse{
		Namespace:       view.Namespace,
		ApplicationName: view.ApplicationName,
		PipelineID:      view.PipelineID,
		Environment:     view.Environment,
		Status:          view.Status,
		CreatedTime:     NewLocalTimestamp(view.CreatedTime),
	}
}

type createUserRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type updateUserRequest struct {
	Role     domain.UserRole `json:"role"`
	Email    string          `json:"email"`
	Password string          `json:"password"`
	Enabled  *bool           `json:"enabled"`
}

type updateMyProfileRequest struct {
	Email string `json:"email"`
}

type changePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

type namespaceMigrationRequest struct {
	TargetNamespace string `json:"targetNamespace"`
}

type pipelineQueryRequest struct {
	Namespace       string `json:"namespace"`
	ApplicationName string `json:"applicationName"`
}

type applicationQueryRequest struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
}

type assetUploadRequest struct {
	Path        string `json:"path"`
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	FileSize    int64  `json:"fileSize"`
}

type fileContentResponse struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type fileSaveRequest struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type fileRenameRequest struct {
	FromPath string `json:"fromPath"`
	ToPath   string `json:"toPath"`
}

type directoryCreateRequest struct {
	Path string `json:"path"`
}

type rolloutAdjustRequest struct {
	TargetReplicas *int `json:"targetReplicas"`
}

type sandboxExecutionRequest struct {
	Environment             string                       `json:"environment"`
	Image                   string                       `json:"image"`
	Commands                []string                     `json:"commands"`
	TimeoutSeconds          *int                         `json:"timeoutSeconds"`
	TTLSecondsAfterFinished *int                         `json:"ttlSecondsAfterFinished"`
	CPU                     *service.SandboxResourceSpec `json:"cpu"`
	Memory                  *service.SandboxResourceSpec `json:"memory"`
	Env                     map[string]string            `json:"env"`
	Stream                  *bool                        `json:"stream"`
}

func (r sandboxExecutionRequest) toService() service.SandboxExecutionRequest {
	return service.SandboxExecutionRequest{
		Environment:             r.Environment,
		Image:                   r.Image,
		Commands:                r.Commands,
		TimeoutSeconds:          r.TimeoutSeconds,
		TTLSecondsAfterFinished: r.TTLSecondsAfterFinished,
		CPU:                     r.CPU,
		Memory:                  r.Memory,
		Env:                     r.Env,
	}
}

type sandboxInstanceExecRequest struct {
	Command        string `json:"command"`
	TimeoutSeconds *int   `json:"timeoutSeconds"`
	Stream         *bool  `json:"stream"`
}

func parseOptionalInstant(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, trimmed)
		if err != nil {
			return nil, err
		}
	}
	return &parsed, nil
}
