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

func (s *GitBranchService) ListBranches(ctx context.Context, namespace, appName, envName, commitBranch string) ([]domain.GitBranchView, error) {
	env, repo, ok, err := s.resolveRepository(ctx, namespace, appName, envName)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []domain.GitBranchView{}, nil
	}
	return s.gateway.ListRemoteBranches(ctx, env, repo, commitBranch)
}

func (s *GitBranchService) GetBranchCommit(ctx context.Context, namespace, appName, envName, branch string) (*domain.GitBranchView, error) {
	if strings.TrimSpace(branch) == "" {
		return nil, apperr.New("Branch is required")
	}
	env, repo, ok, err := s.resolveRepository(ctx, namespace, appName, envName)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return s.gateway.GetRemoteBranchCommit(ctx, env, repo, branch)
}

func (s *GitBranchService) resolveRepository(ctx context.Context, namespace, appName, envName string) (*domain.Environment, string, bool, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, appName)
	if err != nil {
		return nil, "", false, err
	}
	if app == nil {
		return nil, "", false, apperr.New("Application not found")
	}
	if app.BuildConfig == nil || app.BuildConfig.SourceType != domain.SourceTypeGit {
		return nil, "", false, nil
	}
	repo := app.BuildConfig.Repository()
	if strings.TrimSpace(repo) == "" {
		return nil, "", false, nil
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, "", false, err
	}
	if env == nil {
		return nil, "", false, apperr.Newf("Environment not found: %s", envName)
	}
	return env, repo, true, nil
}
