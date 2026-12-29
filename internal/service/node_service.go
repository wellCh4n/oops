package service

import (
	"context"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type NodeService struct {
	envs    port.EnvironmentRepository
	gateway port.ClusterNodeGateway
}

func NewNodeService(envs port.EnvironmentRepository, gw port.ClusterNodeGateway) *NodeService {
	return &NodeService{envs: envs, gateway: gw}
}

func (s *NodeService) GetNodes(ctx context.Context, envName string) ([]port.NodeStatusView, error) {
	env, err := s.requireEnv(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.gateway.GetNodes(ctx, env)
}

func (s *NodeService) GetNodeMetrics(ctx context.Context, envName string) ([]port.NodeMetricSnapshot, error) {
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
	return s.gateway.SetSchedulable(ctx, env, nodeName, schedulable)
}

func (s *NodeService) requireEnv(ctx context.Context, envName string) (*domain.Environment, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	return env, nil
}

type ServiceAccountService struct {
	envs    port.EnvironmentRepository
	gateway port.ServiceAccountGateway
}

func NewServiceAccountService(envs port.EnvironmentRepository, gw port.ServiceAccountGateway) *ServiceAccountService {
	return &ServiceAccountService{envs: envs, gateway: gw}
}

func (s *ServiceAccountService) ListServiceAccountNames(ctx context.Context, namespace, envName string) ([]string, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	return s.gateway.ListServiceAccountNames(ctx, env, namespace)
}
