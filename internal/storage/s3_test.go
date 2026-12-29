package storage

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

type fakeS3Client struct {
	listedPrefix     string
	listedDelimiter  string
	deletedKey       string
	deletedKeys      []string
	listDirectoryOut *s3.ListObjectsV2Output
	listObjectsOut   *s3.ListObjectsV2Output
}

func (f *fakeS3Client) ListObjectsV2(_ context.Context, params *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	if params.Prefix != nil {
		f.listedPrefix = *params.Prefix
	}
	if params.Delimiter != nil {
		f.listedDelimiter = *params.Delimiter
		if f.listDirectoryOut != nil {
			return f.listDirectoryOut, nil
		}
	}
	if f.listObjectsOut != nil {
		return f.listObjectsOut, nil
	}
	return &s3.ListObjectsV2Output{}, nil
}

func (f *fakeS3Client) DeleteObject(_ context.Context, params *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	if params.Key != nil {
		f.deletedKey = *params.Key
	}
	return &s3.DeleteObjectOutput{}, nil
}

func (f *fakeS3Client) DeleteObjects(_ context.Context, params *s3.DeleteObjectsInput, _ ...func(*s3.Options)) (*s3.DeleteObjectsOutput, error) {
	if params.Delete != nil {
		for _, object := range params.Delete.Objects {
			if object.Key != nil {
				f.deletedKeys = append(f.deletedKeys, *object.Key)
			}
		}
	}
	return &s3.DeleteObjectsOutput{}, nil
}

type fakePresigner struct {
	putURL string
	getURL string
}

func (f *fakePresigner) PresignPutObject(_ context.Context, params *s3.PutObjectInput, _ ...func(*s3.PresignOptions)) (*awsPresignedRequest, error) {
	key := ""
	if params.Key != nil {
		key = *params.Key
	}
	url := f.putURL
	if url == "" {
		url = "https://s3.example/bucket/" + key + "?X-Amz-Signature=abc"
	}
	return &awsPresignedRequest{URL: url}, nil
}

func (f *fakePresigner) PresignGetObject(_ context.Context, params *s3.GetObjectInput, _ ...func(*s3.PresignOptions)) (*awsPresignedRequest, error) {
	if f.getURL != "" {
		return &awsPresignedRequest{URL: f.getURL}, nil
	}
	key := ""
	if params.Key != nil {
		key = *params.Key
	}
	return &awsPresignedRequest{URL: "https://s3.example/bucket/" + key + "?X-Amz-Signature=get"}, nil
}

func enabledStorage() *S3ObjectStorage {
	return &S3ObjectStorage{
		config: config.ObjectStorageConfig{
			Enabled:                      true,
			Endpoint:                     "https://s3.example",
			Region:                       "us-east-1",
			Bucket:                       "oops",
			AccessKey:                    "ak",
			SecretKey:                    "sk",
			PathStyleAccess:              true,
			KeyPrefix:                    "build-sources",
			AssetKeyPrefix:               "oops-assets",
			AssetBaseURL:                 "https://cdn.example/assets",
			UploadURLExpirationSeconds:   900,
			DownloadURLExpirationSeconds: 1800,
			MaxFileSizeBytes:             1024,
		},
		client:    &fakeS3Client{},
		presigner: &fakePresigner{},
		now:       func() time.Time { return time.UnixMilli(1_700_000_000_000) },
	}
}

func TestBuildObjectKeySanitizesFileNameAndUsesPrefix(t *testing.T) {
	storage := enabledStorage()
	key := storage.buildObjectKey("team-a", "api", "My App!.zip")
	if key != "build-sources/team-a/api/1700000000000-My-App-.zip" {
		t.Fatalf("key = %s", key)
	}
}

func TestValidateUploadRequestRejectsNonZipAndOversizedFiles(t *testing.T) {
	if err := validateUploadRequest(domain.ObjectStorageUploadCommand{FileName: "app.tar", FileSize: 10}, 1024); err == nil {
		t.Fatal("expected non-zip rejection")
	}
	if err := validateUploadRequest(domain.ObjectStorageUploadCommand{FileName: "app.zip", FileSize: 0}, 1024); err == nil {
		t.Fatal("expected empty file rejection")
	}
	if err := validateUploadRequest(domain.ObjectStorageUploadCommand{FileName: "app.zip", FileSize: 2048}, 1024); err == nil {
		t.Fatal("expected size limit rejection")
	}
	if err := validateUploadRequest(domain.ObjectStorageUploadCommand{FileName: "app.zip", FileSize: 10}, 1024); err != nil {
		t.Fatalf("valid zip rejected: %v", err)
	}
}

func TestBuildPublicURLPrefersAssetBaseURL(t *testing.T) {
	storage := enabledStorage()
	got := storage.BuildPublicURL("oops-assets/logo.png")
	if got != "https://cdn.example/assets/oops-assets/logo.png" {
		t.Fatalf("public url = %s", got)
	}

	storage.config.AssetBaseURL = ""
	got = storage.BuildPublicURL("/logo.png")
	if got != "https://s3.example/oops/logo.png" {
		t.Fatalf("fallback public url = %s", got)
	}
}

func TestCreateUploadReturnsPresignedPutHeaders(t *testing.T) {
	storage := enabledStorage()
	result, err := storage.CreateUpload(context.Background(), "team-a", "api", domain.ObjectStorageUploadCommand{
		FileName:    "src.zip",
		ContentType: "",
		FileSize:    12,
	})
	if err != nil {
		t.Fatalf("create upload: %v", err)
	}
	if result.Headers["Content-Type"] != "application/zip" {
		t.Fatalf("headers = %#v", result.Headers)
	}
	if !strings.Contains(result.ObjectKey, "build-sources/team-a/api/") {
		t.Fatalf("object key = %s", result.ObjectKey)
	}
	if strings.Contains(result.ObjectURL, "?") {
		t.Fatalf("object url should strip query: %s", result.ObjectURL)
	}
	if result.UploadURL == "" {
		t.Fatal("missing upload url")
	}
}

func TestResolveDownloadURLReturnsDirectHTTPURL(t *testing.T) {
	storage := enabledStorage()
	got, err := storage.ResolveDownloadURL(context.Background(), "https://files.example/src.zip")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got != "https://files.example/src.zip" {
		t.Fatalf("url = %s", got)
	}

	got, err = storage.ResolveDownloadURL(context.Background(), "build-sources/team-a/api/src.zip")
	if err != nil {
		t.Fatalf("presign: %v", err)
	}
	if !strings.Contains(got, "X-Amz-Signature=get") {
		t.Fatalf("presigned get = %s", got)
	}
}

func TestListDirectoryUsesSlashDelimiter(t *testing.T) {
	client := &fakeS3Client{
		listDirectoryOut: &s3.ListObjectsV2Output{
			CommonPrefixes: []types.CommonPrefix{{Prefix: aws.String("oops-assets/images/")}},
			Contents: []types.Object{{
				Key:          aws.String("oops-assets/readme.txt"),
				Size:         aws.Int64(12),
				LastModified: aws.Time(time.Unix(1_700_000_000, 0)),
			}},
		},
	}
	storage := enabledStorage()
	storage.client = client

	listing, err := storage.ListDirectory(context.Background(), "oops-assets/")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if client.listedDelimiter != "/" {
		t.Fatalf("delimiter = %s", client.listedDelimiter)
	}
	if len(listing.Folders) != 1 || listing.Folders[0] != "oops-assets/images/" {
		t.Fatalf("folders = %#v", listing.Folders)
	}
	if len(listing.Files) != 1 || listing.Files[0].Key != "oops-assets/readme.txt" {
		t.Fatalf("files = %#v", listing.Files)
	}
}

func TestDeleteObjectAndDeleteObjects(t *testing.T) {
	client := &fakeS3Client{}
	storage := enabledStorage()
	storage.client = client

	if err := storage.DeleteObject(context.Background(), "oops-assets/a.txt"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if client.deletedKey != "oops-assets/a.txt" {
		t.Fatalf("deleted = %s", client.deletedKey)
	}
	if err := storage.DeleteObjects(context.Background(), []string{"a", "b"}); err != nil {
		t.Fatalf("delete objects: %v", err)
	}
	if len(client.deletedKeys) != 2 {
		t.Fatalf("deleted keys = %#v", client.deletedKeys)
	}
}

func TestDisabledStorageRejectsOperations(t *testing.T) {
	storage := NewS3ObjectStorage(config.ObjectStorageConfig{Enabled: false})
	if storage.IsEnabled() {
		t.Fatal("should be disabled")
	}
	_, err := storage.CreateUpload(context.Background(), "ns", "app", domain.ObjectStorageUploadCommand{FileName: "a.zip", FileSize: 1})
	if err == nil {
		t.Fatal("expected disabled error")
	}
}

func TestNewS3ObjectStorageHonorsPathStyleAndCredentials(t *testing.T) {
	storage := NewS3ObjectStorage(config.ObjectStorageConfig{
		Enabled:         true,
		Endpoint:        "http://127.0.0.1:9000",
		Region:          "us-east-1",
		Bucket:          "oops",
		AccessKey:       "ak",
		SecretKey:       "sk",
		PathStyleAccess: true,
	})
	if storage.client == nil || storage.presigner == nil {
		t.Fatal("expected initialized s3 client")
	}
}
