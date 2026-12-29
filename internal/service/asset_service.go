package service

import (
	"context"
	"mime"
	"path/filepath"
	"strings"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

type StaticAssetService struct {
	storage ObjectStorage
	cfg     config.ObjectStorageConfig
}

func NewStaticAssetService(storage ObjectStorage, cfg config.ObjectStorageConfig) *StaticAssetService {
	return &StaticAssetService{storage: storage, cfg: cfg}
}

func (s *StaticAssetService) List(ctx context.Context, path string) ([]domain.AssetEntry, error) {
	dirPrefix, err := s.dirPrefix(path)
	if err != nil {
		return nil, err
	}
	listing, err := s.storage.ListDirectory(ctx, dirPrefix)
	if err != nil {
		return nil, err
	}
	entries := make([]domain.AssetEntry, 0, len(listing.Folders)+len(listing.Files))
	for _, folder := range listing.Folders {
		entries = append(entries, domain.AssetEntry{
			Type: "FOLDER",
			Name: lastSegment(folder),
			Key:  folder,
		})
	}
	for _, f := range listing.Files {
		if f.Key == dirPrefix || strings.HasSuffix(f.Key, "/") {
			continue
		}
		name := lastSegment(f.Key)
		ct := guessContentType(name)
		pubURL := s.storage.BuildPublicURL(f.Key)
		var pubPtr *string
		if pubURL != "" {
			pubPtr = &pubURL
		}
		signedURL, _ := s.storage.CreateDownloadURL(ctx, f.Key)
		var signedPtr *string
		if signedURL != "" {
			signedPtr = &signedURL
		}
		lm := f.LastModified
		entries = append(entries, domain.AssetEntry{
			Type:         "FILE",
			Name:         name,
			Key:          f.Key,
			Size:         f.Size,
			LastModified: &lm,
			ContentType:  &ct,
			PublicURL:    pubPtr,
			SignedURL:    signedPtr,
		})
	}
	return entries, nil
}

func (s *StaticAssetService) CreateUploadURL(ctx context.Context, path, fileName, contentType string, fileSize int64) (*domain.ObjectStorageUploadResult, error) {
	if strings.TrimSpace(fileName) == "" {
		return nil, apperr.New("File name is required")
	}
	if fileSize <= 0 {
		return nil, apperr.New("File size must be greater than 0")
	}
	if s.cfg.MaxFileSizeBytes > 0 && fileSize > s.cfg.MaxFileSizeBytes {
		return nil, apperr.New("File size exceeds the configured limit")
	}
	dirPrefix, err := s.dirPrefix(path)
	if err != nil {
		return nil, err
	}
	cleanName := strings.TrimLeft(strings.TrimSpace(fileName), "/")
	if cleanName == "" || strings.HasSuffix(cleanName, "/") || strings.Contains(cleanName, "..") {
		return nil, apperr.New("Invalid file name")
	}
	resolvedCT := normalizeMediaType(mime.TypeByExtension(filepath.Ext(cleanName)))
	if resolvedCT == "" {
		resolvedCT = strings.TrimSpace(contentType)
	}
	if resolvedCT == "" {
		resolvedCT = "application/octet-stream"
	}
	return s.storage.PresignPut(ctx, dirPrefix+cleanName, resolvedCT)
}

func (s *StaticAssetService) Delete(ctx context.Context, key string) error {
	prefix := s.assetPrefix() + "/"
	if strings.TrimSpace(key) == "" || !strings.HasPrefix(key, prefix) || strings.Contains(key, "..") {
		return apperr.New("Invalid asset key")
	}
	if strings.HasSuffix(key, "/") {
		objs, err := s.storage.ListObjects(ctx, key)
		if err != nil {
			return err
		}
		if len(objs) == 0 {
			return s.storage.DeleteObject(ctx, key)
		}
		keys := make([]string, 0, len(objs))
		for _, o := range objs {
			keys = append(keys, o.Key)
		}
		return s.storage.DeleteObjects(ctx, keys)
	}
	return s.storage.DeleteObject(ctx, key)
}

func (s *StaticAssetService) assetPrefix() string {
	p := strings.Trim(strings.TrimSpace(s.cfg.AssetKeyPrefix), "/")
	if p == "" {
		return "oops-assets"
	}
	return p
}

func (s *StaticAssetService) dirPrefix(raw string) (string, error) {
	trimmed := strings.Trim(strings.TrimSpace(raw), "/")
	if strings.Contains(trimmed, "..") {
		return "", apperr.New("Invalid path")
	}
	if trimmed == "" {
		return s.assetPrefix() + "/", nil
	}
	return s.assetPrefix() + "/" + trimmed + "/", nil
}

func lastSegment(key string) string {
	stripped := strings.TrimSuffix(key, "/")
	idx := strings.LastIndex(stripped, "/")
	if idx < 0 {
		return stripped
	}
	return stripped[idx+1:]
}

func guessContentType(name string) string {
	if ct := normalizeMediaType(mime.TypeByExtension(filepath.Ext(name))); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

func normalizeMediaType(ct string) string {
	if ct == "" {
		return ""
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil || mediaType == "" {
		return ct
	}
	return mediaType
}
