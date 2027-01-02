package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMySQLConfigFromNativeDSN(t *testing.T) {
	cfg := Defaults()
	cfg.Database.DSN = "oops:secret@tcp(127.0.0.1:3306)/oops?charset=utf8mb4&parseTime=true&loc=Asia%2FShanghai"

	mysqlCfg, err := cfg.MySQLConfig()
	require.NoError(t, err)
	assert.Equal(t, "oops", mysqlCfg.User)
	assert.Equal(t, "secret", mysqlCfg.Passwd)
	assert.Equal(t, "127.0.0.1:3306", mysqlCfg.Addr)
	assert.Equal(t, "oops", mysqlCfg.DBName)
	assert.True(t, mysqlCfg.ParseTime)
	assert.Equal(t, "Asia/Shanghai", mysqlCfg.Loc.String())
}

func TestMySQLConfigFromNativeDSNDefaultsToLocal(t *testing.T) {
	cfg := Defaults()
	cfg.Database.DSN = "oops:secret@tcp(127.0.0.1:3306)/oops?charset=utf8mb4"

	mysqlCfg, err := cfg.MySQLConfig()
	require.NoError(t, err)
	assert.True(t, mysqlCfg.ParseTime)
	assert.Equal(t, time.Local, mysqlCfg.Loc)
}

func TestMySQLConfigFromLegacyJDBCURLIgnoresServerTimezone(t *testing.T) {
	cfg := Defaults()
	cfg.Spring.Datasource.URL = "jdbc:mysql://mysql:3306/oops?useSSL=false&serverTimezone=UTC&characterEncoding=utf8"
	cfg.Spring.Datasource.Username = "root"
	cfg.Spring.Datasource.Password = "integration"

	mysqlCfg, err := cfg.MySQLConfig()
	require.NoError(t, err)
	assert.Equal(t, "root", mysqlCfg.User)
	assert.Equal(t, "integration", mysqlCfg.Passwd)
	assert.Equal(t, "mysql:3306", mysqlCfg.Addr)
	assert.Equal(t, "oops", mysqlCfg.DBName)
	assert.True(t, mysqlCfg.ParseTime)
	assert.Equal(t, time.Local, mysqlCfg.Loc)
}

func TestLoadTOMLFullConfig(t *testing.T) {
	t.Setenv("TEST_OOPS_S3", "http://custom-s3:9000")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `
[server]
port = 9090

[logging]
level = "debug"
format = "json"

[database]
dsn = "oops:oops@tcp(localhost:3306)/oops?parseTime=true&loc=Local"
max_open_conns = 40
max_idle_conns = 15
conn_max_lifetime = "45m"

[admin]
password = "secret-admin"

[jwt]
secret = "0123456789abcdef0123456789abcdef"
expiration = 86_400_000

[crypto]
secret_key = "crypto-secret"

[ingress]
cert_resolver = "my-resolver"

[pipeline.image]
clone = "alpine/git:custom"
zip = "alpine/curl:custom"
push = "quay.io/buildah/stable:custom"
unzip_excludes = [".git/*"]

[pipeline.image.registry_mirrors]
"docker.io" = "docker.m.daocloud.io"

[pipeline.cache]
enabled = true
repository = "custom-cache"
ttl = "72h"

[metrics.history]
interval_seconds = 60
max_range_hours = 48

[metrics.history.backend]
namespace = "obs"
service_name = "prom"
port = 9091

[metrics.alert]
enabled = true
repeat_interval_minutes = 15

[metrics.alert.cpu]
threshold_percent = 85
sustained_minutes = 5

[metrics.alert.memory]
threshold_percent = 80
sustained_minutes = 3

[pod_filesystem]
max_download_size_bytes = 10_485_760
max_upload_size_bytes = 20_971_520
max_edit_size_bytes = 524_288

[feishu]
enabled = true
app_id = "cli_123"
app_secret = "sec_456"
redirect_uri = "https://oops.example.com/auth/feishu/callback"
sync_user_deactivation = true

[ide]
enabled = true
https = true
domain = "ide.example.com"
image = "codercom/code-server:custom"
middlewares = ["m1", "m2"]

[object_storage]
enabled = true
endpoint = "${TEST_OOPS_S3:http://fallback:9000}"
region = "cn-hangzhou"
bucket = "${UNSET_BUCKET_VAR:default-bucket}"
access_key = "ak"
secret_key = "sk"
path_style_access = true
key_prefix = "src"
asset_key_prefix = "assets"
asset_base_url = "https://cdn.example.com"
upload_url_expiration_seconds = 600
download_url_expiration_seconds = 1200
max_file_size_bytes = 104_857_600

[sandbox]
images = ["golang:1.25"]

[agent]
prompt = """
line 1
line 2
"""
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.False(t, IsLegacyYAMLPath(path))
	assert.Equal(t, 9090, cfg.Server.Port)
	assert.Equal(t, slog.LevelDebug, cfg.Logging.SlogLevel())
	assert.Equal(t, "json", cfg.Logging.ResolvedFormat())
	assert.Equal(t, 40, cfg.Database.MaxOpenConns)
	assert.Equal(t, 15, cfg.Database.MaxIdleConns)
	assert.Equal(t, 45*time.Minute, cfg.ConnMaxLifetimeDuration())
	assert.Equal(t, "secret-admin", cfg.Admin.Password)
	assert.Equal(t, int64(86400000), cfg.JWT.Expiration)
	assert.Equal(t, "crypto-secret", cfg.Crypto.SecretKey)
	assert.Equal(t, "my-resolver", cfg.Ingress.CertResolver)
	assert.Equal(t, "alpine/git:custom", cfg.Pipeline.Image.Clone)
	assert.Equal(t, []string{".git/*"}, cfg.Pipeline.Image.UnzipExcludes)
	assert.Equal(t, map[string]string{"docker.io": "docker.m.daocloud.io"}, cfg.Pipeline.Image.RegistryMirrors)
	assert.True(t, cfg.Pipeline.Cache.Enabled)
	assert.Equal(t, "custom-cache", cfg.Pipeline.Cache.Repository)
	assert.Equal(t, "72h", cfg.Pipeline.Cache.TTL)
	assert.NoError(t, cfg.ValidatePipelineCache())
	assert.Equal(t, 60, cfg.Metrics.History.IntervalSeconds)
	assert.Equal(t, "obs", cfg.Metrics.History.Backend.Namespace)
	assert.True(t, cfg.Metrics.Alert.Enabled)
	assert.Equal(t, 85, cfg.Metrics.Alert.CPU.ThresholdPercent)
	assert.Equal(t, 80, cfg.Metrics.Alert.Memory.ThresholdPercent)
	assert.Equal(t, int64(10485760), cfg.PodFilesystem.MaxDownloadSizeBytes)
	assert.True(t, cfg.Feishu.Enabled)
	assert.True(t, cfg.Feishu.SyncUserDeactivation)
	assert.True(t, cfg.IDE.Enabled)
	assert.Equal(t, []string{"m1", "m2"}, cfg.IDE.ResolvedMiddlewares())
	assert.Equal(t, "http://custom-s3:9000", cfg.ObjectStorage.Endpoint)
	assert.Equal(t, "default-bucket", cfg.ObjectStorage.Bucket)
	assert.True(t, cfg.ObjectStorage.PathStyleAccess)
	assert.Equal(t, []string{"golang:1.25"}, cfg.Sandbox.Images)
	assert.Equal(t, "line 1\nline 2\n", cfg.Agent.Prompt)
}

func TestLoadTOMLPreservesDefaultsAndAllowsExplicitEmptyLists(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `
[database]
dsn = "oops:oops@tcp(localhost:3306)/oops?parseTime=true&loc=Local"

[sandbox]
images = []
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 8080, cfg.Server.Port)
	assert.Equal(t, "admin123", cfg.Admin.Password)
	assert.Equal(t, "alpine/git:v2.49.0", cfg.Pipeline.Image.Clone)
	assert.NotEmpty(t, cfg.Pipeline.Image.UnzipExcludes)
	assert.Equal(t, "monitoring", cfg.Metrics.History.Backend.Namespace)
	assert.Empty(t, cfg.Sandbox.Images)
}

func TestLoadTOMLRejectsUnknownFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `
[database]
dsn = "oops:oops@tcp(localhost:3306)/oops"
max-open-conns = 25
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	_, err := Load(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "max-open-conns")
}

func TestLoadTOMLRejectsLegacySpringAndOopsSections(t *testing.T) {
	for _, snippet := range []string{
		"[oops.admin]\npassword = \"x\"\n",
		"[spring.datasource]\nurl = \"jdbc:mysql://localhost:3306/oops\"\n",
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		require.NoError(t, os.WriteFile(path, []byte(snippet), 0o600))
		_, err := Load(path)
		require.Error(t, err)
	}
}

func TestLoadLegacyYAMLWithEnvPlaceholderExpansion(t *testing.T) {
	t.Setenv("TEST_OOPS_S3", "http://custom-s3:9000")
	dir := t.TempDir()
	path := filepath.Join(dir, "application.yml")
	content := `
server:
  port: 9090
database:
  dsn: "oops:oops@tcp(localhost:3306)/oops?parseTime=true&loc=Local"
oops:
  object-storage:
    enabled: true
    endpoint: ${TEST_OOPS_S3:http://fallback:9000}
    bucket: ${UNSET_BUCKET_VAR:default-bucket}
  pipeline:
    cache:
      enabled: true
      repository: oops-build-cache
      ttl: 168h
  ide:
    middleware: "m1, m2"
spring:
  ai:
    mcp:
      server:
        enabled: true
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.True(t, IsLegacyYAMLPath(path))
	assert.Equal(t, 9090, cfg.Server.Port)
	assert.Equal(t, "http://custom-s3:9000", cfg.ObjectStorage.Endpoint)
	assert.Equal(t, "default-bucket", cfg.ObjectStorage.Bucket)
	assert.Equal(t, []string{"m1", "m2"}, cfg.IDE.ResolvedMiddlewares())
	assert.NoError(t, cfg.ValidatePipelineCache())
}

func TestLoadLegacySpringBootYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "application.yaml")
	content := `
spring:
  datasource:
    url: jdbc:mysql://db.internal:3306/oops?useSSL=false&serverTimezone=UTC
    username: oops_user
    password: oops_password
oops:
  admin:
    password: legacy-admin-password
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.True(t, IsLegacyYAMLPath(path))
	assert.Equal(t, "legacy-admin-password", cfg.Admin.Password)

	mysqlCfg, err := cfg.MySQLConfig()
	require.NoError(t, err)
	assert.Equal(t, "oops_user", mysqlCfg.User)
	assert.Equal(t, "oops_password", mysqlCfg.Passwd)
	assert.Equal(t, "db.internal:3306", mysqlCfg.Addr)
	assert.Equal(t, "oops", mysqlCfg.DBName)
}

func TestResolvePathPrefersTOMLOverYAML(t *testing.T) {
	origWD, err := os.Getwd()
	require.NoError(t, err)
	tmp := t.TempDir()
	require.NoError(t, os.Chdir(tmp))
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	t.Setenv("OOPS_CONFIG", "")
	t.Setenv("SPRING_CONFIG_LOCATION", "")

	require.NoError(t, os.MkdirAll("config", 0o755))
	require.NoError(t, os.WriteFile("config/application.yml", []byte("server:\n  port: 8080\n"), 0o600))
	assert.Equal(t, "./config/application.yml", ResolvePath(""))

	require.NoError(t, os.WriteFile("config/config.toml", []byte("[server]\nport = 8080\n"), 0o600))
	assert.Equal(t, "./config/config.toml", ResolvePath(""))

	explicit := filepath.Join(tmp, "custom.yml")
	require.NoError(t, os.WriteFile(explicit, []byte("server:\n  port: 8080\n"), 0o600))
	assert.Equal(t, explicit, ResolvePath(explicit))
}

func TestCheckedInTOMLConfigsParseStrictly(t *testing.T) {
	paths := []string{
		filepath.Join("..", "..", "config", "config.toml.example"),
		filepath.Join("..", "..", "docker", "config.toml.example"),
		filepath.Join("..", "..", "tests", "integration", "config.toml"),
	}
	for _, p := range paths {
		t.Run(p, func(t *testing.T) {
			cfg, err := Load(p)
			require.NoError(t, err)
			assert.Equal(t, 8080, cfg.Server.Port)
			_, err = cfg.MySQLConfig()
			require.NoError(t, err)
			require.NoError(t, cfg.ValidatePipelineCache())
		})
	}
}

func TestLoggingConfigParsing(t *testing.T) {
	assert.Equal(t, slog.LevelInfo, Defaults().Logging.SlogLevel())
	assert.Equal(t, "text", Defaults().Logging.ResolvedFormat())

	assert.Equal(t, slog.LevelDebug, (LoggingConfig{Level: "DEBUG"}).SlogLevel())
	assert.Equal(t, slog.LevelWarn, (LoggingConfig{Level: "warning"}).SlogLevel())
	assert.Equal(t, slog.LevelError, (LoggingConfig{Level: "error"}).SlogLevel())
	assert.Equal(t, slog.LevelInfo, (LoggingConfig{Level: "unknown"}).SlogLevel())
	assert.Equal(t, "json", (LoggingConfig{Format: "JSON"}).ResolvedFormat())
	assert.Equal(t, "text", (LoggingConfig{Format: "invalid"}).ResolvedFormat())
}
