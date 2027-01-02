package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

// Config represents the complete OOPS backend configuration loaded from config.toml
// (or a legacy application.yml file for backward compatibility).
type Config struct {
	Server        ServerConfig        `toml:"server" yaml:"server"`
	Logging       LoggingConfig       `toml:"logging" yaml:"logging"`
	Database      DatabaseConfig      `toml:"database" yaml:"database"`
	Admin         AdminConfig         `toml:"admin" yaml:"admin"`
	Pipeline      PipelineConfig      `toml:"pipeline" yaml:"pipeline"`
	Metrics       MetricsConfig       `toml:"metrics" yaml:"metrics"`
	PodFilesystem PodFilesystemConfig `toml:"pod_filesystem" yaml:"pod-filesystem"`
	Ingress       IngressConfig       `toml:"ingress" yaml:"ingress"`
	Crypto        CryptoConfig        `toml:"crypto" yaml:"crypto"`
	JWT           JWTConfig           `toml:"jwt" yaml:"jwt"`
	Feishu        FeishuConfig        `toml:"feishu" yaml:"feishu"`
	IDE           IDEConfig           `toml:"ide" yaml:"ide"`
	ObjectStorage ObjectStorageConfig `toml:"object_storage" yaml:"object-storage"`
	Sandbox       SandboxConfig       `toml:"sandbox" yaml:"sandbox"`
	Agent         AgentConfig         `toml:"agent" yaml:"agent"`

	// Spring provides backward-compatible reading of legacy Spring Boot application.yml files.
	// It is intentionally excluded from TOML decoding.
	Spring SpringCompatConfig `toml:"-" yaml:"spring"`
}

// legacyYAMLConfig preserves backward compatibility with application.yml files
// (both the legacy Spring Boot layout and the Go YAML layout using the top-level `oops:` block).
type legacyYAMLConfig struct {
	Server   ServerConfig       `yaml:"server"`
	Logging  LoggingConfig      `yaml:"logging"`
	Database DatabaseConfig     `yaml:"database"`
	Spring   SpringCompatConfig `yaml:"spring"`
	Oops     legacyOopsYAML     `yaml:"oops"`
}

type legacyOopsYAML struct {
	Admin         AdminConfig         `yaml:"admin"`
	Pipeline      PipelineConfig      `yaml:"pipeline"`
	Metrics       MetricsConfig       `yaml:"metrics"`
	PodFilesystem PodFilesystemConfig `yaml:"pod-filesystem"`
	Ingress       IngressConfig       `yaml:"ingress"`
	Crypto        CryptoConfig        `yaml:"crypto"`
	JWT           JWTConfig           `yaml:"jwt"`
	Feishu        FeishuConfig        `yaml:"feishu"`
	IDE           IDEConfig           `yaml:"ide"`
	ObjectStorage ObjectStorageConfig `yaml:"object-storage"`
	Sandbox       SandboxConfig       `yaml:"sandbox"`
	Agent         AgentConfig         `yaml:"agent"`
}

type ServerConfig struct {
	Port int `toml:"port" yaml:"port"`
}

type LoggingConfig struct {
	Level  string `toml:"level" yaml:"level"`
	Format string `toml:"format" yaml:"format"`
}

func (c LoggingConfig) SlogLevel() slog.Level {
	switch strings.ToLower(strings.TrimSpace(c.Level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func (c LoggingConfig) ResolvedFormat() string {
	if strings.EqualFold(strings.TrimSpace(c.Format), "json") {
		return "json"
	}
	return "text"
}

type DatabaseConfig struct {
	// DSN is a standard go-sql-driver/mysql DSN, e.g.:
	//   oops:oops@tcp(localhost:3306)/oops?charset=utf8mb4&parseTime=true&loc=Local
	// Timezone handling is configured purely on the driver via `loc=...` (just like JDBC's serverTimezone).
	DSN             string `toml:"dsn" yaml:"dsn"`
	MaxOpenConns    int    `toml:"max_open_conns" yaml:"max-open-conns"`
	MaxIdleConns    int    `toml:"max_idle_conns" yaml:"max-idle-conns"`
	ConnMaxLifetime string `toml:"conn_max_lifetime" yaml:"conn-max-lifetime"`
}

type SpringCompatConfig struct {
	Datasource struct {
		URL      string `yaml:"url"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
	} `yaml:"datasource"`
}

type AdminConfig struct {
	Password string `toml:"password" yaml:"password"`
}

type PipelineConfig struct {
	Image PipelineImageConfig `toml:"image" yaml:"image"`
	Cache PipelineCacheConfig `toml:"cache" yaml:"cache"`
}

type PipelineImageConfig struct {
	Clone           string            `toml:"clone" yaml:"clone"`
	Zip             string            `toml:"zip" yaml:"zip"`
	Push            string            `toml:"push" yaml:"push"`
	RegistryMirrors map[string]string `toml:"registry_mirrors" yaml:"registry-mirrors"`
	UnzipExcludes   []string          `toml:"unzip_excludes" yaml:"unzip-excludes"`
}

type PipelineCacheConfig struct {
	Enabled    bool   `toml:"enabled" yaml:"enabled"`
	Repository string `toml:"repository" yaml:"repository"`
	TTL        string `toml:"ttl" yaml:"ttl"`
}

type MetricsConfig struct {
	History MetricsHistoryConfig `toml:"history" yaml:"history"`
	Alert   MetricsAlertConfig   `toml:"alert" yaml:"alert"`
}

type MetricsHistoryConfig struct {
	IntervalSeconds int                  `toml:"interval_seconds" yaml:"interval-seconds"`
	MaxRangeHours   int                  `toml:"max_range_hours" yaml:"max-range-hours"`
	Backend         MetricsBackendConfig `toml:"backend" yaml:"backend"`
}

type MetricsBackendConfig struct {
	Namespace   string `toml:"namespace" yaml:"namespace"`
	ServiceName string `toml:"service_name" yaml:"service-name"`
	Port        int    `toml:"port" yaml:"port"`
}

type MetricsAlertConfig struct {
	Enabled               bool                  `toml:"enabled" yaml:"enabled"`
	CPU                   MetricThresholdConfig `toml:"cpu" yaml:"cpu"`
	Memory                MetricThresholdConfig `toml:"memory" yaml:"memory"`
	RepeatIntervalMinutes int                   `toml:"repeat_interval_minutes" yaml:"repeat-interval-minutes"`
}

type MetricThresholdConfig struct {
	ThresholdPercent int `toml:"threshold_percent" yaml:"threshold-percent"`
	SustainedMinutes int `toml:"sustained_minutes" yaml:"sustained-minutes"`
}

type PodFilesystemConfig struct {
	MaxDownloadSizeBytes int64 `toml:"max_download_size_bytes" yaml:"max-download-size-bytes"`
	MaxUploadSizeBytes   int64 `toml:"max_upload_size_bytes" yaml:"max-upload-size-bytes"`
	MaxEditSizeBytes     int64 `toml:"max_edit_size_bytes" yaml:"max-edit-size-bytes"`
}

type IngressConfig struct {
	CertResolver string `toml:"cert_resolver" yaml:"cert-resolver"`
}

type CryptoConfig struct {
	SecretKey string `toml:"secret_key" yaml:"secret-key"`
}

type JWTConfig struct {
	Secret     string `toml:"secret" yaml:"secret"`
	Expiration int64  `toml:"expiration" yaml:"expiration"` // milliseconds
}

type FeishuConfig struct {
	Enabled              bool   `toml:"enabled" yaml:"enabled"`
	AppID                string `toml:"app_id" yaml:"app-id"`
	AppSecret            string `toml:"app_secret" yaml:"app-secret"`
	RedirectURI          string `toml:"redirect_uri" yaml:"redirect-uri"`
	SyncUserDeactivation bool   `toml:"sync_user_deactivation" yaml:"sync-user-deactivation"`
}

type IDEConfig struct {
	Enabled     bool     `toml:"enabled" yaml:"enabled"`
	HTTPS       bool     `toml:"https" yaml:"https"`
	Domain      string   `toml:"domain" yaml:"domain"`
	Image       string   `toml:"image" yaml:"image"`
	Middlewares []string `toml:"middlewares" yaml:"middlewares"`
	Middleware  string   `toml:"-" yaml:"middleware"` // legacy comma-separated YAML alias
}

func (c IDEConfig) ResolvedMiddlewares() []string {
	if len(c.Middlewares) > 0 {
		out := make([]string, 0, len(c.Middlewares))
		for _, item := range c.Middlewares {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	}
	if strings.TrimSpace(c.Middleware) == "" {
		return nil
	}
	parts := strings.Split(c.Middleware, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

type ObjectStorageConfig struct {
	Enabled                      bool   `toml:"enabled" yaml:"enabled"`
	Endpoint                     string `toml:"endpoint" yaml:"endpoint"`
	Region                       string `toml:"region" yaml:"region"`
	Bucket                       string `toml:"bucket" yaml:"bucket"`
	AccessKey                    string `toml:"access_key" yaml:"access-key"`
	SecretKey                    string `toml:"secret_key" yaml:"secret-key"`
	PathStyleAccess              bool   `toml:"path_style_access" yaml:"path-style-access"`
	KeyPrefix                    string `toml:"key_prefix" yaml:"key-prefix"`
	AssetKeyPrefix               string `toml:"asset_key_prefix" yaml:"asset-key-prefix"`
	AssetBaseURL                 string `toml:"asset_base_url" yaml:"asset-base-url"`
	UploadURLExpirationSeconds   int64  `toml:"upload_url_expiration_seconds" yaml:"upload-url-expiration-seconds"`
	DownloadURLExpirationSeconds int64  `toml:"download_url_expiration_seconds" yaml:"download-url-expiration-seconds"`
	MaxFileSizeBytes             int64  `toml:"max_file_size_bytes" yaml:"max-file-size-bytes"`
}

type SandboxConfig struct {
	Images []string `toml:"images" yaml:"images"`
}

type AgentConfig struct {
	Prompt string `toml:"prompt" yaml:"prompt"`
}

// Defaults returns a Config populated with OOPS's default values.
func Defaults() *Config {
	return &Config{
		Server: ServerConfig{
			Port: 8080,
		},
		Logging: LoggingConfig{
			Level:  "info",
			Format: "text",
		},
		Database: DatabaseConfig{
			MaxOpenConns:    25,
			MaxIdleConns:    10,
			ConnMaxLifetime: "30m",
		},
		Admin: AdminConfig{
			Password: "admin123",
		},
		Pipeline: PipelineConfig{
			Image: PipelineImageConfig{
				Clone: "alpine/git:v2.49.0",
				Zip:   "alpine/curl:8.17.0",
				Push:  "quay.io/buildah/stable:v1.43.1",
				UnzipExcludes: []string{
					".git/*",
					"*/.git/*",
					"node_modules/*",
					"*/node_modules/*",
					"__MACOSX",
					"__MACOSX/*",
					"*/__MACOSX",
					"*/__MACOSX/*",
					".DS_Store",
					"*/.DS_Store",
				},
			},
			Cache: PipelineCacheConfig{
				Enabled:    false,
				Repository: "oops-build-cache",
				TTL:        "168h",
			},
		},
		Metrics: MetricsConfig{
			History: MetricsHistoryConfig{
				IntervalSeconds: 30,
				MaxRangeHours:   24,
				Backend: MetricsBackendConfig{
					Namespace:   "monitoring",
					ServiceName: "prometheus-operated",
					Port:        9090,
				},
			},
			Alert: MetricsAlertConfig{
				Enabled: false,
				CPU: MetricThresholdConfig{
					ThresholdPercent: 95,
					SustainedMinutes: 10,
				},
				Memory: MetricThresholdConfig{
					ThresholdPercent: 90,
					SustainedMinutes: 5,
				},
				RepeatIntervalMinutes: 30,
			},
		},
		PodFilesystem: PodFilesystemConfig{
			MaxDownloadSizeBytes: 50 * 1024 * 1024,
			MaxUploadSizeBytes:   50 * 1024 * 1024,
			MaxEditSizeBytes:     1 * 1024 * 1024,
		},
		Ingress: IngressConfig{
			CertResolver: "letsencrypt-prod",
		},
		JWT: JWTConfig{
			Expiration: 604800000,
		},
		IDE: IDEConfig{
			Image: "codercom/code-server:4.112.0-39",
		},
		ObjectStorage: ObjectStorageConfig{
			Region:                       "us-east-1",
			KeyPrefix:                    "build-sources",
			AssetKeyPrefix:               "oops-assets",
			UploadURLExpirationSeconds:   900,
			DownloadURLExpirationSeconds: 1800,
			MaxFileSizeBytes:             500 * 1024 * 1024,
		},
		Sandbox: SandboxConfig{
			Images: []string{
				"python:3.12-slim",
				"node:20-slim",
			},
		},
	}
}

var envPlaceholderRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::([^}]*))?\}`)

func expandEnvPlaceholders(content string) string {
	return envPlaceholderRe.ReplaceAllStringFunc(content, func(match string) string {
		parts := envPlaceholderRe.FindStringSubmatch(match)
		name := parts[1]
		if value, ok := os.LookupEnv(name); ok && value != "" {
			return value
		}
		return parts[2]
	})
}

// IsLegacyYAMLPath reports whether path refers to a YAML configuration file (.yml or .yaml).
func IsLegacyYAMLPath(path string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".yml", ".yaml":
		return true
	default:
		return false
	}
}

// ResolvePath locates the configuration file using explicit path, env vars, or default locations.
// TOML files (config.toml) take precedence over legacy YAML files (application.yml).
func ResolvePath(explicit string) string {
	candidates := []string{
		explicit,
		os.Getenv("OOPS_CONFIG"),
		strings.TrimPrefix(os.Getenv("SPRING_CONFIG_LOCATION"), "file:"),
		"./config/config.toml",
		"/app/config/config.toml",
		"./config.toml",
		"./config/application.yml",
		"/app/config/application.yml",
		"./application.yml",
	}
	for _, candidate := range candidates {
		trimmed := strings.TrimSpace(candidate)
		if trimmed == "" {
			continue
		}
		if info, err := os.Stat(trimmed); err == nil && !info.IsDir() {
			return trimmed
		}
	}
	return ""
}

// Load reads and parses configuration from the given file path.
// Files ending in .yml or .yaml use the legacy YAML loader (supporting both Go YAML and
// Spring Boot application.yml layouts); all other files are decoded as strict TOML.
func Load(path string) (*Config, error) {
	cfg := Defaults()
	if path == "" {
		return cfg, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	expanded := expandEnvPlaceholders(string(raw))

	if IsLegacyYAMLPath(path) {
		if err := unmarshalLegacyYAML([]byte(expanded), cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	} else {
		if err := unmarshalStrictTOML(expanded, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	}

	if cfg.Server.Port <= 0 {
		cfg.Server.Port = 8080
	}
	if cfg.JWT.Expiration <= 0 {
		cfg.JWT.Expiration = 604800000
	}
	return cfg, nil
}

func unmarshalStrictTOML(content string, cfg *Config) error {
	dec := toml.NewDecoder(strings.NewReader(content))
	dec.DisallowUnknownFields()
	if err := dec.Decode(cfg); err != nil {
		var strictErr *toml.StrictMissingError
		if errors.As(err, &strictErr) {
			return fmt.Errorf("\n%s", strictErr.String())
		}
		var decodeErr *toml.DecodeError
		if errors.As(err, &decodeErr) {
			return fmt.Errorf("\n%s", decodeErr.String())
		}
		return err
	}
	return nil
}

func unmarshalLegacyYAML(raw []byte, cfg *Config) error {
	legacy := legacyYAMLConfig{
		Server:   cfg.Server,
		Logging:  cfg.Logging,
		Database: cfg.Database,
		Spring:   cfg.Spring,
		Oops: legacyOopsYAML{
			Admin:         cfg.Admin,
			Pipeline:      cfg.Pipeline,
			Metrics:       cfg.Metrics,
			PodFilesystem: cfg.PodFilesystem,
			Ingress:       cfg.Ingress,
			Crypto:        cfg.Crypto,
			JWT:           cfg.JWT,
			Feishu:        cfg.Feishu,
			IDE:           cfg.IDE,
			ObjectStorage: cfg.ObjectStorage,
			Sandbox:       cfg.Sandbox,
			Agent:         cfg.Agent,
		},
	}
	if err := yaml.Unmarshal(raw, &legacy); err != nil {
		return err
	}
	cfg.Server = legacy.Server
	cfg.Logging = legacy.Logging
	cfg.Database = legacy.Database
	cfg.Spring = legacy.Spring
	cfg.Admin = legacy.Oops.Admin
	cfg.Pipeline = legacy.Oops.Pipeline
	cfg.Metrics = legacy.Oops.Metrics
	cfg.PodFilesystem = legacy.Oops.PodFilesystem
	cfg.Ingress = legacy.Oops.Ingress
	cfg.Crypto = legacy.Oops.Crypto
	cfg.JWT = legacy.Oops.JWT
	cfg.Feishu = legacy.Oops.Feishu
	cfg.IDE = legacy.Oops.IDE
	cfg.ObjectStorage = legacy.Oops.ObjectStorage
	cfg.Sandbox = legacy.Oops.Sandbox
	cfg.Agent = legacy.Oops.Agent
	return nil
}

// MySQLConfig resolves the go-sql-driver/mysql Config from either database.dsn or legacy spring.datasource.
// Timezone handling is delegated entirely to the MySQL driver via mysql.Config.Loc.
func (c *Config) MySQLConfig() (*mysql.Config, error) {
	if raw := strings.TrimSpace(c.Database.DSN); raw != "" {
		parsed, err := mysql.ParseDSN(raw)
		if err != nil {
			return nil, fmt.Errorf("parse database.dsn: %w", err)
		}
		parsed.ParseTime = true
		if !dsnHasLocParam(raw) {
			parsed.Loc = time.Local
		}
		return parsed, nil
	}
	if strings.TrimSpace(c.Spring.Datasource.URL) != "" {
		return parseJDBCMySQLURL(
			strings.TrimSpace(c.Spring.Datasource.URL),
			c.Spring.Datasource.Username,
			c.Spring.Datasource.Password,
		)
	}
	return nil, fmt.Errorf("database.dsn (or spring.datasource.url) is required")
}

func dsnHasLocParam(dsn string) bool {
	_, rawQuery, ok := strings.Cut(dsn, "?")
	if !ok {
		return false
	}
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return false
	}
	_, hasLoc := query["loc"]
	return hasLoc
}

// parseJDBCMySQLURL converts a legacy JDBC MySQL URL (jdbc:mysql://host:port/db?...) into a go-sql-driver/mysql Config.
// Note: JDBC's serverTimezone is intentionally ignored because Java Connector/J never applied it to
// JPA LocalDateTime (DATETIME(6)) columns, which store naive local wall-clock times (time.Local).
func parseJDBCMySQLURL(jdbcURL, username, password string) (*mysql.Config, error) {
	trimmed := strings.TrimPrefix(jdbcURL, "jdbc:")
	parsedURL, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("parse jdbc url: %w", err)
	}
	host := parsedURL.Host
	if !strings.Contains(host, ":") {
		host += ":3306"
	}
	dbName := strings.TrimPrefix(parsedURL.Path, "/")

	mysqlCfg := mysql.NewConfig()
	mysqlCfg.User = username
	mysqlCfg.Passwd = password
	mysqlCfg.Net = "tcp"
	mysqlCfg.Addr = host
	mysqlCfg.DBName = dbName
	mysqlCfg.ParseTime = true
	mysqlCfg.Collation = "utf8mb4_unicode_ci"
	mysqlCfg.Loc = time.Local

	query := parsedURL.Query()
	if locName := strings.TrimSpace(query.Get("loc")); locName != "" {
		loc, err := loadLocation(locName)
		if err != nil {
			return nil, err
		}
		mysqlCfg.Loc = loc
	}
	if strings.EqualFold(query.Get("allowNativePasswords"), "false") {
		mysqlCfg.AllowNativePasswords = false
	}
	return mysqlCfg, nil
}

func loadLocation(name string) (*time.Location, error) {
	if strings.EqualFold(name, "Local") {
		return time.Local, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("invalid database timezone %q: %w", name, err)
	}
	return loc, nil
}

// JWTExpiration returns the JWT token expiration duration.
func (c *Config) JWTExpiration() time.Duration {
	return time.Duration(c.JWT.Expiration) * time.Millisecond
}

// ConnMaxLifetimeDuration returns the parsed database connection max lifetime.
func (c *Config) ConnMaxLifetimeDuration() time.Duration {
	if d, err := time.ParseDuration(c.Database.ConnMaxLifetime); err == nil && d > 0 {
		return d
	}
	return 30 * time.Minute
}

// ValidatePipelineCache validates pipeline.cache when enabled.
func (c *Config) ValidatePipelineCache() error {
	if !c.Pipeline.Cache.Enabled {
		return nil
	}
	repo := strings.TrimSpace(c.Pipeline.Cache.Repository)
	if repo == "" {
		return fmt.Errorf("pipeline.cache.repository must not be blank when cache is enabled")
	}
	if strings.ContainsAny(repo, " \t\n\r:@") {
		return fmt.Errorf("pipeline.cache.repository is invalid: %q", repo)
	}
	if strings.TrimSpace(c.Pipeline.Cache.TTL) != "" {
		d, err := time.ParseDuration(strings.TrimSpace(c.Pipeline.Cache.TTL))
		if err != nil || d <= 0 {
			return fmt.Errorf("pipeline.cache.ttl must be a positive duration: %q", c.Pipeline.Cache.TTL)
		}
	}
	return nil
}
