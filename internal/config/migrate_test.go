package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertLegacyYAMLToTOMLFullGoYAML(t *testing.T) {
	t.Setenv("OOPS_S3_ENDPOINT", "http://should-not-be-expanded:9000")

	yamlInput := `
server:
  port: 8081

logging:
  level: debug
  format: json

database:
  dsn: "oops:secret@tcp(localhost:3306)/oops?charset=utf8mb4&parseTime=true&loc=Local"
  max-open-conns: 40
  max-idle-conns: 15
  conn-max-lifetime: 45m

oops:
  admin:
    password: custom-admin-password
  jwt:
    secret: 0123456789abcdef0123456789abcdef
    expiration: 86400000
  crypto:
    secret-key: custom-crypto-key
  ingress:
    cert-resolver: custom-resolver
  pipeline:
    image:
      clone: alpine/git:v2.49.0
      zip: alpine/curl:8.17.0
      push: quay.io/buildah/stable:v1.43.1
      registry-mirrors:
        docker.io: docker.m.daocloud.io
        ghcr.io: ghcr.nju.edu.cn
      unzip-excludes:
        - .git/*
        - "*/.git/*"
    cache:
      enabled: true
      repository: my-cache
      ttl: 72h
  metrics:
    history:
      interval-seconds: 60
      max-range-hours: 48
      backend:
        namespace: ""
        service-name: prom
        port: 9091
    alert:
      enabled: true
      repeat-interval-minutes: 15
      cpu:
        threshold-percent: 85
        sustained-minutes: 5
      memory:
        threshold-percent: 80
        sustained-minutes: 3
  pod-filesystem:
    max-download-size-bytes: 10485760
    max-upload-size-bytes: 20971520
    max-edit-size-bytes: 524288
  feishu:
    enabled: true
    app-id: cli_123
    app-secret: sec_456
    redirect-uri: https://oops.example.com/auth/feishu/callback
    sync-user-deactivation: true
  ide:
    enabled: true
    https: true
    domain: ide.example.com
    image: codercom/code-server:custom
    middlewares:
      - code-server-csp-fix
      - code-server-oss-redirect
  object-storage:
    enabled: true
    endpoint: ${OOPS_S3_ENDPOINT:http://rustfs:9000}
    region: cn-hangzhou
    bucket: my-bucket
    access-key:
    secret-key:
    path-style-access: true
    key-prefix: src
    asset-key-prefix: assets
    asset-base-url: https://cdn.example.com
    upload-url-expiration-seconds: 600
    download-url-expiration-seconds: 1200
    max-file-size-bytes: 104857600
  sandbox:
    images: []
  agent:
    prompt: |
      You are an OOPS assistant.
      Follow cluster policies.
`

	tomlBytes, warnings, err := ConvertLegacyYAMLToTOML([]byte(yamlInput))
	require.NoError(t, err)
	assert.Empty(t, warnings)

	tomlStr := string(tomlBytes)
	assert.Contains(t, tomlStr, `"docker.io" = "docker.m.daocloud.io"`)
	assert.Contains(t, tomlStr, `endpoint = "${OOPS_S3_ENDPOINT:http://rustfs:9000}"`)
	assert.Contains(t, tomlStr, `namespace = ""`)
	assert.Contains(t, tomlStr, `images = []`)
	assert.NotContains(t, tomlStr, `access_key`)

	// Write converted TOML and verify Load() produces identical semantics to Load() on original YAML.
	dir := t.TempDir()
	tomlPath := filepath.Join(dir, "config.toml")
	yamlPath := filepath.Join(dir, "application.yml")
	require.NoError(t, os.WriteFile(tomlPath, tomlBytes, 0o600))
	require.NoError(t, os.WriteFile(yamlPath, []byte(yamlInput), 0o600))

	fromTOML, err := Load(tomlPath)
	require.NoError(t, err)
	fromYAML, err := Load(yamlPath)
	require.NoError(t, err)

	assert.Equal(t, fromYAML, fromTOML)
}

func TestConvertLegacySpringBootYAML(t *testing.T) {
	yamlInput := `
server:
  port: 8080

spring:
  datasource:
    url: jdbc:mysql://db.internal:3306/oops?useSSL=false&serverTimezone=UTC
    username: oops_user
    password: oops_password
  ai:
    mcp:
      server:
        enabled: true

oops:
  admin:
    password: spring-admin-password
  ide:
    enabled: true
    middleware: "mw-a, mw-b"
  unknown-feature:
    foo: bar
`

	tomlBytes, warnings, err := ConvertLegacyYAMLToTOML([]byte(yamlInput))
	require.NoError(t, err)

	assert.Contains(t, warnings, `ignored unsupported YAML key "spring.ai"`)
	assert.Contains(t, warnings, `ignored unsupported YAML key "oops.unknown-feature"`)
	assert.Contains(t, warnings, `converted legacy "spring.datasource" to "database.dsn"`)
	assert.Contains(t, warnings, `converted legacy "oops.ide.middleware" to "ide.middlewares"`)

	dir := t.TempDir()
	tomlPath := filepath.Join(dir, "config.toml")
	require.NoError(t, os.WriteFile(tomlPath, tomlBytes, 0o600))

	cfg, err := Load(tomlPath)
	require.NoError(t, err)
	assert.Equal(t, "spring-admin-password", cfg.Admin.Password)
	assert.Equal(t, []string{"mw-a", "mw-b"}, cfg.IDE.ResolvedMiddlewares())

	mysqlCfg, err := cfg.MySQLConfig()
	require.NoError(t, err)
	assert.Equal(t, "oops_user", mysqlCfg.User)
	assert.Equal(t, "oops_password", mysqlCfg.Passwd)
	assert.Equal(t, "db.internal:3306", mysqlCfg.Addr)
	assert.Equal(t, "oops", mysqlCfg.DBName)
	assert.True(t, mysqlCfg.ParseTime)
	assert.Equal(t, "Local", mysqlCfg.Loc.String())
}

func TestConvertLegacyYAMLOmitsUnconfiguredDefaults(t *testing.T) {
	yamlInput := `
database:
  dsn: "oops:oops@tcp(localhost:3306)/oops?parseTime=true&loc=Local"
oops:
  admin:
    password: my-password
`
	tomlBytes, warnings, err := ConvertLegacyYAMLToTOML([]byte(yamlInput))
	require.NoError(t, err)
	assert.Empty(t, warnings)

	expected := "[database]\ndsn = \"oops:oops@tcp(localhost:3306)/oops?parseTime=true&loc=Local\"\n\n[admin]\npassword = \"my-password\"\n"
	assert.Equal(t, expected, string(tomlBytes))
}
