package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
)

var imageTagRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

// PublishConfig is the polymorphic JSON blob stored in pipeline.publish_config
// and returned in API responses. IMAGE publishes serialize the image name under
// the JSON key "repository" (matching ImagePublishConfig in OOPS's API contract).
type PublishConfig struct {
	Type       ApplicationSourceType `json:"type"`
	Repository string                `json:"repository,omitempty"` // GIT & IMAGE wire field
	Branch     string                `json:"branch,omitempty"`     // GIT
	ObjectKey  string                `json:"objectKey,omitempty"`  // ZIP
	URL        string                `json:"url,omitempty"`        // ZIP
	Image      string                `json:"-"`                    // IMAGE Go convenience alias for Repository
	Tag        string                `json:"tag,omitempty"`        // IMAGE
}

func (p PublishConfig) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type       ApplicationSourceType `json:"type"`
		Repository string                `json:"repository,omitempty"`
		Branch     string                `json:"branch,omitempty"`
		ObjectKey  string                `json:"objectKey,omitempty"`
		URL        string                `json:"url,omitempty"`
		Tag        string                `json:"tag,omitempty"`
	}
	w := wire{
		Type:       p.Type,
		Repository: p.Repository,
		Branch:     p.Branch,
		ObjectKey:  p.ObjectKey,
		URL:        p.URL,
		Tag:        p.Tag,
	}
	if p.Type == SourceTypeImage && w.Repository == "" {
		w.Repository = p.Image
	}
	return json.Marshal(w)
}

func (p *PublishConfig) UnmarshalJSON(data []byte) error {
	type wire struct {
		Type       ApplicationSourceType `json:"type"`
		Repository string                `json:"repository,omitempty"`
		Branch     string                `json:"branch,omitempty"`
		ObjectKey  string                `json:"objectKey,omitempty"`
		URL        string                `json:"url,omitempty"`
		Image      string                `json:"image,omitempty"`
		Tag        string                `json:"tag,omitempty"`
	}
	var w wire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	p.Type = w.Type
	p.Repository = w.Repository
	p.Branch = w.Branch
	p.ObjectKey = w.ObjectKey
	p.URL = w.URL
	p.Tag = w.Tag
	if p.Type == SourceTypeImage {
		if w.Repository != "" {
			p.Image = w.Repository
		} else {
			p.Image = w.Image
			p.Repository = w.Image
		}
	}
	return nil
}

func (p *PublishConfig) ImageArtifact() string {
	if p == nil || p.Type != SourceTypeImage {
		return ""
	}
	repo := p.Image
	if repo == "" {
		repo = p.Repository
	}
	return repo + ":" + p.Tag
}

// PipelineBuildConfig is the build-time snapshot stored in pipeline.build_config.
type PipelineBuildConfig struct {
	BuildVariables []BuildVariable `json:"buildVariables"`
}

// RolloutState captures the state and invariants of a canary rollout.
type RolloutState struct {
	TotalReplicas    int    `json:"totalReplicas"`
	TargetReplicas   int    `json:"targetReplicas"`
	PreviousRevision string `json:"previousRevision"`
	PreviousArtifact string `json:"previousArtifact"`
}

type WorkloadBaseline struct {
	SpecReplicas    int
	ReadyReplicas   int
	CurrentRevision string
	UpdateRevision  string
	CurrentArtifact string
}

func (b *WorkloadBaseline) IsReadyForCanary(desiredReplicas int) bool {
	if b == nil {
		return false
	}
	return b.SpecReplicas == desiredReplicas &&
		b.ReadyReplicas == desiredReplicas &&
		strings.TrimSpace(b.CurrentRevision) != "" &&
		(strings.TrimSpace(b.UpdateRevision) == "" || b.CurrentRevision == b.UpdateRevision)
}

func PlanRolloutState(strategy RolloutStrategy, triggerType PipelineTriggerType, desiredReplicas int, baseline *WorkloadBaseline) *RolloutState {
	if strategy != RolloutStrategyCanary ||
		triggerType == TriggerTypeRollback ||
		desiredReplicas <= 1 ||
		baseline == nil ||
		!baseline.IsReadyForCanary(desiredReplicas) {
		return nil
	}
	return &RolloutState{
		TotalReplicas:    desiredReplicas,
		TargetReplicas:   1,
		PreviousRevision: baseline.CurrentRevision,
		PreviousArtifact: baseline.CurrentArtifact,
	}
}

func (r *RolloutState) IsAborting() bool    { return r != nil && r.TargetReplicas <= 0 }
func (r *RolloutState) IsFullRollout() bool { return r != nil && r.TargetReplicas >= r.TotalReplicas }
func (r *RolloutState) IsCanaryStep() bool {
	return r != nil && r.TargetReplicas > 0 && r.TargetReplicas < r.TotalReplicas
}

func (r *RolloutState) WithFull() *RolloutState {
	if r == nil {
		return nil
	}
	return &RolloutState{
		TotalReplicas:    r.TotalReplicas,
		TargetReplicas:   r.TotalReplicas,
		PreviousRevision: r.PreviousRevision,
		PreviousArtifact: r.PreviousArtifact,
	}
}

func (r *RolloutState) AdvanceTo(newTargetReplicas int) (*RolloutState, error) {
	if newTargetReplicas < 0 || newTargetReplicas > r.TotalReplicas {
		return nil, apperr.Newf("Target replicas must be between 0 and %d", r.TotalReplicas)
	}
	if newTargetReplicas > 0 && newTargetReplicas < r.TargetReplicas {
		return nil, apperr.New("Canary rollout can only scale forward or abort to 0")
	}
	return &RolloutState{
		TotalReplicas:    r.TotalReplicas,
		TargetReplicas:   newTargetReplicas,
		PreviousRevision: r.PreviousRevision,
		PreviousArtifact: r.PreviousArtifact,
	}, nil
}

type RolloutProgress string

const (
	RolloutProgressInProgress    RolloutProgress = "IN_PROGRESS"
	RolloutProgressStepConverged RolloutProgress = "STEP_CONVERGED"
	RolloutProgressConverged     RolloutProgress = "CONVERGED"
	RolloutProgressNoChange      RolloutProgress = "NO_CHANGE"
)

type RolloutOutcome string

const (
	RolloutOutcomeWait            RolloutOutcome = "WAIT"
	RolloutOutcomePause           RolloutOutcome = "PAUSE"
	RolloutOutcomePauseWithError  RolloutOutcome = "PAUSE_WITH_ERROR"
	RolloutOutcomeSucceed         RolloutOutcome = "SUCCEED"
	RolloutOutcomeSucceedNoChange RolloutOutcome = "SUCCEED_NO_CHANGE"
	RolloutOutcomeAborted         RolloutOutcome = "ABORTED"
	RolloutOutcomeFail            RolloutOutcome = "FAIL"
)

type RolloutObservation struct {
	WorkloadMissing bool
	HasFailure      bool
	TimedOut        bool
	Progress        RolloutProgress
	FailureMessage  string
}

type Pipeline struct {
	ID                     string
	CreatedTime            time.Time
	Namespace              string
	ApplicationName        string
	Status                 PipelineStatus
	Artifact               string
	Environment            string
	PublishType            ApplicationSourceType
	PublishConfig          *PublishConfig
	BuildConfig            *PipelineBuildConfig
	DeployMode             DeployMode
	RolloutStrategy        RolloutStrategy
	RolloutState           *RolloutState
	OperatorID             string
	Message                string
	TriggerType            PipelineTriggerType
	RollbackFromPipelineID *string
	FinishedTime           *time.Time
}

func ParseDeployMode(raw DeployMode) (DeployMode, error) {
	if raw == "" {
		return DeployModeImmediate, nil
	}
	switch raw {
	case DeployModeImmediate, DeployModeManual:
		return raw, nil
	default:
		return "", apperr.Newf("Invalid deployMode: %s", raw)
	}
}

func ParseRolloutStrategy(raw RolloutStrategy) (RolloutStrategy, error) {
	if raw == "" {
		return RolloutStrategyFull, nil
	}
	switch raw {
	case RolloutStrategyFull, RolloutStrategyCanary:
		return raw, nil
	default:
		return "", apperr.Newf("Invalid rolloutStrategy: %s", raw)
	}
}

func NewPipeline(namespace, appName, environment string, publishType ApplicationSourceType, deployMode DeployMode, rolloutStrategy RolloutStrategy, operatorID string) *Pipeline {
	if deployMode == "" {
		deployMode = DeployModeImmediate
	}
	if rolloutStrategy == "" {
		rolloutStrategy = RolloutStrategyFull
	}
	return &Pipeline{
		Namespace:       namespace,
		ApplicationName: appName,
		Environment:     environment,
		PublishType:     publishType,
		DeployMode:      deployMode,
		RolloutStrategy: rolloutStrategy,
		OperatorID:      operatorID,
		Status:          PipelineStatusInitialized,
		TriggerType:     TriggerTypeRelease,
	}
}

func NewRollbackPipeline(source *Pipeline, operatorID string) *Pipeline {
	fromID := source.ID
	return &Pipeline{
		Namespace:              source.Namespace,
		ApplicationName:        source.ApplicationName,
		Environment:            source.Environment,
		Artifact:               source.Artifact,
		PublishType:            source.PublishType,
		PublishConfig:          source.PublishConfig,
		DeployMode:             DeployModeImmediate,
		RolloutStrategy:        RolloutStrategyFull,
		OperatorID:             operatorID,
		Status:                 PipelineStatusInitialized,
		TriggerType:            TriggerTypeRollback,
		RollbackFromPipelineID: &fromID,
	}
}

func NewImagePipeline(namespace, appName, environment string, publishConfig *PublishConfig, deployMode DeployMode, rolloutStrategy RolloutStrategy, operatorID string) *Pipeline {
	p := NewPipeline(namespace, appName, environment, SourceTypeImage, deployMode, rolloutStrategy, operatorID)
	p.PublishConfig = publishConfig
	p.Artifact = publishConfig.ImageArtifact()
	return p
}

func (p *Pipeline) EffectiveRolloutStrategy() RolloutStrategy {
	if p == nil || p.RolloutStrategy == "" {
		return RolloutStrategyFull
	}
	return p.RolloutStrategy
}

func (p *Pipeline) JobName() string {
	return fmt.Sprintf("%s-pipeline-%s", p.ApplicationName, p.ID)
}

func (p *Pipeline) HasBuild() bool {
	return p.TriggerType != TriggerTypeRollback && p.PublishType != SourceTypeImage
}

func (p *Pipeline) BuildVariables() []BuildVariable {
	if p == nil || p.BuildConfig == nil || len(p.BuildConfig.BuildVariables) == 0 {
		return nil
	}
	return p.BuildConfig.BuildVariables
}

func (p *Pipeline) IsCanaryAdjustmentDeploying() bool {
	return p.Status == PipelineStatusDeploying && p.RolloutState != nil
}

func (p *Pipeline) CanUserStop() bool {
	return CanUserStopPipeline(p)
}

func (p *Pipeline) CanAdjustRollout() bool {
	return p.Status == PipelineStatusPaused && p.RolloutState != nil
}

func (p *Pipeline) IsRolloutActive() bool {
	return p.RolloutState != nil && (p.Status == PipelineStatusPaused ||
		p.Status == PipelineStatusRollingOut ||
		p.Status == PipelineStatusDeploying)
}

func (p *Pipeline) Finished() bool {
	return p.Status == PipelineStatusSucceeded ||
		p.Status == PipelineStatusError ||
		p.Status == PipelineStatusStopped ||
		p.Status == PipelineStatusBuildSucceeded
}

func (p *Pipeline) EvaluateRollout(obs *RolloutObservation) RolloutOutcome {
	if obs == nil {
		return RolloutOutcomeWait
	}
	if obs.WorkloadMissing {
		return RolloutOutcomeFail
	}
	canaryStep := p.RolloutState != nil && p.RolloutState.IsCanaryStep()
	if obs.HasFailure {
		if canaryStep {
			return RolloutOutcomePauseWithError
		}
		return RolloutOutcomeFail
	}
	if obs.Progress == RolloutProgressConverged {
		if p.RolloutState != nil && p.RolloutState.IsAborting() {
			return RolloutOutcomeAborted
		}
		return RolloutOutcomeSucceed
	}
	if obs.Progress == RolloutProgressNoChange {
		if p.RolloutState != nil {
			return RolloutOutcomeSucceedNoChange
		}
		return RolloutOutcomeSucceed
	}
	if obs.Progress == RolloutProgressStepConverged && canaryStep {
		return RolloutOutcomePause
	}
	if obs.TimedOut {
		if canaryStep {
			return RolloutOutcomePauseWithError
		}
		return RolloutOutcomeFail
	}
	return RolloutOutcomeWait
}

func (p *Pipeline) PlanRolloutAdjustment(targetReplicas int) (*RolloutState, error) {
	if p.RolloutState == nil {
		return nil, apperr.New("Pipeline is not in canary rollout mode")
	}
	if p.Status != PipelineStatusPaused {
		return nil, apperr.New("Canary rollout can only be adjusted while PAUSED")
	}
	return p.RolloutState.AdvanceTo(targetReplicas)
}

func (p *Pipeline) TransitionTo(target PipelineStatus) error {
	if err := EnsurePipelineTransition(p.Status, target); err != nil {
		return err
	}
	p.Status = target
	if IsTerminalPipelineStatus(target) && p.FinishedTime == nil {
		now := time.Now()
		p.FinishedTime = &now
	}
	return nil
}

// --- Pipeline State Machine & Concurrency Policies ---

var allowedPipelineTransitions = map[PipelineStatus]map[PipelineStatus]struct{}{
	PipelineStatusInitialized: {
		PipelineStatusRunning:        {},
		PipelineStatusBuildSucceeded: {},
		PipelineStatusDeploying:      {},
		PipelineStatusError:          {},
		PipelineStatusStopped:        {},
	},
	PipelineStatusRunning: {
		PipelineStatusBuildSucceeded: {},
		PipelineStatusDeploying:      {},
		PipelineStatusError:          {},
		PipelineStatusStopped:        {},
	},
	PipelineStatusBuildSucceeded: {
		PipelineStatusDeploying: {},
		PipelineStatusStopped:   {},
	},
	PipelineStatusDeploying: {
		PipelineStatusRollingOut: {},
		PipelineStatusPaused:     {},
		PipelineStatusError:      {},
		PipelineStatusStopped:    {},
	},
	PipelineStatusRollingOut: {
		PipelineStatusPaused:    {},
		PipelineStatusSucceeded: {},
		PipelineStatusError:     {},
		PipelineStatusStopped:   {},
	},
	PipelineStatusPaused: {
		PipelineStatusDeploying: {},
		PipelineStatusStopped:   {},
	},
	PipelineStatusStopped:   {},
	PipelineStatusSucceeded: {},
	PipelineStatusError:     {},
}

func EnsurePipelineTransition(current, target PipelineStatus) error {
	if current == "" || target == "" {
		return apperr.New("Pipeline status is required")
	}
	allowed, ok := allowedPipelineTransitions[current]
	if !ok {
		return apperr.Newf("Illegal pipeline status transition: %s -> %s", current, target)
	}
	if _, ok := allowed[target]; !ok {
		return apperr.Newf("Illegal pipeline status transition: %s -> %s", current, target)
	}
	return nil
}

func IsTerminalPipelineStatus(status PipelineStatus) bool {
	return status == PipelineStatusSucceeded ||
		status == PipelineStatusError ||
		status == PipelineStatusStopped
}

func CanUserStopPipeline(p *Pipeline) bool {
	if p == nil || p.Status == "" {
		return false
	}
	if p.Status == PipelineStatusRollingOut || isCanaryDeployInFlight(p) {
		return false
	}
	_, ok := allowedPipelineTransitions[p.Status][PipelineStatusStopped]
	return ok
}

func EnsureCanUserStopPipeline(p *Pipeline) error {
	if p == nil || p.Status == "" {
		return apperr.New("Pipeline status is required")
	}
	if isCanaryDeployInFlight(p) {
		return apperr.New("Cannot stop a canary rollout while deploy is in progress")
	}
	if p.Status == PipelineStatusRollingOut {
		return apperr.Newf("Illegal pipeline status transition: %s -> STOPPED", p.Status)
	}
	return EnsurePipelineTransition(p.Status, PipelineStatusStopped)
}

func isCanaryDeployInFlight(p *Pipeline) bool {
	return p.Status == PipelineStatusDeploying &&
		(p.IsCanaryAdjustmentDeploying() || p.EffectiveRolloutStrategy() == RolloutStrategyCanary)
}

func EnsureCanCompleteAbort(current PipelineStatus, state *RolloutState) error {
	if current != PipelineStatusRollingOut || state == nil || !state.IsAborting() {
		return apperr.New("Only an aborting canary rollout can finish as STOPPED")
	}
	return nil
}

func ActivePipelineStatuses() []PipelineStatus {
	return []PipelineStatus{
		PipelineStatusRunning,
		PipelineStatusDeploying,
		PipelineStatusRollingOut,
		PipelineStatusPaused,
	}
}

func RolloutLockedStatuses() []PipelineStatus {
	return []PipelineStatus{
		PipelineStatusDeploying,
		PipelineStatusRollingOut,
		PipelineStatusPaused,
	}
}

// --- Deploy Strategy Validation ---

func EnsureStrategyMatches(configured, requested ApplicationSourceType) error {
	if configured == "" {
		configured = SourceTypeGit
	}
	if requested != configured {
		return apperr.New("Deploy strategy does not match application source type")
	}
	return nil
}

func NormalizeGitBranch(branch string) string {
	if strings.TrimSpace(branch) == "" {
		return "main"
	}
	return branch
}

func ResolveZipPublishConfig(objectKey, rawURL, legacyRepo string) (*PublishConfig, error) {
	objectKey = strings.TrimSpace(objectKey)
	rawURL = strings.TrimSpace(rawURL)
	if objectKey != "" && rawURL != "" {
		return nil, apperr.New("Only one of objectKey and url is allowed for ZIP publish")
	}
	if objectKey == "" && rawURL == "" {
		legacy := strings.TrimSpace(legacyRepo)
		if legacy == "" {
			return nil, apperr.New("Either objectKey or url is required for ZIP publish")
		}
		if strings.HasPrefix(legacy, "http://") || strings.HasPrefix(legacy, "https://") {
			rawURL = legacy
		} else {
			objectKey = legacy
		}
	}
	return &PublishConfig{Type: SourceTypeZip, ObjectKey: objectKey, URL: rawURL}, nil
}

func ResolveImagePublishConfig(image, tag string) (*PublishConfig, error) {
	if strings.TrimSpace(image) == "" {
		return nil, apperr.New("Image is required for IMAGE publish")
	}
	normalizedTag := strings.TrimSpace(tag)
	if normalizedTag == "" {
		return nil, apperr.New("Image tag is required for IMAGE publish")
	}
	if !imageTagRe.MatchString(normalizedTag) {
		return nil, apperr.Newf("Invalid image tag: %s", normalizedTag)
	}
	return &PublishConfig{Type: SourceTypeImage, Image: strings.TrimSpace(image), Tag: normalizedTag}, nil
}

// ApplicationAlertState tracks edge-triggered resource alert state.
type ApplicationAlertState struct {
	ID               string
	CreatedTime      time.Time
	Namespace        string
	ApplicationName  string
	Environment      string
	Metric           ResourceMetric
	Firing           bool
	FiringSince      *time.Time
	LastNotifiedTime *time.Time
}
