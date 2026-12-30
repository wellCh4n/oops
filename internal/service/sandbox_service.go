package service

import (
	"context"
	"log/slog"
	"regexp"
	"sort"
	"strings"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
)

var sandboxEnvNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type SandboxResourceSpec struct {
	Request string `json:"request"`
	Limit   string `json:"limit"`
}

type SandboxExecutionRequest struct {
	Environment             string               `json:"environment"`
	Image                   string               `json:"image"`
	Commands                []string             `json:"commands"`
	TimeoutSeconds          *int                 `json:"timeoutSeconds"`
	TTLSecondsAfterFinished *int                 `json:"ttlSecondsAfterFinished"`
	CPU                     *SandboxResourceSpec `json:"cpu"`
	Memory                  *SandboxResourceSpec `json:"memory"`
	Env                     map[string]string    `json:"env"`
}

type SandboxInstanceCreateRequest struct {
	Environment         string               `json:"environment"`
	Image               string               `json:"image"`
	Name                string               `json:"name"`
	CPU                 *SandboxResourceSpec `json:"cpu"`
	Memory              *SandboxResourceSpec `json:"memory"`
	Env                 map[string]string    `json:"env"`
	UseDefaultKeepalive *bool                `json:"useDefaultKeepalive"`
}

type SandboxInstanceExecRequest struct {
	Command        string `json:"command"`
	TimeoutSeconds *int   `json:"timeoutSeconds"`
}

type SandboxTerminalTarget struct {
	Environment *domain.Environment
	Namespace   string
	PodName     string
}

type SandboxService struct {
	envs    EnvironmentRepository
	gateway SandboxExecutionGateway
	users   *UserService
	cfg     config.SandboxConfig
}

func NewSandboxService(envs EnvironmentRepository, gw SandboxExecutionGateway, users *UserService, cfg config.SandboxConfig) *SandboxService {
	return &SandboxService{envs: envs, gateway: gw, users: users, cfg: cfg}
}

func (s *SandboxService) ListRuntimes() []string {
	out := make([]string, 0, len(s.cfg.Images)+2)
	for _, b := range domain.BuiltinSandboxRuntimes() {
		out = append(out, b.Key)
	}
	out = append(out, s.cfg.Images...)
	sort.Strings(out)
	return out
}

func (s *SandboxService) Execute(ctx context.Context, req SandboxExecutionRequest, callerUserID string) (*domain.SandboxExecutionResult, error) {
	env, spec, err := s.prepareExecution(ctx, req, callerUserID)
	if err != nil {
		return nil, err
	}
	slog.Info("Sandbox execution started", "env", env.Name, "image", spec.Image, "operator", callerUserID)
	return s.gateway.Execute(ctx, env, spec)
}

func (s *SandboxService) StreamExecution(ctx context.Context, req SandboxExecutionRequest, callerUserID string, sink domain.EventStreamSink) error {
	env, spec, err := s.prepareExecution(ctx, req, callerUserID)
	if err != nil {
		return err
	}
	slog.Info("Sandbox streaming execution started", "env", env.Name, "image", spec.Image, "operator", callerUserID)
	if starter, ok := sink.(interface{ Start() }); ok {
		starter.Start()
	}
	return s.gateway.Stream(ctx, env, spec, sink)
}

func (s *SandboxService) prepareExecution(ctx context.Context, req SandboxExecutionRequest, callerUserID string) (*domain.Environment, domain.SandboxJobSpec, error) {
	envName := strings.TrimSpace(req.Environment)
	image := strings.TrimSpace(req.Image)
	if envName == "" {
		return nil, domain.SandboxJobSpec{}, apperr.New("environment is required")
	}
	if image == "" {
		return nil, domain.SandboxJobSpec{}, apperr.New("image is required")
	}
	if len(req.Commands) == 0 {
		return nil, domain.SandboxJobSpec{}, apperr.New("commands is required and must contain at least one command")
	}
	trimmed := make([]string, 0, len(req.Commands))
	for _, c := range req.Commands {
		if t := strings.TrimSpace(c); t != "" {
			trimmed = append(trimmed, t)
		}
	}
	if len(trimmed) == 0 {
		return nil, domain.SandboxJobSpec{}, apperr.New("commands must contain at least one non-blank command")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, domain.SandboxJobSpec{}, err
	}
	if env == nil {
		return nil, domain.SandboxJobSpec{}, apperr.Newf("Environment not found: %s", envName)
	}
	timeout, err := positiveOrDefault(req.TimeoutSeconds, 300, "timeoutSeconds")
	if err != nil {
		return nil, domain.SandboxJobSpec{}, err
	}
	ttl, err := nonNegativeOrDefault(req.TTLSecondsAfterFinished, 60, "ttlSecondsAfterFinished")
	if err != nil {
		return nil, domain.SandboxJobSpec{}, err
	}
	sanitizedEnv, err := sanitizeSandboxEnv(req.Env)
	if err != nil {
		return nil, domain.SandboxJobSpec{}, err
	}
	cpuReq, cpuLim := "100m", "1"
	if req.CPU != nil {
		if t := strings.TrimSpace(req.CPU.Request); t != "" {
			cpuReq = t
		}
		if t := strings.TrimSpace(req.CPU.Limit); t != "" {
			cpuLim = t
		}
	}
	memReq, memLim := "128Mi", "512Mi"
	if req.Memory != nil {
		if t := strings.TrimSpace(req.Memory.Request); t != "" {
			memReq = t
		}
		if t := strings.TrimSpace(req.Memory.Limit); t != "" {
			memLim = t
		}
	}
	return env, domain.SandboxJobSpec{
		Image:                   image,
		Command:                 strings.Join(trimmed, "\n"),
		TimeoutSeconds:          timeout,
		TTLSecondsAfterFinished: ttl,
		CPURequest:              cpuReq,
		CPULimit:                cpuLim,
		MemoryRequest:           memReq,
		MemoryLimit:             memLim,
		Env:                     sanitizedEnv,
		CreatedByUserID:         callerUserID,
	}, nil
}

func (s *SandboxService) CreateInstance(ctx context.Context, req SandboxInstanceCreateRequest, callerUserID string) (*domain.SandboxInstance, error) {
	envName := strings.TrimSpace(req.Environment)
	image := strings.TrimSpace(req.Image)
	if envName == "" {
		return nil, apperr.New("environment is required")
	}
	if image == "" {
		return nil, apperr.New("image is required")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, apperr.Newf("Environment not found: %s", envName)
	}
	if strings.TrimSpace(env.WorkNamespace) == "" {
		return nil, apperr.Newf("Environment has no work namespace configured: %s", envName)
	}
	sandboxID := crypto.NewNanoID()
	name := strings.TrimSpace(req.Name)
	resolvedName := name
	if resolvedName == "" {
		resolvedName = sandboxID
	} else {
		existing, err := s.gateway.ListPersistent(ctx, env, callerUserID, "")
		if err != nil {
			return nil, err
		}
		for _, item := range existing {
			if item.Name == resolvedName {
				return nil, apperr.Newf("Sandbox name already exists: %s", resolvedName)
			}
		}
	}
	sanitizedEnv, err := sanitizeSandboxEnv(req.Env)
	if err != nil {
		return nil, err
	}
	var cpuReq, cpuLim, memReq, memLim string
	if req.CPU != nil {
		cpuReq = strings.TrimSpace(req.CPU.Request)
		cpuLim = strings.TrimSpace(req.CPU.Limit)
	}
	if req.Memory != nil {
		memReq = strings.TrimSpace(req.Memory.Request)
		memLim = strings.TrimSpace(req.Memory.Limit)
	}
	keepalive := req.UseDefaultKeepalive == nil || *req.UseDefaultKeepalive
	inst, err := s.gateway.CreatePersistent(ctx, env, domain.PersistentSandboxSpec{
		SandboxID:           sandboxID,
		Name:                resolvedName,
		Image:               image,
		CPURequest:          cpuReq,
		CPULimit:            cpuLim,
		MemoryRequest:       memReq,
		MemoryLimit:         memLim,
		Env:                 sanitizedEnv,
		CreatedByUserID:     callerUserID,
		UseDefaultKeepalive: keepalive,
	})
	if err != nil {
		return nil, err
	}
	slog.Info("Sandbox instance created", "sandboxId", sandboxID, "name", resolvedName, "env", env.Name, "image", image, "operator", callerUserID)
	return inst, nil
}

func (s *SandboxService) ListInstances(ctx context.Context, envName, image string) ([]domain.SandboxInstance, error) {
	resolvedEnv := strings.TrimSpace(envName)
	resolvedImg := strings.TrimSpace(image)
	var items []domain.SandboxInstance
	if resolvedEnv != "" {
		env, err := s.envs.FindByName(ctx, resolvedEnv)
		if err != nil {
			return nil, err
		}
		if env == nil {
			return nil, apperr.Newf("Environment not found: %s", resolvedEnv)
		}
		if strings.TrimSpace(env.WorkNamespace) == "" {
			return []domain.SandboxInstance{}, nil
		}
		items, err = s.gateway.ListPersistent(ctx, env, "", resolvedImg)
		if err != nil {
			return nil, err
		}
	} else {
		envs, err := s.envs.FindAll(ctx)
		if err != nil {
			return nil, err
		}
		for _, env := range envs {
			if strings.TrimSpace(env.WorkNamespace) == "" {
				continue
			}
			part, err := s.gateway.ListPersistent(ctx, env, "", resolvedImg)
			if err != nil {
				slog.Warn("Failed to list persistent sandboxes for environment", "env", env.Name, "error", err)
				continue
			}
			items = append(items, part...)
		}
	}
	return s.resolveCreatorNames(ctx, items), nil
}

func (s *SandboxService) GetInstance(ctx context.Context, sandboxID string) (*domain.SandboxInstance, error) {
	_, inst, err := s.findInstance(ctx, sandboxID)
	if err != nil {
		return nil, err
	}
	resolved := s.resolveCreatorNames(ctx, []domain.SandboxInstance{*inst})
	return &resolved[0], nil
}

func (s *SandboxService) DeleteInstance(ctx context.Context, sandboxID string) error {
	env, _, err := s.findInstance(ctx, sandboxID)
	if err != nil {
		return err
	}
	if err := s.gateway.DeletePersistent(ctx, env, sandboxID); err != nil {
		return err
	}
	slog.Info("Sandbox instance deleted", "sandboxId", sandboxID, "env", env.Name)
	return nil
}

func (s *SandboxService) ExecInstance(ctx context.Context, sandboxID string, req SandboxInstanceExecRequest) (*domain.SandboxExecutionResult, error) {
	env, cmd, timeout, err := s.prepareInstanceExec(ctx, sandboxID, req)
	if err != nil {
		return nil, err
	}
	return s.gateway.ExecInstance(ctx, env, sandboxID, cmd, timeout)
}

func (s *SandboxService) StreamExecInstance(ctx context.Context, sandboxID string, req SandboxInstanceExecRequest, sink domain.EventStreamSink) error {
	env, cmd, timeout, err := s.prepareInstanceExec(ctx, sandboxID, req)
	if err != nil {
		return err
	}
	if starter, ok := sink.(interface{ Start() }); ok {
		starter.Start()
	}
	return s.gateway.StreamExecInstance(ctx, env, sandboxID, cmd, timeout, sink)
}

func (s *SandboxService) ResolveTerminalTarget(ctx context.Context, sandboxID string) (*SandboxTerminalTarget, error) {
	env, inst, err := s.findInstance(ctx, sandboxID)
	if err != nil {
		return nil, err
	}
	if inst.Status != domain.SandboxStatusRunning {
		return nil, apperr.Newf("Sandbox is not running: %s", inst.Status)
	}
	return &SandboxTerminalTarget{
		Environment: env,
		Namespace:   env.WorkNamespace,
		PodName:     "oops-sandbox-" + sandboxID + "-0",
	}, nil
}

func (s *SandboxService) prepareInstanceExec(ctx context.Context, sandboxID string, req SandboxInstanceExecRequest) (*domain.Environment, string, int, error) {
	cmd := strings.TrimSpace(req.Command)
	if cmd == "" {
		return nil, "", 0, apperr.New("command is required")
	}
	env, inst, err := s.findInstance(ctx, sandboxID)
	if err != nil {
		return nil, "", 0, err
	}
	if inst.Status != domain.SandboxStatusRunning {
		return nil, "", 0, apperr.Newf("Sandbox is not running: %s", inst.Status)
	}
	timeout, err := positiveOrDefault(req.TimeoutSeconds, 300, "timeoutSeconds")
	if err != nil {
		return nil, "", 0, err
	}
	return env, cmd, timeout, nil
}

func (s *SandboxService) findInstance(ctx context.Context, sandboxID string) (*domain.Environment, *domain.SandboxInstance, error) {
	if strings.TrimSpace(sandboxID) == "" {
		return nil, nil, apperr.New("Sandbox id is required")
	}
	envs, err := s.envs.FindAll(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, env := range envs {
		if strings.TrimSpace(env.WorkNamespace) == "" {
			continue
		}
		inst, err := s.gateway.FindPersistent(ctx, env, sandboxID)
		if err != nil || inst == nil {
			continue
		}
		return env, inst, nil
	}
	return nil, nil, apperr.Newf("Sandbox not found: %s", sandboxID)
}

func (s *SandboxService) resolveCreatorNames(ctx context.Context, items []domain.SandboxInstance) []domain.SandboxInstance {
	if len(items) == 0 {
		return []domain.SandboxInstance{}
	}
	idSet := make(map[string]struct{})
	for _, item := range items {
		if strings.TrimSpace(item.CreatedBy) != "" {
			idSet[item.CreatedBy] = struct{}{}
		}
	}
	names, _ := s.users.GetUsernameMapByIDs(ctx, mapKeys(idSet))
	for i := range items {
		if n, ok := names[items[i].CreatedBy]; ok {
			items[i].CreatedByName = n
		}
	}
	return items
}

func positiveOrDefault(v *int, fallback int, field string) (int, error) {
	if v == nil {
		return fallback, nil
	}
	if *v <= 0 {
		return 0, apperr.Newf("%s must be positive", field)
	}
	return *v, nil
}

func nonNegativeOrDefault(v *int, fallback int, field string) (int, error) {
	if v == nil {
		return fallback, nil
	}
	if *v < 0 {
		return 0, apperr.Newf("%s must be non-negative", field)
	}
	return *v, nil
}

func sanitizeSandboxEnv(env map[string]string) (map[string]string, error) {
	if len(env) == 0 {
		return map[string]string{}, nil
	}
	out := make(map[string]string, len(env))
	for k, v := range env {
		name := strings.TrimSpace(k)
		if name == "" {
			continue
		}
		if !sandboxEnvNameRe.MatchString(name) {
			return nil, apperr.Newf("Invalid env var name: %s (must match [A-Za-z_][A-Za-z0-9_]*)", name)
		}
		out[name] = v
	}
	return out, nil
}
