package storage

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/port"
)

const maxListedObjects = 5000

var unsafeFileNameChars = regexp.MustCompile(`[^a-zA-Z0-9._-]`)

type objectClient interface {
	ListObjectsV2(ctx context.Context, params *s3.ListObjectsV2Input, optFns ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	DeleteObjects(ctx context.Context, params *s3.DeleteObjectsInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectsOutput, error)
}

type objectPresigner interface {
	PresignPutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.PresignOptions)) (*awsPresignedRequest, error)
	PresignGetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.PresignOptions)) (*awsPresignedRequest, error)
}

// awsPresignedRequest is the subset of v4.PresignedHTTPRequest the storage adapter needs.
type awsPresignedRequest struct {
	URL string
}

type s3PresignerAdapter struct {
	inner *s3.PresignClient
}

func (a s3PresignerAdapter) PresignPutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.PresignOptions)) (*awsPresignedRequest, error) {
	result, err := a.inner.PresignPutObject(ctx, params, optFns...)
	if err != nil {
		return nil, err
	}
	return &awsPresignedRequest{URL: result.URL}, nil
}

func (a s3PresignerAdapter) PresignGetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.PresignOptions)) (*awsPresignedRequest, error) {
	result, err := a.inner.PresignGetObject(ctx, params, optFns...)
	if err != nil {
		return nil, err
	}
	return &awsPresignedRequest{URL: result.URL}, nil
}

// S3ObjectStorage implements port.ObjectStorage against an S3-compatible backend.
type S3ObjectStorage struct {
	config    config.ObjectStorageConfig
	client    objectClient
	presigner objectPresigner
	now       func() time.Time
}

// NewS3ObjectStorage builds an S3-backed object storage adapter from config.
func NewS3ObjectStorage(cfg config.ObjectStorageConfig) *S3ObjectStorage {
	storage := &S3ObjectStorage{
		config: cfg,
		now:    time.Now,
	}
	if !cfg.Enabled {
		return storage
	}
	if strings.TrimSpace(cfg.Bucket) == "" || strings.TrimSpace(cfg.AccessKey) == "" || strings.TrimSpace(cfg.SecretKey) == "" {
		return storage
	}

	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "us-east-1"
	}
	awsCfg := aws.Config{
		Region:      region,
		Credentials: credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
	}
	client := s3.NewFromConfig(awsCfg, func(options *s3.Options) {
		options.UsePathStyle = cfg.PathStyleAccess
		if strings.TrimSpace(cfg.Endpoint) != "" {
			options.BaseEndpoint = aws.String(cfg.Endpoint)
		}
	})
	storage.client = client
	storage.presigner = s3PresignerAdapter{inner: s3.NewPresignClient(client)}
	return storage
}

func (s *S3ObjectStorage) IsEnabled() bool {
	return s.config.Enabled
}

func (s *S3ObjectStorage) CreateUpload(ctx context.Context, namespace, appName string, cmd port.ObjectStorageUploadCommand) (*port.ObjectStorageUploadResult, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	if err := validateUploadRequest(cmd, s.config.MaxFileSizeBytes); err != nil {
		return nil, err
	}
	objectKey := s.buildObjectKey(namespace, appName, cmd.FileName)
	contentType := strings.TrimSpace(cmd.ContentType)
	if contentType == "" {
		contentType = "application/zip"
	}
	return s.presignPut(ctx, objectKey, contentType)
}

func (s *S3ObjectStorage) CreateDownloadURL(ctx context.Context, objectKey string) (string, error) {
	if err := s.ensureEnabled(); err != nil {
		return "", err
	}
	if strings.TrimSpace(objectKey) == "" {
		return "", bizerr.New("Build source object key is required")
	}
	presigner, err := s.getPresigner()
	if err != nil {
		return "", err
	}
	expiration := s.config.DownloadURLExpirationSeconds
	if expiration <= 0 {
		expiration = 1800
	}
	presigned, err := presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.config.Bucket),
		Key:    aws.String(objectKey),
	}, s3.WithPresignExpires(time.Duration(expiration)*time.Second))
	if err != nil {
		return "", bizerr.Wrap("Failed to create download url", err)
	}
	return presigned.URL, nil
}

func (s *S3ObjectStorage) ResolveDownloadURL(ctx context.Context, repository string) (string, error) {
	if strings.TrimSpace(repository) == "" {
		return "", bizerr.New("Build source repository is required")
	}
	if isDirectURL(repository) {
		return repository, nil
	}
	return s.CreateDownloadURL(ctx, repository)
}

func (s *S3ObjectStorage) PresignPut(ctx context.Context, objectKey, contentType string) (*port.ObjectStorageUploadResult, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(objectKey) == "" {
		return nil, bizerr.New("Object key is required")
	}
	resolved := strings.TrimSpace(contentType)
	if resolved == "" {
		resolved = "application/octet-stream"
	}
	return s.presignPut(ctx, objectKey, resolved)
}

func (s *S3ObjectStorage) ListDirectory(ctx context.Context, prefix string) (*port.DirectoryListing, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	listing := &port.DirectoryListing{Folders: []string{}, Files: []port.ObjectSummary{}}
	var continuation *string
	for {
		response, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(s.config.Bucket),
			Prefix:            aws.String(prefix),
			Delimiter:         aws.String("/"),
			ContinuationToken: continuation,
		})
		if err != nil {
			return nil, bizerr.Wrap("Failed to list directory", err)
		}
		for _, commonPrefix := range response.CommonPrefixes {
			if commonPrefix.Prefix != nil {
				listing.Folders = append(listing.Folders, *commonPrefix.Prefix)
			}
		}
		for _, object := range response.Contents {
			listing.Files = append(listing.Files, toObjectSummary(object))
		}
		if response.IsTruncated == nil || !*response.IsTruncated || response.NextContinuationToken == nil {
			break
		}
		continuation = response.NextContinuationToken
	}
	return listing, nil
}

func (s *S3ObjectStorage) ListObjects(ctx context.Context, prefix string) ([]port.ObjectSummary, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	summaries := make([]port.ObjectSummary, 0)
	var continuation *string
	for {
		response, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(s.config.Bucket),
			Prefix:            aws.String(prefix),
			ContinuationToken: continuation,
		})
		if err != nil {
			return nil, bizerr.Wrap("Failed to list objects", err)
		}
		for _, object := range response.Contents {
			summaries = append(summaries, toObjectSummary(object))
			if len(summaries) >= maxListedObjects {
				return summaries, nil
			}
		}
		if response.IsTruncated == nil || !*response.IsTruncated || response.NextContinuationToken == nil {
			break
		}
		continuation = response.NextContinuationToken
	}
	return summaries, nil
}

func (s *S3ObjectStorage) DeleteObject(ctx context.Context, objectKey string) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	if strings.TrimSpace(objectKey) == "" {
		return bizerr.New("Object key is required")
	}
	client, err := s.getClient()
	if err != nil {
		return err
	}
	_, err = client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.config.Bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return bizerr.Wrap("Failed to delete object", err)
	}
	return nil
}

func (s *S3ObjectStorage) DeleteObjects(ctx context.Context, objectKeys []string) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	if len(objectKeys) == 0 {
		return nil
	}
	client, err := s.getClient()
	if err != nil {
		return err
	}
	identifiers := make([]types.ObjectIdentifier, 0, len(objectKeys))
	for _, key := range objectKeys {
		identifiers = append(identifiers, types.ObjectIdentifier{Key: aws.String(key)})
	}
	for start := 0; start < len(identifiers); start += 1000 {
		end := start + 1000
		if end > len(identifiers) {
			end = len(identifiers)
		}
		_, err = client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(s.config.Bucket),
			Delete: &types.Delete{Objects: identifiers[start:end]},
		})
		if err != nil {
			return bizerr.Wrap("Failed to delete objects", err)
		}
	}
	return nil
}

func (s *S3ObjectStorage) BuildPublicURL(objectKey string) string {
	if strings.TrimSpace(objectKey) == "" {
		return ""
	}
	base := strings.TrimSpace(s.config.AssetBaseURL)
	if base == "" {
		base = joinURL(s.config.Endpoint, s.config.Bucket)
	}
	return joinURL(base, objectKey)
}

func (s *S3ObjectStorage) AssetKeyPrefix() string {
	return strings.TrimSpace(s.config.AssetKeyPrefix)
}

func (s *S3ObjectStorage) presignPut(ctx context.Context, objectKey, contentType string) (*port.ObjectStorageUploadResult, error) {
	presigner, err := s.getPresigner()
	if err != nil {
		return nil, err
	}
	expiration := s.config.UploadURLExpirationSeconds
	if expiration <= 0 {
		expiration = 900
	}
	presigned, err := presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.config.Bucket),
		Key:         aws.String(objectKey),
		ContentType: aws.String(contentType),
	}, s3.WithPresignExpires(time.Duration(expiration)*time.Second))
	if err != nil {
		return nil, bizerr.Wrap("Failed to create upload url", err)
	}
	objectURL, err := toObjectURL(presigned.URL)
	if err != nil {
		return nil, err
	}
	return &port.ObjectStorageUploadResult{
		ObjectKey: objectKey,
		ObjectURL: objectURL,
		UploadURL: presigned.URL,
		Headers:   map[string]string{"Content-Type": contentType},
	}, nil
}

func (s *S3ObjectStorage) ensureEnabled() error {
	if !s.config.Enabled {
		return bizerr.New("Build source storage is not configured")
	}
	if strings.TrimSpace(s.config.Bucket) == "" || strings.TrimSpace(s.config.AccessKey) == "" || strings.TrimSpace(s.config.SecretKey) == "" {
		return bizerr.New("Build source storage credentials are incomplete")
	}
	return nil
}

func (s *S3ObjectStorage) getPresigner() (objectPresigner, error) {
	if s.presigner == nil {
		return nil, bizerr.New("Build source storage is not properly initialized")
	}
	return s.presigner, nil
}

func (s *S3ObjectStorage) getClient() (objectClient, error) {
	if s.client == nil {
		return nil, bizerr.New("Object storage is not properly initialized")
	}
	return s.client, nil
}

func (s *S3ObjectStorage) buildObjectKey(namespace, applicationName, fileName string) string {
	prefix := strings.TrimSpace(s.config.KeyPrefix)
	if prefix == "" {
		prefix = "oops-package"
	}
	prefix = strings.Trim(prefix, "/")
	now := time.Now()
	if s.now != nil {
		now = s.now()
	}
	return fmt.Sprintf("%s/%s/%s/%d-%s", prefix, namespace, applicationName, now.UnixMilli(), sanitizeFileName(fileName))
}

func validateUploadRequest(request port.ObjectStorageUploadCommand, maxFileSizeBytes int64) error {
	if strings.TrimSpace(request.FileName) == "" {
		return bizerr.New("File name is required")
	}
	if !strings.HasSuffix(strings.ToLower(request.FileName), ".zip") {
		return bizerr.New("Only zip files are supported")
	}
	if request.FileSize <= 0 {
		return bizerr.New("File size must be greater than 0")
	}
	if maxFileSizeBytes > 0 && request.FileSize > maxFileSizeBytes {
		return bizerr.New("File size exceeds the configured limit")
	}
	return nil
}

func joinURL(base, suffix string) string {
	trimmedBase := strings.TrimRight(base, "/")
	trimmedSuffix := strings.TrimLeft(suffix, "/")
	return trimmedBase + "/" + trimmedSuffix
}

func sanitizeFileName(fileName string) string {
	return unsafeFileNameChars.ReplaceAllString(fileName, "-")
}

func isDirectURL(repository string) bool {
	return strings.HasPrefix(repository, "http://") || strings.HasPrefix(repository, "https://")
}

func toObjectURL(presignedURL string) (string, error) {
	parsed, err := url.Parse(presignedURL)
	if err != nil {
		return "", bizerr.New("Failed to build object url")
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

func toObjectSummary(object types.Object) port.ObjectSummary {
	summary := port.ObjectSummary{}
	if object.Key != nil {
		summary.Key = *object.Key
	}
	if object.Size != nil {
		summary.Size = *object.Size
	}
	if object.LastModified != nil {
		summary.LastModified = *object.LastModified
	}
	return summary
}

var _ port.ObjectStorage = (*S3ObjectStorage)(nil)
