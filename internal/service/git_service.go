package service

import (
	"context"
	"strings"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
)

type GitBranchService struct {
	apps    ApplicationRepository
	envs    EnvironmentRepository
	gateway GitRepositoryGateway
}

func NewGitBranchService(apps ApplicationRepository, envs EnvironmentRepository, gw GitRepositoryGateway) *GitBranchService {
	return &GitBranchService{apps: apps, envs: envs, gateway: gw}
}

func (s *GitBranchService) ListBranches(ctx context.Context, namespace, appName, envName string) ([]domain.GitBranchView, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, appName)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, apperr.New("Application not found")
	}
	if app.BuildConfig == nil || app.BuildConfig.SourceType != domain.SourceTypeGit {
		return []domain.GitBranchView{}, nil
	}
	repo := app.BuildConfig.Repository()
	if strings.TrimSpace(repo) == "" {
		return []domain.GitBranchView{}, nil
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, apperr.Newf("Environment not found: %s", envName)
	}
	return s.gateway.ListRemoteBranches(ctx, env, repo)
}
