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

func TestLoadWithEnvPlaceholderExpansion(t *testing.T) {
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
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 9090, cfg.Server.Port)
	assert.Equal(t, "http://custom-s3:9000", cfg.Oops.ObjectStorage.Endpoint)
	assert.Equal(t, "default-bucket", cfg.Oops.ObjectStorage.Bucket)
	assert.NoError(t, cfg.ValidatePipelineCache())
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
