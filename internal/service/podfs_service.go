package service

import (
	"bytes"
	"context"
	"io"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type PodFileSystemService struct {
	envs    port.EnvironmentRepository
	gateway port.PodFileSystemGateway
	cfg     config.PodFilesystemConfig
}

func NewPodFileSystemService(envs port.EnvironmentRepository, gw port.PodFileSystemGateway, cfg config.PodFilesystemConfig) *PodFileSystemService {
	return &PodFileSystemService{envs: envs, gateway: gw, cfg: cfg}
}

func (s *PodFileSystemService) MaxDownloadSizeBytes() int64 { return s.cfg.MaxDownloadSizeBytes }
func (s *PodFileSystemService) MaxUploadSizeBytes() int64   { return s.cfg.MaxUploadSizeBytes }
func (s *PodFileSystemService) MaxEditSizeBytes() int64     { return s.cfg.MaxEditSizeBytes }

func (s *PodFileSystemService) ResolveEnv(ctx context.Context, envName string) (*domain.Environment, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	return env, nil
}

func (s *PodFileSystemService) ListDirectory(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) ([]port.PodFileEntry, error) {
	return s.gateway.ListDirectory(ctx, env, namespace, podName, container, path)
}

func (s *PodFileSystemService) GetFileSize(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) (int64, error) {
	return s.gateway.GetFileSize(ctx, env, namespace, podName, container, path)
}

func (s *PodFileSystemService) StreamFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string, out io.Writer) error {
	return s.gateway.StreamFile(ctx, env, namespace, podName, container, path, out)
}

func (s *PodFileSystemService) UploadFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string, in io.Reader) error {
	return s.gateway.UploadFile(ctx, env, namespace, podName, container, path, in)
}

func (s *PodFileSystemService) DeletePath(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) error {
	return s.gateway.DeletePath(ctx, env, namespace, podName, container, path)
}

func (s *PodFileSystemService) RenamePath(ctx context.Context, env *domain.Environment, namespace, podName, container, fromPath, toPath string) error {
	return s.gateway.RenamePath(ctx, env, namespace, podName, container, fromPath, toPath)
}

func (s *PodFileSystemService) CreateDirectory(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) error {
	return s.gateway.CreateDirectory(ctx, env, namespace, podName, container, path)
}

func (s *PodFileSystemService) ReadTextFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) (string, error) {
	size, err := s.gateway.GetFileSize(ctx, env, namespace, podName, container, path)
	if err != nil {
		return "", err
	}
	if size > s.cfg.MaxEditSizeBytes {
		return "", bizerr.Newf("File too large to edit: %d bytes (max %d KB)", size, s.cfg.MaxEditSizeBytes/1024)
	}
	var buf bytes.Buffer
	if err := s.gateway.StreamFile(ctx, env, namespace, podName, container, path, &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (s *PodFileSystemService) WriteTextFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path, content string) error {
	raw := []byte(content)
	if int64(len(raw)) > s.cfg.MaxEditSizeBytes {
		return bizerr.Newf("Content too large: %d bytes (max %d KB)", len(raw), s.cfg.MaxEditSizeBytes/1024)
	}
	return s.gateway.UploadFile(ctx, env, namespace, podName, container, path, bytes.NewReader(raw))
}
