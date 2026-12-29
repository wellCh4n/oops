package service

import (
	"context"
	"strings"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type GitBranchService struct {
	apps    port.ApplicationRepository
	envs    port.EnvironmentRepository
	gateway port.GitRepositoryGateway
}

func NewGitBranchService(apps port.ApplicationRepository, envs port.EnvironmentRepository, gw port.GitRepositoryGateway) *GitBranchService {
	return &GitBranchService{apps: apps, envs: envs, gateway: gw}
}

func (s *GitBranchService) ListBranches(ctx context.Context, namespace, appName, envName string) ([]port.GitBranchView, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, appName)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, bizerr.New("Application not found")
	}
	if app.BuildConfig == nil || app.BuildConfig.SourceType != domain.SourceTypeGit {
		return []port.GitBranchView{}, nil
	}
	repo := app.BuildConfig.Repository()
	if strings.TrimSpace(repo) == "" {
		return []port.GitBranchView{}, nil
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	return s.gateway.ListRemoteBranches(ctx, env, repo)
}
