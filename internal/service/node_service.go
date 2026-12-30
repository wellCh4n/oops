package service

import (
	"context"
	"log/slog"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
)

type NodeService struct {
	envs    EnvironmentRepository
	gateway ClusterNodeGateway
}

func NewNodeService(envs EnvironmentRepository, gw ClusterNodeGateway) *NodeService {
	return &NodeService{envs: envs, gateway: gw}
}

func (s *NodeService) GetNodes(ctx context.Context, envName string) ([]domain.NodeStatusView, error) {
	env, err := s.requireEnv(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.gateway.GetNodes(ctx, env)
}

func (s *NodeService) GetNodeMetrics(ctx context.Context, envName string) ([]domain.NodeMetricSnapshot, error) {
	env, err := s.requireEnv(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.gateway.GetNodeMetrics(ctx, env)
}

func (s *NodeService) SetSchedulable(ctx context.Context, envName, nodeName string, schedulable bool) error {
	env, err := s.requireEnv(ctx, envName)
	if err != nil {
		return err
	}
	if err := s.gateway.SetSchedulable(ctx, env, nodeName, schedulable); err != nil {
		return err
	}
	slog.Info("Cluster node schedulable updated", "env", envName, "node", nodeName, "schedulable", schedulable)
	return nil
}

func (s *NodeService) requireEnv(ctx context.Context, envName string) (*domain.Environment, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, apperr.Newf("Environment not found: %s", envName)
	}
	return env, nil
}

type ServiceAccountService struct {
	envs    EnvironmentRepository
	gateway ServiceAccountGateway
}

func NewServiceAccountService(envs EnvironmentRepository, gw ServiceAccountGateway) *ServiceAccountService {
	return &ServiceAccountService{envs: envs, gateway: gw}
}

func (s *ServiceAccountService) ListServiceAccountNames(ctx context.Context, namespace, envName string) ([]string, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, apperr.Newf("Environment not found: %s", envName)
	}
	return s.gateway.ListServiceAccountNames(ctx, env, namespace)
}
