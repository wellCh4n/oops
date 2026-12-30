package service

import (
	"context"
	"log/slog"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
)

type IDEService struct {
	enabled bool
	envs    EnvironmentRepository
	apps    ApplicationRepository
	gateway IDEGateway
}

func NewIDEService(enabled bool, envs EnvironmentRepository, apps ApplicationRepository, gw IDEGateway) *IDEService {
	return &IDEService{enabled: enabled, envs: envs, apps: apps, gateway: gw}
}

func (s *IDEService) IsEnabled() bool { return s.enabled }

func (s *IDEService) GetDefaultConfig(ctx context.Context, envName string) (*domain.IDEConfig, error) {
	if !s.enabled {
		return nil, apperr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return nil, err
	}
	return s.gateway.GetDefaultIDEConfig(ctx, env)
}

func (s *IDEService) Create(ctx context.Context, namespace, appName, envName string, cmd domain.CreateIDECommand) (string, error) {
	if !s.enabled {
		return "", apperr.New("IDE feature is disabled")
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
		return "", apperr.New("IDE is only supported for GIT source applications")
	}
	var buildCfg *domain.ApplicationBuildConfig
	if app != nil {
		buildCfg = app.BuildConfig
	}
	id, err := s.gateway.Create(ctx, namespace, appName, env, app, buildCfg, cmd)
	if err != nil {
		return "", err
	}
	slog.Info("IDE instance created", "namespace", namespace, "app", appName, "env", envName, "ide", id)
	return id, nil
}

func (s *IDEService) Delete(ctx context.Context, name, envName string) error {
	if !s.enabled {
		return apperr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return err
	}
	if err := s.gateway.Delete(ctx, env, name); err != nil {
		return err
	}
	slog.Info("IDE instance deleted", "env", envName, "ide", name)
	return nil
}

func (s *IDEService) List(ctx context.Context, appName, envName string) ([]domain.IDEView, error) {
	if !s.enabled {
		return nil, apperr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return []domain.IDEView{}, err
	}
	return s.gateway.List(ctx, env, appName)
}
