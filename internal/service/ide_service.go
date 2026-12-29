package service

import (
	"context"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type IDEService struct {
	enabled bool
	envs    port.EnvironmentRepository
	apps    port.ApplicationRepository
	gateway port.IDEGateway
}

func NewIDEService(enabled bool, envs port.EnvironmentRepository, apps port.ApplicationRepository, gw port.IDEGateway) *IDEService {
	return &IDEService{enabled: enabled, envs: envs, apps: apps, gateway: gw}
}

func (s *IDEService) IsEnabled() bool { return s.enabled }

func (s *IDEService) GetDefaultConfig(ctx context.Context, envName string) (*port.IDEConfig, error) {
	if !s.enabled {
		return nil, bizerr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return nil, err
	}
	return s.gateway.GetDefaultIDEConfig(ctx, env)
}

func (s *IDEService) Create(ctx context.Context, namespace, appName, envName string, cmd port.CreateIDECommand) (string, error) {
	if !s.enabled {
		return "", bizerr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return "", err
	}
	app, err := s.apps.FindAggregate(ctx, namespace, appName)
	if err != nil {
		return "", err
	}
	if app != nil && app.SourceType() != domain.SourceTypeGit {
		return "", bizerr.New("IDE is only supported for GIT source applications")
	}
	var buildCfg *domain.ApplicationBuildConfig
	if app != nil {
		buildCfg = app.BuildConfig
	}
	return s.gateway.Create(ctx, namespace, appName, env, app, buildCfg, cmd)
}

func (s *IDEService) Delete(ctx context.Context, name, envName string) error {
	if !s.enabled {
		return bizerr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return err
	}
	return s.gateway.Delete(ctx, env, name)
}

func (s *IDEService) List(ctx context.Context, appName, envName string) ([]port.IDEView, error) {
	if !s.enabled {
		return nil, bizerr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return []port.IDEView{}, err
	}
	return s.gateway.List(ctx, env, appName)
}
