package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/k8smeta"
)

const (
	IconMaxCodePoints            = 16
	MaxBuildVariablesPerEnv      = 50
	MaxBuildVariableNameLength   = 128
	MaxBuildVariableValueLength  = 4096
	DefaultServiceAccount        = "default"
	DefaultProbePath             = "/"
	DefaultProbeInitialDelaySec  = 30
	DefaultProbePeriodSec        = 10
	DefaultProbeTimeoutSec       = 3
	DefaultProbeFailureThreshold = 3
)

var (
	buildVariableNameRe        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	reservedBuildVariableNames = map[string]struct{}{
		"PATH": {}, "HOME": {}, "SHELL": {}, "ENV": {}, "BASH_ENV": {}, "IFS": {}, "REGISTRY_AUTH_FILE": {},
	}
	reservedBuildVariablePrefixes = []string{"LD_", "GIT_", "CONTAINERS_", "BUILDAH_", "STORAGE_"}
)

type Application struct {
	ID            string
	CreatedTime   time.Time
	Name          string
	Description   string
	Icon          *string
	Namespace     string
	Owner         string
	BuildConfig   *ApplicationBuildConfig
	RuntimeSpec   *ApplicationRuntimeSpec
	ServiceConfig *ApplicationServiceConfig
	ExpertConfig  *ApplicationExpertConfig
	Environments  []ApplicationEnvironment
	Collaborators []ApplicationCollaborator
}

type ApplicationEnvironment struct {
	ID              string
	CreatedTime     time.Time
	Namespace       string
	ApplicationName string
	Environment     string
}

type ApplicationCollaborator struct {
	ID              string
	CreatedTime     time.Time
	Namespace       string
	ApplicationName string
	UserID          string
}

func (a *Application) SourceType() ApplicationSourceType {
	if a != nil && a.BuildConfig != nil && a.BuildConfig.SourceType != "" {
		return a.BuildConfig.SourceType
	}
	return SourceTypeGit
}

func (a *Application) EnvironmentNames() []string {
	if a == nil || len(a.Environments) == 0 {
		return []string{}
	}
	names := make([]string, 0, len(a.Environments))
	for _, env := range a.Environments {
		if env.Environment != "" {
			names = append(names, env.Environment)
		}
	}
	return names
}

func (a *Application) CollaboratorUserIDs() []string {
	if a == nil || len(a.Collaborators) == 0 {
		return []string{}
	}
	ids := make([]string, 0, len(a.Collaborators))
	for _, c := range a.Collaborators {
		if c.UserID != "" {
			ids = append(ids, c.UserID)
		}
	}
	return ids
}

func (a *Application) SetCollaboratorUserIDs(userIDs []string) {
	seen := make(map[string]struct{})
	out := make([]ApplicationCollaborator, 0, len(userIDs))
	for _, raw := range userIDs {
		uid := strings.TrimSpace(raw)
		if uid == "" || uid == a.Owner {
			continue
		}
		if _, exists := seen[uid]; exists {
			continue
		}
		seen[uid] = struct{}{}
		out = append(out, ApplicationCollaborator{
			Namespace:       a.Namespace,
			ApplicationName: a.Name,
			UserID:          uid,
		})
	}
	a.Collaborators = out
}

func (a *Application) BindEnvironments(environments []string) {
	seen := make(map[string]struct{})
	out := make([]ApplicationEnvironment, 0, len(environments))
	for _, raw := range environments {
		env := strings.TrimSpace(raw)
		if env == "" {
			continue
		}
		if _, exists := seen[env]; exists {
			continue
		}
		seen[env] = struct{}{}
		out = append(out, ApplicationEnvironment{
			Namespace:       a.Namespace,
			ApplicationName: a.Name,
			Environment:     env,
		})
	}
	a.Environments = out
}

func (a *Application) ChangeIcon(icon *string) error {
	if icon == nil || strings.TrimSpace(*icon) == "" {
		a.Icon = nil
		return nil
	}
	trimmed := strings.TrimSpace(*icon)
	if !IsSingleEmoji(trimmed) {
		return apperr.New("Application icon must be a single emoji")
	}
	a.Icon = &trimmed
	return nil
}

// IsSingleEmoji validates that s is a single emoji grapheme cluster (matches Application.isSingleEmoji in Java).
func IsSingleEmoji(value string) bool {
	runes := []rune(value)
	if len(runes) == 0 || len(runes) > IconMaxCodePoints {
		return false
	}
	// Regional indicator flag (2 regional indicators)
	if len(runes) == 2 && isRegionalIndicator(runes[0]) && isRegionalIndicator(runes[1]) {
		return true
	}
	// Keycap emoji: [0-9#*]\u20E3 or [0-9#*]\uFE0F\u20E3
	if (len(runes) == 2 && isKeycapBase(runes[0]) && runes[1] == 0x20E3) ||
		(len(runes) == 3 && isKeycapBase(runes[0]) && runes[1] == 0xFE0F && runes[2] == 0x20E3) {
		return true
	}
	// Tag sequence (subdivision flags, e.g. England/Scotland/Wales)
	if len(runes) >= 3 && runes[0] == 0x1F3F4 && runes[len(runes)-1] == 0xE007F {
		for _, r := range runes[1 : len(runes)-1] {
			if r < 0xE0020 || r > 0xE007E {
				return false
			}
		}
		return true
	}
	// Check single grapheme cluster composed of emoji + optional ZWJ/VS/skin-tone modifiers.
	// Reject multiple base emojis not joined by ZWJ.
	hasEmoji := false
	expectingJoined := false
	for i, r := range runes {
		if r == 0x200D { // ZWJ
			if i == 0 || i == len(runes)-1 || expectingJoined {
				return false
			}
			expectingJoined = true
			continue
		}
		if r == 0xFE0E || r == 0xFE0F || isEmojiModifier(r) {
			if i == 0 || expectingJoined {
				return false
			}
			continue
		}
		if isExtendedPictographic(r) {
			if hasEmoji && !expectingJoined {
				return false
			}
			hasEmoji = true
			expectingJoined = false
			continue
		}
		return false
	}
	return hasEmoji && !expectingJoined
}

func isRegionalIndicator(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }
func isKeycapBase(r rune) bool        { return (r >= '0' && r <= '9') || r == '#' || r == '*' }
func isEmojiModifier(r rune) bool     { return r >= 0x1F3FB && r <= 0x1F3FF }

func isExtendedPictographic(r rune) bool {
	switch {
	case r == 0x00A9 || r == 0x00AE || r == 0x203C || r == 0x2049 || r == 0x2122 || r == 0x2139:
		return true
	case r >= 0x2194 && r <= 0x21AA:
		return true
	case r >= 0x231A && r <= 0x23FA:
		return true
	case r == 0x24C2 || r == 0x25AA || r == 0x25AB || r == 0x25B6 || r == 0x25C0 || (r >= 0x25FB && r <= 0x25FE):
		return true
	case r >= 0x2600 && r <= 0x27BF:
		return true
	case r == 0x2934 || r == 0x2935 || (r >= 0x2B05 && r <= 0x2B55) || r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299:
		return true
	case r >= 0x1F000 && r <= 0x1FAFF:
		return true
	default:
		return false
	}
}

// EnsureCanOperate enforces owner/collaborator/admin access rules.
func EnsureCanOperate(app *Application, op Operator) error {
	if app == nil {
		return apperr.New("Application not found")
	}
	if !op.Enabled {
		return apperr.New("Permission denied")
	}
	if op.IsAdmin() {
		return nil
	}
	if strings.TrimSpace(op.UserID) != "" {
		if op.UserID == app.Owner {
			return nil
		}
		for _, c := range app.Collaborators {
			if c.UserID == op.UserID {
				return nil
			}
		}
	}
	return apperr.New("Permission denied")
}

// --- Build Config ---

type SourceConfig struct {
	Type       ApplicationSourceType `json:"type"`
	Repository string                `json:"repository,omitempty"`
	Image      string                `json:"image,omitempty"`
}

func NewGitSourceConfig(repository string) *SourceConfig {
	return &SourceConfig{Type: SourceTypeGit, Repository: repository}
}

func NewZipSourceConfig() *SourceConfig {
	return &SourceConfig{Type: SourceTypeZip}
}

func NewImageSourceConfig(image string) *SourceConfig {
	return &SourceConfig{Type: SourceTypeImage, Image: image}
}

type DockerFileConfig struct {
	Type    DockerFileType `json:"type"`
	Path    string         `json:"path,omitempty"`
	Content string         `json:"content,omitempty"`
}

type BuildEnvironmentConfig struct {
	Environment    string          `json:"environment"`
	BuildCommand   string          `json:"buildCommand,omitempty"`
	BuildVariables []BuildVariable `json:"buildVariables"`
}

type ApplicationBuildConfig struct {
	ID                 string
	CreatedTime        time.Time
	Namespace          string
	ApplicationName    string
	SourceType         ApplicationSourceType
	SourceConfig       *SourceConfig
	DockerFileConfig   *DockerFileConfig
	BuildImage         string
	EnvironmentConfigs []BuildEnvironmentConfig
}

func (c *ApplicationBuildConfig) Repository() string {
	if c != nil && c.SourceConfig != nil && c.SourceConfig.Type == SourceTypeGit {
		return c.SourceConfig.Repository
	}
	return ""
}

func (c *ApplicationBuildConfig) Image() string {
	if c != nil && c.SourceConfig != nil && c.SourceConfig.Type == SourceTypeImage {
		return c.SourceConfig.Image
	}
	return ""
}

func (c *ApplicationBuildConfig) BuildVariablesOf(environment string) []BuildVariable {
	if c == nil || environment == "" {
		return nil
	}
	for _, cfg := range c.EnvironmentConfigs {
		if cfg.Environment == environment {
			if len(cfg.BuildVariables) == 0 {
				return nil
			}
			out := make([]BuildVariable, len(cfg.BuildVariables))
			copy(out, cfg.BuildVariables)
			return out
		}
	}
	return nil
}

func (c *ApplicationBuildConfig) BuildCommandOf(environment string) string {
	if c == nil || environment == "" {
		return ""
	}
	for _, cfg := range c.EnvironmentConfigs {
		if cfg.Environment == environment {
			return cfg.BuildCommand
		}
	}
	return ""
}

func NormalizeSourceType(st ApplicationSourceType) ApplicationSourceType {
	if st == "" {
		return SourceTypeGit
	}
	return st
}

func ValidateBuildConfig(sourceType ApplicationSourceType, repository, image string, dockerFileType DockerFileType, dockerFileContent string) error {
	normalized := NormalizeSourceType(sourceType)
	if normalized == SourceTypeGit && strings.TrimSpace(repository) == "" {
		return apperr.New("Repository is required when source type is GIT")
	}
	if normalized == SourceTypeImage {
		if err := ensureImageWithoutTag(image); err != nil {
			return err
		}
	}
	if normalized != SourceTypeImage && dockerFileType == DockerFileTypeUser && strings.TrimSpace(dockerFileContent) == "" {
		return apperr.New("Dockerfile content is required when type is USER")
	}
	return nil
}

func ensureImageWithoutTag(image string) error {
	if strings.TrimSpace(image) == "" {
		return apperr.New("Image is required when source type is IMAGE")
	}
	trimmed := strings.TrimSpace(image)
	for _, r := range trimmed {
		if unicode.IsSpace(r) {
			return apperr.New("Image must not contain whitespace")
		}
	}
	idx := strings.LastIndex(trimmed, "/")
	lastSegment := trimmed[idx+1:]
	if lastSegment == "" {
		return apperr.New("Image must not end with '/'")
	}
	if strings.ContainsAny(lastSegment, ":@") {
		return apperr.New("Image must not include a tag or digest; the tag is chosen when publishing")
	}
	return nil
}

func BuildSourceConfig(sourceType ApplicationSourceType, repository, image string) *SourceConfig {
	switch NormalizeSourceType(sourceType) {
	case SourceTypeZip:
		return NewZipSourceConfig()
	case SourceTypeImage:
		return NewImageSourceConfig(strings.TrimSpace(image))
	default:
		return NewGitSourceConfig(repository)
	}
}

func NormalizeBuildVariables(environment string, vars []BuildVariable) ([]BuildVariable, error) {
	if vars == nil {
		return nil, nil
	}
	normalized := make([]BuildVariable, 0, len(vars))
	seen := make(map[string]struct{}, len(vars))
	for _, v := range vars {
		name := strings.TrimSpace(v.Name)
		if utf8.RuneCountInString(name) > MaxBuildVariableNameLength {
			return nil, apperr.Newf("Build variable name '%s' for environment %s exceeds %d characters", name, environment, MaxBuildVariableNameLength)
		}
		if !buildVariableNameRe.MatchString(name) {
			return nil, apperr.Newf("Invalid build variable name '%s' for environment %s: use letters, digits and underscores, not starting with a digit", name, environment)
		}
		if IsReservedBuildVariableName(name) {
			return nil, apperr.Newf("Reserved build variable name '%s' for environment %s", name, environment)
		}
		if _, dup := seen[name]; dup {
			return nil, apperr.Newf("Duplicate build variable '%s' for environment %s", name, environment)
		}
		seen[name] = struct{}{}
		if utf8.RuneCountInString(v.Value) > MaxBuildVariableValueLength {
			return nil, apperr.Newf("Build variable '%s' for environment %s exceeds %d characters", name, environment, MaxBuildVariableValueLength)
		}
		normalized = append(normalized, BuildVariable{Name: name, Value: v.Value})
	}
	if len(normalized) > MaxBuildVariablesPerEnv {
		return nil, apperr.Newf("Environment %s has more than %d build variables", environment, MaxBuildVariablesPerEnv)
	}
	return normalized, nil
}

func IsReservedBuildVariableName(name string) bool {
	if _, ok := reservedBuildVariableNames[name]; ok {
		return true
	}
	for _, prefix := range reservedBuildVariablePrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// --- Service Config ---

type ServiceEnvironmentConfig struct {
	Environment           string `json:"environment"`
	Host                  string `json:"host"`
	HTTPS                 *bool  `json:"https"`
	BasicAuthEnabled      *bool  `json:"basicAuthEnabled,omitempty"`
	BasicAuthUsername     string `json:"basicAuthUsername,omitempty"`
	BasicAuthPasswordHash string `json:"basicAuthPasswordHash,omitempty"`
}

func (c ServiceEnvironmentConfig) IsHTTPS() bool {
	if c.HTTPS == nil {
		return true
	}
	return *c.HTTPS
}

func (c ServiceEnvironmentConfig) BasicAuthConfigured() bool {
	return c.BasicAuthEnabled != nil && *c.BasicAuthEnabled &&
		strings.TrimSpace(c.BasicAuthUsername) != "" &&
		strings.TrimSpace(c.BasicAuthPasswordHash) != ""
}

type ApplicationServiceConfig struct {
	ID                 string
	CreatedTime        time.Time
	Namespace          string
	ApplicationName    string
	Port               *int
	InternalPorts      []int
	EnvironmentConfigs []ServiceEnvironmentConfig
}

func (c *ApplicationServiceConfig) EnvironmentConfigsFor(environment string) []ServiceEnvironmentConfig {
	if c == nil || len(c.EnvironmentConfigs) == 0 {
		return nil
	}
	out := make([]ServiceEnvironmentConfig, 0)
	for _, item := range c.EnvironmentConfigs {
		if item.Environment == environment {
			out = append(out, item)
		}
	}
	return out
}

func (c *ApplicationServiceConfig) DistinctInternalPorts() []int {
	if c == nil || len(c.InternalPorts) == 0 {
		return nil
	}
	seen := make(map[int]struct{})
	out := make([]int, 0, len(c.InternalPorts))
	for _, p := range c.InternalPorts {
		if p <= 0 {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

// --- Runtime Spec ---

type RuntimeEnvironmentConfig struct {
	Environment   string `json:"environment"`
	CPURequest    string `json:"cpuRequest,omitempty"`
	CPULimit      string `json:"cpuLimit,omitempty"`
	MemoryRequest string `json:"memoryRequest,omitempty"`
	MemoryLimit   string `json:"memoryLimit,omitempty"`
	Replicas      *int   `json:"replicas,omitempty"`
}

type HealthCheck struct {
	Liveness  *Probe `json:"liveness"`
	Readiness *Probe `json:"readiness"`
}

func (h *HealthCheck) LivenessOrDefault() Probe {
	if h != nil && h.Liveness != nil {
		return *h.Liveness
	}
	return DefaultProbe()
}

func (h *HealthCheck) ReadinessOrDefault() Probe {
	if h != nil && h.Readiness != nil {
		return *h.Readiness
	}
	return DefaultProbe()
}

type Probe struct {
	Enabled             *bool  `json:"enabled"`
	Path                string `json:"path"`
	InitialDelaySeconds *int   `json:"initialDelaySeconds"`
	PeriodSeconds       *int   `json:"periodSeconds"`
	TimeoutSeconds      *int   `json:"timeoutSeconds"`
	FailureThreshold    *int   `json:"failureThreshold"`
}

func DefaultProbe() Probe {
	enabled := false
	initDelay := DefaultProbeInitialDelaySec
	period := DefaultProbePeriodSec
	timeout := DefaultProbeTimeoutSec
	threshold := DefaultProbeFailureThreshold
	return Probe{
		Enabled:             &enabled,
		Path:                DefaultProbePath,
		InitialDelaySeconds: &initDelay,
		PeriodSeconds:       &period,
		TimeoutSeconds:      &timeout,
		FailureThreshold:    &threshold,
	}
}

func (p Probe) ProbeEnabled() bool {
	return p.Enabled != nil && *p.Enabled && strings.TrimSpace(p.Path) != ""
}

func (p Probe) NormalizedPath() string {
	trimmed := strings.TrimSpace(p.Path)
	if trimmed == "" {
		return DefaultProbePath
	}
	if strings.HasPrefix(trimmed, "/") {
		return trimmed
	}
	return "/" + trimmed
}

func (p Probe) EffectiveInitialDelaySeconds() int {
	if p.InitialDelaySeconds != nil && *p.InitialDelaySeconds >= 0 {
		return *p.InitialDelaySeconds
	}
	return DefaultProbeInitialDelaySec
}

func (p Probe) EffectivePeriodSeconds() int {
	if p.PeriodSeconds != nil && *p.PeriodSeconds > 0 {
		return *p.PeriodSeconds
	}
	return DefaultProbePeriodSec
}

func (p Probe) EffectiveTimeoutSeconds() int {
	if p.TimeoutSeconds != nil && *p.TimeoutSeconds > 0 {
		return *p.TimeoutSeconds
	}
	return DefaultProbeTimeoutSec
}

func (p Probe) EffectiveFailureThreshold() int {
	if p.FailureThreshold != nil && *p.FailureThreshold > 0 {
		return *p.FailureThreshold
	}
	return DefaultProbeFailureThreshold
}

func NormalizeHealthCheck(hc *HealthCheck) (*HealthCheck, error) {
	if hc == nil {
		hc = &HealthCheck{}
	}
	liveness, err := normalizeProbe(hc.Liveness)
	if err != nil {
		return nil, err
	}
	readiness, err := normalizeProbe(hc.Readiness)
	if err != nil {
		return nil, err
	}
	return &HealthCheck{Liveness: liveness, Readiness: readiness}, nil
}

func normalizeProbe(probe *Probe) (*Probe, error) {
	if probe == nil {
		d := DefaultProbe()
		return &d, nil
	}
	enabled := probe.Enabled != nil && *probe.Enabled
	path := strings.TrimSpace(probe.Path)
	if path == "" {
		if enabled {
			return nil, apperr.New("Health check path is required")
		}
		path = DefaultProbePath
	} else if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	initDelay := probe.EffectiveInitialDelaySeconds()
	period := probe.EffectivePeriodSeconds()
	timeout := probe.EffectiveTimeoutSeconds()
	threshold := probe.EffectiveFailureThreshold()
	return &Probe{
		Enabled:             &enabled,
		Path:                path,
		InitialDelaySeconds: &initDelay,
		PeriodSeconds:       &period,
		TimeoutSeconds:      &timeout,
		FailureThreshold:    &threshold,
	}, nil
}

type ApplicationRuntimeSpec struct {
	ID                 string
	CreatedTime        time.Time
	Namespace          string
	ApplicationName    string
	EnvironmentConfigs []RuntimeEnvironmentConfig
	HealthCheck        *HealthCheck
}

func (s *ApplicationRuntimeSpec) FindEnvironmentConfig(environment string) *RuntimeEnvironmentConfig {
	if s == nil || environment == "" {
		return nil
	}
	for i := range s.EnvironmentConfigs {
		if s.EnvironmentConfigs[i].Environment == environment {
			return &s.EnvironmentConfigs[i]
		}
	}
	return nil
}

func (s *ApplicationRuntimeSpec) SyncEnvironmentConfig(environment string, replicas *int, cpuReq, cpuLim, memReq, memLim string) bool {
	for i := range s.EnvironmentConfigs {
		if s.EnvironmentConfigs[i].Environment == environment {
			existing := &s.EnvironmentConfigs[i]
			replicasSame := intPtrEqual(existing.Replicas, replicas)
			cpuReqSame := k8smeta.SameCPU(existing.CPURequest, cpuReq)
			cpuLimSame := k8smeta.SameCPU(existing.CPULimit, cpuLim)
			memReqSame := k8smeta.SameMemoryMiB(existing.MemoryRequest, memReq)
			memLimSame := k8smeta.SameMemoryMiB(existing.MemoryLimit, memLim)
			if replicasSame && cpuReqSame && cpuLimSame && memReqSame && memLimSame {
				return false
			}
			if !replicasSame {
				existing.Replicas = replicas
			}
			if !cpuReqSame {
				existing.CPURequest = cpuReq
			}
			if !cpuLimSame {
				existing.CPULimit = cpuLim
			}
			if !memReqSame {
				existing.MemoryRequest = memReq
			}
			if !memLimSame {
				existing.MemoryLimit = memLim
			}
			return true
		}
	}
	s.EnvironmentConfigs = append(s.EnvironmentConfigs, RuntimeEnvironmentConfig{
		Environment:   environment,
		Replicas:      replicas,
		CPURequest:    cpuReq,
		CPULimit:      cpuLim,
		MemoryRequest: memReq,
		MemoryLimit:   memLim,
	})
	return true
}

func intPtrEqual(a, b *int) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

// --- Expert Config & Priority ---

type ApplicationPriority string

const (
	PriorityHigh   ApplicationPriority = "HIGH"
	PriorityNormal ApplicationPriority = "NORMAL"
	PriorityLow    ApplicationPriority = "LOW"
)

func (p ApplicationPriority) PriorityClassName() string {
	switch p {
	case PriorityHigh:
		return "oops-high-priority"
	case PriorityLow:
		return "oops-low-priority"
	default:
		return ""
	}
}

func (p ApplicationPriority) DefaultValue() int32 {
	switch p {
	case PriorityHigh:
		return 1_000_000
	case PriorityLow:
		return -1_000_000
	default:
		return 0
	}
}

func ParseApplicationPriority(raw string) ApplicationPriority {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "HIGH":
		return PriorityHigh
	case "LOW":
		return PriorityLow
	default:
		return PriorityNormal
	}
}

func PriorityFromClassName(className string) (ApplicationPriority, bool) {
	trimmed := strings.TrimSpace(className)
	if trimmed == "" {
		return PriorityNormal, true
	}
	switch trimmed {
	case "oops-high-priority":
		return PriorityHigh, true
	case "oops-low-priority":
		return PriorityLow, true
	default:
		return "", false
	}
}

type ExpertEnvironmentConfig struct {
	Environment             string   `json:"environment"`
	ServiceAccountName      string   `json:"serviceAccountName,omitempty"`
	Priority                string   `json:"priority,omitempty"`
	ScheduledRestartEnabled bool     `json:"scheduledRestartEnabled"`
	ScheduledRestartCron    string   `json:"scheduledRestartCron,omitempty"`
	NodeNames               []string `json:"nodeNames,omitempty"`
}

type ApplicationExpertConfig struct {
	ID                 string
	CreatedTime        time.Time
	Namespace          string
	ApplicationName    string
	EnvironmentConfigs []ExpertEnvironmentConfig
}

func (e *ApplicationExpertConfig) FindEnvironmentConfig(environment string) *ExpertEnvironmentConfig {
	if e == nil || environment == "" {
		return nil
	}
	for i := range e.EnvironmentConfigs {
		if e.EnvironmentConfigs[i].Environment == environment {
			return &e.EnvironmentConfigs[i]
		}
	}
	return nil
}

func NormalizeServiceAccountName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == DefaultServiceAccount {
		return ""
	}
	return trimmed
}

func NormalizeNodeNames(nodeNames []string) []string {
	if len(nodeNames) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(nodeNames))
	out := make([]string, 0, len(nodeNames))
	for _, raw := range nodeNames {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	sort.Strings(out)
	return out
}

func (e *ApplicationExpertConfig) SyncEnvironmentConfig(
	environment string,
	serviceAccountName string,
	priorityManaged bool,
	priority string,
	nodeNamesManaged bool,
	nodeNames []string,
) bool {
	normalizedSA := NormalizeServiceAccountName(serviceAccountName)
	var incomingPriority ApplicationPriority
	if priorityManaged {
		incomingPriority = ParseApplicationPriority(priority)
	}
	var normalizedNodes []string
	if nodeNamesManaged {
		normalizedNodes = NormalizeNodeNames(nodeNames)
	}

	for i := range e.EnvironmentConfigs {
		if e.EnvironmentConfigs[i].Environment == environment {
			existing := &e.EnvironmentConfigs[i]
			saSame := NormalizeServiceAccountName(existing.ServiceAccountName) == normalizedSA
			prioritySame := !priorityManaged || ParseApplicationPriority(existing.Priority) == incomingPriority
			nodesSame := !nodeNamesManaged || stringSliceEqual(NormalizeNodeNames(existing.NodeNames), normalizedNodes)
			if saSame && prioritySame && nodesSame {
				return false
			}
			if !saSame {
				existing.ServiceAccountName = normalizedSA
			}
			if !prioritySame {
				existing.Priority = string(incomingPriority)
			}
			if !nodesSame {
				existing.NodeNames = normalizedNodes
			}
			return true
		}
	}

	hasCustomSA := normalizedSA != ""
	hasCustomPriority := priorityManaged && incomingPriority != PriorityNormal
	hasCustomNodes := nodeNamesManaged && len(normalizedNodes) > 0
	if !hasCustomSA && !hasCustomPriority && !hasCustomNodes {
		return false
	}
	p := PriorityNormal
	if priorityManaged {
		p = incomingPriority
	}
	nodes := []string{}
	if nodeNamesManaged {
		nodes = normalizedNodes
	}
	e.EnvironmentConfigs = append(e.EnvironmentConfigs, ExpertEnvironmentConfig{
		Environment:        environment,
		ServiceAccountName: normalizedSA,
		Priority:           string(p),
		NodeNames:          nodes,
	})
	return true
}

func stringSliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// --- Resource Usage Assessment ---

type ApplicationResourceAllocation struct {
	Replicas                 *int
	CPUAllocatedMillis       *int64
	CPURequestMillis         *int64
	CPULimitMillis           *int64
	CPUAllocatedFromLimit    bool
	MemoryAllocatedBytes     *int64
	MemoryRequestBytes       *int64
	MemoryLimitBytes         *int64
	MemoryAllocatedFromLimit bool
}

func (a ApplicationResourceAllocation) HasAllocation() bool {
	return (a.CPUAllocatedMillis != nil && *a.CPUAllocatedMillis > 0) ||
		(a.MemoryAllocatedBytes != nil && *a.MemoryAllocatedBytes > 0)
}

func AllocationFromRuntimeSpec(cfg *RuntimeEnvironmentConfig) ApplicationResourceAllocation {
	if cfg == nil {
		return ApplicationResourceAllocation{}
	}
	replicas := 1
	if cfg.Replicas != nil {
		replicas = *cfg.Replicas
	}
	repCopy := replicas
	if replicas <= 0 {
		return ApplicationResourceAllocation{Replicas: &repCopy}
	}
	var cpuReq, cpuLim, cpuAlloc *int64
	var cpuFromLim bool
	if millis, ok := k8smeta.ToMillicores(cfg.CPURequest); ok && millis > 0 {
		v := millis * int64(replicas)
		cpuReq = &v
	}
	if millis, ok := k8smeta.ToMillicores(cfg.CPULimit); ok && millis > 0 {
		v := millis * int64(replicas)
		cpuLim = &v
	}
	if cpuReq != nil {
		cpuAlloc = cpuReq
	} else if cpuLim != nil {
		cpuAlloc = cpuLim
		cpuFromLim = true
	}

	var memReq, memLim, memAlloc *int64
	var memFromLim bool
	if b, ok := k8smeta.ToMemoryBytes(cfg.MemoryRequest); ok && b > 0 {
		v := b * int64(replicas)
		memReq = &v
	}
	if b, ok := k8smeta.ToMemoryBytes(cfg.MemoryLimit); ok && b > 0 {
		v := b * int64(replicas)
		memLim = &v
	}
	if memReq != nil {
		memAlloc = memReq
	} else if memLim != nil {
		memAlloc = memLim
		memFromLim = true
	}
	return ApplicationResourceAllocation{
		Replicas:                 &repCopy,
		CPUAllocatedMillis:       cpuAlloc,
		CPURequestMillis:         cpuReq,
		CPULimitMillis:           cpuLim,
		CPUAllocatedFromLimit:    cpuFromLim,
		MemoryAllocatedBytes:     memAlloc,
		MemoryRequestBytes:       memReq,
		MemoryLimitBytes:         memLim,
		MemoryAllocatedFromLimit: memFromLim,
	}
}

type ClusterResourceCapacity struct {
	CPUAllocatableMillis   int64
	MemoryAllocatableBytes int64
}

func (c ClusterResourceCapacity) IsAvailable() bool {
	return c.CPUAllocatableMillis > 0 && c.MemoryAllocatableBytes > 0
}

type ResourceUsageAssessment struct {
	Allocation               ApplicationResourceAllocation
	ReportedPods             int
	CPUAvgMillis             *int64
	CPUPeakMillis            *int64
	CPUAvgUtilizationPct     *float64
	CPUPeakUtilizationPct    *float64
	CPUAvgIdleMillis         *int64
	CPUPeakIdleMillis        *int64
	MemoryAvgBytes           *int64
	MemoryPeakBytes          *int64
	MemoryAvgUtilizationPct  *float64
	MemoryPeakUtilizationPct *float64
	MemoryAvgIdleBytes       *int64
	MemoryPeakIdleBytes      *int64
}

func AssessResourceUsage(allocation ApplicationResourceAllocation, reportedPods int, cpuAvg, cpuPeak, memAvg, memPeak *int64) ResourceUsageAssessment {
	return ResourceUsageAssessment{
		Allocation:               allocation,
		ReportedPods:             reportedPods,
		CPUAvgMillis:             cpuAvg,
		CPUPeakMillis:            cpuPeak,
		CPUAvgUtilizationPct:     utilizationPercent(cpuAvg, allocation.CPUAllocatedMillis),
		CPUPeakUtilizationPct:    utilizationPercent(cpuPeak, allocation.CPUAllocatedMillis),
		CPUAvgIdleMillis:         idleAmount(cpuAvg, allocation.CPUAllocatedMillis),
		CPUPeakIdleMillis:        idleAmount(cpuPeak, allocation.CPUAllocatedMillis),
		MemoryAvgBytes:           memAvg,
		MemoryPeakBytes:          memPeak,
		MemoryAvgUtilizationPct:  utilizationPercent(memAvg, allocation.MemoryAllocatedBytes),
		MemoryPeakUtilizationPct: utilizationPercent(memPeak, allocation.MemoryAllocatedBytes),
		MemoryAvgIdleBytes:       idleAmount(memAvg, allocation.MemoryAllocatedBytes),
		MemoryPeakIdleBytes:      idleAmount(memPeak, allocation.MemoryAllocatedBytes),
	}
}

func (r ResourceUsageAssessment) RankingTier() int {
	if r.effectivePeakCPUIdle() != nil || r.effectivePeakMemoryIdle() != nil {
		return 0
	}
	if r.Allocation.HasAllocation() {
		return 1
	}
	if r.ReportedPods > 0 {
		return 2
	}
	return 3
}

func (r ResourceUsageAssessment) PeakWasteScore(capacity *ClusterResourceCapacity) float64 {
	return normalizedResourceScore(r.effectivePeakCPUIdle(), r.effectivePeakMemoryIdle(), capacity)
}

func (r ResourceUsageAssessment) AllocatedScore(capacity *ClusterResourceCapacity) float64 {
	return normalizedResourceScore(r.Allocation.CPUAllocatedMillis, r.Allocation.MemoryAllocatedBytes, capacity)
}

func (r ResourceUsageAssessment) effectivePeakCPUIdle() *int64 {
	if r.CPUPeakIdleMillis != nil {
		return r.CPUPeakIdleMillis
	}
	return r.CPUAvgIdleMillis
}

func (r ResourceUsageAssessment) effectivePeakMemoryIdle() *int64 {
	if r.MemoryPeakIdleBytes != nil {
		return r.MemoryPeakIdleBytes
	}
	return r.MemoryAvgIdleBytes
}

func normalizedResourceScore(cpuMillis, memBytes *int64, capacity *ClusterResourceCapacity) float64 {
	if capacity != nil && capacity.IsAvailable() {
		var cpuShare, memShare float64
		if cpuMillis != nil {
			cpuShare = float64(*cpuMillis) / float64(capacity.CPUAllocatableMillis)
		}
		if memBytes != nil {
			memShare = float64(*memBytes) / float64(capacity.MemoryAllocatableBytes)
		}
		return cpuShare + memShare
	}
	const bytesPerGiB = 1024.0 * 1024.0 * 1024.0
	const fallbackMemoryGiBPerCPUCore = 4.0
	var cpuCores, memGiB float64
	if cpuMillis != nil {
		cpuCores = float64(*cpuMillis) / 1000.0
	}
	if memBytes != nil {
		memGiB = float64(*memBytes) / bytesPerGiB
	}
	return cpuCores + memGiB/fallbackMemoryGiBPerCPUCore
}

func utilizationPercent(usage, allocated *int64) *float64 {
	if usage == nil || allocated == nil || *allocated <= 0 {
		return nil
	}
	pct := math.Round((float64(*usage)*100.0/float64(*allocated))*10.0) / 10.0
	return &pct
}

func idleAmount(usage, allocated *int64) *int64 {
	if usage == nil || allocated == nil || *allocated <= 0 {
		return nil
	}
	val := *allocated - *usage
	if val < 0 {
		val = 0
	}
	return &val
}

// Keep unused imports clean if needed.
var _ = json.Marshal
var _ = fmt.Sprintf
