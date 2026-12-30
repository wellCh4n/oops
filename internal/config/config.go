package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"gopkg.in/yaml.v3"
)

// Config represents the complete OOPS backend configuration loaded from application.yml.
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Logging  LoggingConfig  `yaml:"logging"`
	Database DatabaseConfig `yaml:"database"`
	// Spring provides backward-compatible reading of legacy Spring Boot application.yml files.
	Spring SpringCompatConfig `yaml:"spring"`
	Oops   OopsConfig         `yaml:"oops"`
}

type ServerConfig struct {
	Port int `yaml:"port"`
}

type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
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
	DSN             string `yaml:"dsn"`
	MaxOpenConns    int    `yaml:"max-open-conns"`
	MaxIdleConns    int    `yaml:"max-idle-conns"`
	ConnMaxLifetime string `yaml:"conn-max-lifetime"`
}

type SpringCompatConfig struct {
	Datasource struct {
		URL      string `yaml:"url"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
	} `yaml:"datasource"`
}

type OopsConfig struct {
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

type AdminConfig struct {
	Password string `yaml:"password"`
}

type PipelineConfig struct {
	Image PipelineImageConfig `yaml:"image"`
	Cache PipelineCacheConfig `yaml:"cache"`
}

type PipelineImageConfig struct {
	Clone           string            `yaml:"clone"`
	Zip             string            `yaml:"zip"`
	Push            string            `yaml:"push"`
	RegistryMirrors map[string]string `yaml:"registry-mirrors"`
	UnzipExcludes   []string          `yaml:"unzip-excludes"`
}

type PipelineCacheConfig struct {
	Enabled    bool   `yaml:"enabled"`
	Repository string `yaml:"repository"`
	TTL        string `yaml:"ttl"`
}

type MetricsConfig struct {
	History MetricsHistoryConfig `yaml:"history"`
	Alert   MetricsAlertConfig   `yaml:"alert"`
}

type MetricsHistoryConfig struct {
	IntervalSeconds int                  `yaml:"interval-seconds"`
	MaxRangeHours   int                  `yaml:"max-range-hours"`
	Backend         MetricsBackendConfig `yaml:"backend"`
}

type MetricsBackendConfig struct {
	Namespace   string `yaml:"namespace"`
	ServiceName string `yaml:"service-name"`
	Port        int    `yaml:"port"`
}

type MetricsAlertConfig struct {
	Enabled               bool                  `yaml:"enabled"`
	CPU                   MetricThresholdConfig `yaml:"cpu"`
	Memory                MetricThresholdConfig `yaml:"memory"`
	RepeatIntervalMinutes int                   `yaml:"repeat-interval-minutes"`
}

type MetricThresholdConfig struct {
	ThresholdPercent int `yaml:"threshold-percent"`
	SustainedMinutes int `yaml:"sustained-minutes"`
}

type PodFilesystemConfig struct {
	MaxDownloadSizeBytes int64 `yaml:"max-download-size-bytes"`
	MaxUploadSizeBytes   int64 `yaml:"max-upload-size-bytes"`
	MaxEditSizeBytes     int64 `yaml:"max-edit-size-bytes"`
}

type IngressConfig struct {
	CertResolver string `yaml:"cert-resolver"`
}

type CryptoConfig struct {
	SecretKey string `yaml:"secret-key"`
}

type JWTConfig struct {
	Secret     string `yaml:"secret"`
	Expiration int64  `yaml:"expiration"` // milliseconds
}

type FeishuConfig struct {
	Enabled              bool   `yaml:"enabled"`
	AppID                string `yaml:"app-id"`
	AppSecret            string `yaml:"app-secret"`
	RedirectURI          string `yaml:"redirect-uri"`
	SyncUserDeactivation bool   `yaml:"sync-user-deactivation"`
}

type IDEConfig struct {
	Enabled     bool     `yaml:"enabled"`
	HTTPS       bool     `yaml:"https"`
	Domain      string   `yaml:"domain"`
	Image       string   `yaml:"image"`
	Middlewares []string `yaml:"middlewares"`
	Middleware  string   `yaml:"middleware"` // legacy comma-separated alias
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
	Enabled                      bool   `yaml:"enabled"`
	Endpoint                     string `yaml:"endpoint"`
	Region                       string `yaml:"region"`
	Bucket                       string `yaml:"bucket"`
	AccessKey                    string `yaml:"access-key"`
	SecretKey                    string `yaml:"secret-key"`
	PathStyleAccess              bool   `yaml:"path-style-access"`
	KeyPrefix                    string `yaml:"key-prefix"`
	AssetKeyPrefix               string `yaml:"asset-key-prefix"`
	AssetBaseURL                 string `yaml:"asset-base-url"`
	UploadURLExpirationSeconds   int64  `yaml:"upload-url-expiration-seconds"`
	DownloadURLExpirationSeconds int64  `yaml:"download-url-expiration-seconds"`
	MaxFileSizeBytes             int64  `yaml:"max-file-size-bytes"`
}

type SandboxConfig struct {
	Images []string `yaml:"images"`
}

type AgentConfig struct {
	Prompt string `yaml:"prompt"`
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
		Oops: OopsConfig{
			Admin: AdminConfig{
				Password: "admin123",
			},
			Pipeline: PipelineConfig{
				Image: PipelineImageConfig{
					Clone: "alpine/git:v2.49.0",
					Zip:   "alpine/curl:8.17.0",
					Push:  "quay.io/buildah/stable:v1.43.1",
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
			ObjectStorage: ObjectStorageConfig{
				Region:                       "us-east-1",
				KeyPrefix:                    "build-sources",
				AssetKeyPrefix:               "oops-assets",
				UploadURLExpirationSeconds:   900,
				DownloadURLExpirationSeconds: 1800,
				MaxFileSizeBytes:             500 * 1024 * 1024,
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

// ResolvePath locates the application.yml file using explicit path, env vars, or default locations.
func ResolvePath(explicit string) string {
	candidates := []string{
		explicit,
		os.Getenv("OOPS_CONFIG"),
		strings.TrimPrefix(os.Getenv("SPRING_CONFIG_LOCATION"), "file:"),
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

// Load reads and parses configuration from the given YAML file path.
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
	if err := yaml.Unmarshal([]byte(expanded), cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Server.Port <= 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Oops.JWT.Expiration <= 0 {
		cfg.Oops.JWT.Expiration = 604800000
	}
	return cfg, nil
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
	return time.Duration(c.Oops.JWT.Expiration) * time.Millisecond
}

// ConnMaxLifetimeDuration returns the parsed database connection max lifetime.
func (c *Config) ConnMaxLifetimeDuration() time.Duration {
	if d, err := time.ParseDuration(c.Database.ConnMaxLifetime); err == nil && d > 0 {
		return d
	}
	return 30 * time.Minute
}

// ValidatePipelineCache validates oops.pipeline.cache when enabled.
func (c *Config) ValidatePipelineCache() error {
	if !c.Oops.Pipeline.Cache.Enabled {
		return nil
	}
	repo := strings.TrimSpace(c.Oops.Pipeline.Cache.Repository)
	if repo == "" {
		return fmt.Errorf("oops.pipeline.cache.repository must not be blank when cache is enabled")
	}
	if strings.ContainsAny(repo, " \t\n\r:@") {
		return fmt.Errorf("oops.pipeline.cache.repository is invalid: %q", repo)
	}
	if strings.TrimSpace(c.Oops.Pipeline.Cache.TTL) != "" {
		d, err := time.ParseDuration(strings.TrimSpace(c.Oops.Pipeline.Cache.TTL))
		if err != nil || d <= 0 {
			return fmt.Errorf("oops.pipeline.cache.ttl must be a positive duration: %q", c.Oops.Pipeline.Cache.TTL)
		}
	}
	return nil
}
