package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/k8smeta"
)

// --- NamespaceService ---

type NamespaceService struct {
	repo NamespaceRepository
}

func NewNamespaceService(repo NamespaceRepository) *NamespaceService {
	return &NamespaceService{repo: repo}
}

func (s *NamespaceService) GetNamespaces(ctx context.Context) ([]*domain.Namespace, error) {
	return s.repo.FindAll(ctx)
}

func (s *NamespaceService) CreateNamespace(ctx context.Context, name, description string) error {
	if err := k8smeta.CheckResourceName(name); err != nil {
		return err
	}
	existing, err := s.repo.FindByName(ctx, name)
	if err != nil {
		return err
	}
	if existing != nil {
		return apperr.Newf("Namespace already exists: %s", name)
	}
	_, err = s.repo.Save(ctx, &domain.Namespace{Name: name, Description: description})
	return err
}

func (s *NamespaceService) UpdateNamespace(ctx context.Context, name, description string) error {
	ns, err := s.repo.FindByName(ctx, name)
	if err != nil {
		return err
	}
	if ns == nil {
		return apperr.New("Namespace not found")
	}
	ns.Description = description
	_, err = s.repo.Save(ctx, ns)
	return err
}

// --- EnvironmentService ---

type KubernetesValidationRequest struct {
	KubernetesApiServer *domain.KubernetesApiServer `json:"kubernetesApiServer"`
	WorkNamespace       string                      `json:"workNamespace"`
}

type KubernetesValidationResult struct {
	Success bool   `json:"success"`
	Status  string `json:"status"` // VALID, CONNECTION_FAILED, NAMESPACE_MISSING, ERROR
	Message string `json:"message"`
}

type EnvironmentService struct {
	repo      EnvironmentRepository
	gateway   EnvironmentGateway
	pipelines PipelineRepository
	notifier  *Notifier
}

func NewEnvironmentService(
	repo EnvironmentRepository,
	gateway EnvironmentGateway,
	pipelines PipelineRepository,
	notifier *Notifier,
) *EnvironmentService {
	return &EnvironmentService{
		repo:      repo,
		gateway:   gateway,
		pipelines: pipelines,
		notifier:  notifier,
	}
}

func (s *EnvironmentService) GetEnvironments(ctx context.Context) ([]*domain.Environment, error) {
	return s.repo.FindAll(ctx)
}

func (s *EnvironmentService) GetEnvironment(ctx context.Context, name string) (*domain.Environment, error) {
	return s.repo.FindByName(ctx, name)
}

func (s *EnvironmentService) GetEnvironmentByID(ctx context.Context, id string) (*domain.Environment, error) {
	return s.repo.FindByID(ctx, id)
}

func (s *EnvironmentService) CreateEnvironment(ctx context.Context, env *domain.Environment) (*domain.Environment, error) {
	if err := k8smeta.CheckEnvironmentName(env.Name); err != nil {
		return nil, err
	}
	existing, err := s.repo.FindByName(ctx, env.Name)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperr.Newf("Environment already exists: %s", env.Name)
	}
	if err := s.syncSecrets(ctx, env); err != nil {
		return nil, err
	}
	saved, err := s.repo.Save(ctx, env)
	if err != nil {
		return nil, err
	}
	slog.Info("Environment created", "env", saved.Name, "envId", saved.ID, "workNamespace", saved.WorkNamespace)
	s.notifier.NotifyEnvironmentChanged(saved.Name)
	return saved, nil
}

func (s *EnvironmentService) UpdateClusterConfig(ctx context.Context, id string, incoming *domain.Environment) error {
	existing, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return apperr.Newf("Environment with id %s does not exist.", id)
	}
	existing.KubernetesApiServer = incoming.KubernetesApiServer
	existing.WorkNamespace = incoming.WorkNamespace
	existing.BuildStorageClass = incoming.BuildStorageClass
	if err := s.syncSecrets(ctx, existing); err != nil {
		return err
	}
	if _, err := s.repo.Save(ctx, existing); err != nil {
		return err
	}
	slog.Info("Environment cluster config updated", "env", existing.Name, "envId", id, "workNamespace", existing.WorkNamespace)
	s.notifier.NotifyEnvironmentChanged(existing.Name)
	return nil
}

func (s *EnvironmentService) UpdateCredentialConfig(ctx context.Context, id string, incoming *domain.Environment) error {
	existing, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return apperr.Newf("Environment with id %s does not exist.", id)
	}
	existing.ImageRepository = incoming.ImageRepository
	existing.GitCredential = incoming.GitCredential
	if err := s.syncSecrets(ctx, existing); err != nil {
		return err
	}
	if _, err = s.repo.Save(ctx, existing); err != nil {
		return err
	}
	slog.Info("Environment credentials updated", "env", existing.Name, "envId", id)
	return nil
}

func (s *EnvironmentService) DeleteEnvironment(ctx context.Context, id string) error {
	existing, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	var envName string
	if existing != nil {
		envName = existing.Name
		active, err := s.pipelines.ExistsByEnvironmentAndStatusIn(ctx, envName, domain.ActivePipelineStatuses())
		if err != nil {
			return err
		}
		if active {
			return apperr.Newf("Cannot delete environment while an active deployment or canary rollout exists: %s", envName)
		}
	}
	if err := s.repo.DeleteByID(ctx, id); err != nil {
		return err
	}
	slog.Info("Environment deleted", "env", envName, "envId", id)
	s.notifier.NotifyEnvironmentChanged(envName)
	return nil
}

func (s *EnvironmentService) ValidateKubernetes(ctx context.Context, req KubernetesValidationRequest) KubernetesValidationResult {
	if req.KubernetesApiServer == nil || !s.gateway.CanConnect(ctx, req.KubernetesApiServer) {
		return KubernetesValidationResult{
			Success: false,
			Status:  "CONNECTION_FAILED",
			Message: "Unable to connect to Kubernetes API Server",
		}
	}
	if strings.TrimSpace(req.WorkNamespace) == "" {
		return KubernetesValidationResult{Success: true, Status: "VALID", Message: "Connection successful"}
	}
	exists, err := s.gateway.NamespaceExists(ctx, req.KubernetesApiServer, req.WorkNamespace)
	if err != nil {
		return KubernetesValidationResult{Success: false, Status: "ERROR", Message: "Validation failed: " + err.Error()}
	}
	if !exists {
		return KubernetesValidationResult{Success: false, Status: "NAMESPACE_MISSING", Message: "Work namespace does not exist"}
	}
	return KubernetesValidationResult{Success: true, Status: "VALID", Message: "Validation passed"}
}

func (s *EnvironmentService) CreateWorkNamespace(ctx context.Context, req KubernetesValidationRequest) error {
	if err := s.gateway.CreateNamespace(ctx, req.KubernetesApiServer, req.WorkNamespace); err != nil {
		return apperr.Wrap("Failed to create work namespace: "+err.Error(), err)
	}
	return nil
}

func (s *EnvironmentService) ValidateImageRepository(ctx context.Context, repo *domain.ImageRepository) bool {
	return s.gateway.IsImageRepositoryValid(ctx, repo)
}

func (s *EnvironmentService) syncSecrets(ctx context.Context, env *domain.Environment) error {
	if err := s.gateway.SyncImagePullSecret(ctx, env); err != nil {
		return apperr.Wrap("Failed to sync dockerhub secret to namespace "+env.WorkNamespace+": "+err.Error(), err)
	}
	if err := s.gateway.SyncGitCredentialSecret(ctx, env); err != nil {
		return apperr.Wrap("Failed to sync git-credential secret to namespace "+env.WorkNamespace+": "+err.Error(), err)
	}
	return nil
}

// --- DomainService ---

type UpsertDomainCommand struct {
	Host        string                 `json:"host"`
	Description string                 `json:"description"`
	HTTPS       *bool                  `json:"https"`
	CertMode    *domain.DomainCertMode `json:"certMode"`
	CertPEM     string                 `json:"certPem"`
	KeyPEM      string                 `json:"keyPem"`
	Environment string                 `json:"environment"`
}

type DomainService struct {
	domains      DomainRepository
	environments EnvironmentRepository
	applications ApplicationRepository
}

func NewDomainService(
	domains DomainRepository,
	environments EnvironmentRepository,
	applications ApplicationRepository,
) *DomainService {
	return &DomainService{
		domains:      domains,
		environments: environments,
		applications: applications,
	}
}

func (s *DomainService) List(ctx context.Context) ([]*domain.Domain, error) {
	return s.domains.FindAll(ctx)
}

func (s *DomainService) FindForHost(ctx context.Context, fullHost string) (*domain.Domain, error) {
	all, err := s.domains.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	return domain.FindBestDomainMatch(fullHost, all), nil
}

func (s *DomainService) Get(ctx context.Context, id string) (*domain.Domain, error) {
	d, err := s.domains.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, apperr.Newf("Domain not found: %s", id)
	}
	return d, nil
}

func (s *DomainService) Create(ctx context.Context, cmd UpsertDomainCommand) (*domain.Domain, error) {
	host := domain.NormalizeDomainHost(cmd.Host)
	if err := domain.ValidateDomainHost(host); err != nil {
		return nil, err
	}
	exists, err := s.domains.ExistsByHost(ctx, host)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, apperr.Newf("Domain already exists: %s", host)
	}
	envName, err := s.requireValidEnvironment(ctx, cmd.Environment)
	if err != nil {
		return nil, err
	}
	d := &domain.Domain{
		Host:        host,
		Description: cmd.Description,
		Environment: envName,
	}
	if err := applyCertFields(d, cmd); err != nil {
		return nil, err
	}
	saved, err := s.domains.Save(ctx, d)
	if err != nil {
		return nil, err
	}
	slog.Info("Domain created", "domainId", saved.ID, "host", saved.Host, "env", saved.Environment)
	if saved.CertNotAfter != nil {
		if reloaded, err := s.domains.FindByID(ctx, saved.ID); err == nil && reloaded != nil {
			return reloaded, nil
		}
	}
	return saved, nil
}

func (s *DomainService) Update(ctx context.Context, id string, cmd UpsertDomainCommand) (*domain.Domain, error) {
	d, err := s.domains.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, apperr.Newf("Domain not found: %s", id)
	}
	newHost := domain.NormalizeDomainHost(cmd.Host)
	if err := domain.ValidateDomainHost(newHost); err != nil {
		return nil, err
	}
	if newHost != d.Host {
		exists, err := s.domains.ExistsByHost(ctx, newHost)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, apperr.Newf("Domain already exists: %s", newHost)
		}
	}
	envName, err := s.requireValidEnvironment(ctx, cmd.Environment)
	if err != nil {
		return nil, err
	}
	if err := s.rejectRebindingWhileInUse(ctx, d, newHost, envName); err != nil {
		return nil, err
	}
	d.Host = newHost
	d.Description = cmd.Description
	d.Environment = envName
	if err := applyCertFields(d, cmd); err != nil {
		return nil, err
	}
	saved, err := s.domains.Save(ctx, d)
	if err != nil {
		return nil, err
	}
	slog.Info("Domain updated", "domainId", saved.ID, "host", saved.Host, "env", saved.Environment)
	if saved.CertNotAfter != nil {
		if reloaded, err := s.domains.FindByID(ctx, saved.ID); err == nil && reloaded != nil {
			return reloaded, nil
		}
	}
	return saved, nil
}

func (s *DomainService) Delete(ctx context.Context, id string) error {
	d, err := s.domains.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if d == nil {
		return apperr.Newf("Domain not found: %s", id)
	}
	if err := s.domains.DeleteByID(ctx, id); err != nil {
		return err
	}
	slog.Info("Domain deleted", "domainId", id, "host", d.Host, "env", d.Environment)
	return nil
}

func (s *DomainService) requireValidEnvironment(ctx context.Context, envName string) (string, error) {
	trimmed := strings.TrimSpace(envName)
	if trimmed == "" {
		return "", apperr.New("Domain environment is required")
	}
	env, err := s.environments.FindByName(ctx, trimmed)
	if err != nil {
		return "", err
	}
	if env == nil {
		return "", apperr.Newf("Environment not found: %s", trimmed)
	}
	return trimmed, nil
}

func (s *DomainService) rejectRebindingWhileInUse(ctx context.Context, d *domain.Domain, newHost, newEnv string) error {
	if newHost == d.Host && newEnv == d.Environment {
		return nil
	}
	candidates, err := s.domains.FindAll(ctx)
	if err != nil {
		return err
	}
	serviceConfigs, err := s.applications.FindAllServiceConfigs(ctx)
	if err != nil {
		return err
	}
	for _, sc := range serviceConfigs {
		for _, ec := range sc.EnvironmentConfigs {
			if strings.TrimSpace(ec.Host) == "" {
				continue
			}
			governing := domain.FindBestDomainMatch(ec.Host, candidates)
			if governing == nil || governing.ID != d.ID {
				continue
			}
			stillCovered := (ec.Host == newHost || strings.HasSuffix(ec.Host, "."+newHost)) && newEnv == ec.Environment
			if !stillCovered {
				return apperr.Newf("Domain is in use by application %s/%s (host %s, environment %s), remove that host first",
					sc.Namespace, sc.ApplicationName, ec.Host, ec.Environment)
			}
		}
	}
	return nil
}

func applyCertFields(d *domain.Domain, cmd UpsertDomainCommand) error {
	https := cmd.HTTPS != nil && *cmd.HTTPS
	d.HTTPS = https
	if !https {
		d.CertMode = nil
		d.CertPEM = nil
		d.KeyPEM = nil
		d.CertSubject = nil
		d.CertNotAfter = nil
		return nil
	}
	if cmd.CertMode == nil || *cmd.CertMode == "" {
		return apperr.New("Certificate mode is required when HTTPS is enabled")
	}
	mode := *cmd.CertMode
	d.CertMode = &mode
	if mode == domain.DomainCertModeAuto {
		d.CertPEM = nil
		d.KeyPEM = nil
		d.CertSubject = nil
		d.CertNotAfter = nil
		return nil
	}
	// UPLOADED
	hasCert := strings.TrimSpace(cmd.CertPEM) != ""
	hasKey := strings.TrimSpace(cmd.KeyPEM) != ""
	if hasCert != hasKey {
		return apperr.New("Certificate and private key must be provided together")
	}
	if hasCert {
		meta, err := crypto.ParseCertificate(cmd.CertPEM)
		if err != nil {
			return apperr.Wrap(err.Error(), err)
		}
		if err := crypto.ValidatePrivateKey(cmd.KeyPEM); err != nil {
			return apperr.Wrap(err.Error(), err)
		}
		if !crypto.HostMatchesCert(d.Host, meta.DNSNames) {
			return apperr.Newf("Certificate does not match domain, certificate is for: %s", strings.Join(meta.DNSNames, ", "))
		}
		certCopy := cmd.CertPEM
		keyCopy := cmd.KeyPEM
		subjCopy := meta.Subject
		notAfter := meta.NotAfter
		d.CertPEM = &certCopy
		d.KeyPEM = &keyCopy
		d.CertSubject = &subjCopy
		d.CertNotAfter = &notAfter
	} else if d.CertPEM == nil || strings.TrimSpace(*d.CertPEM) == "" {
		return apperr.New("UPLOADED mode requires certificate and private key")
	}
	return nil
}

// --- FeatureService ---

type FeatureService struct {
	cfg *config.Config
}

func NewFeatureService(cfg *config.Config) *FeatureService {
	return &FeatureService{cfg: cfg}
}

func (s *FeatureService) GetFeatures() domain.FeaturesView {
	var ideHost *string
	if s.cfg.Oops.IDE.Enabled {
		host := s.cfg.Oops.IDE.Domain
		ideHost = &host
	}
	return domain.FeaturesView{
		Feishu:        s.cfg.Oops.Feishu.Enabled,
		IDE:           s.cfg.Oops.IDE.Enabled,
		IDEHost:       ideHost,
		IDEHTTPS:      s.cfg.Oops.IDE.Enabled && s.cfg.Oops.IDE.HTTPS,
		ObjectStorage: s.cfg.Oops.ObjectStorage.Enabled,
	}
}
