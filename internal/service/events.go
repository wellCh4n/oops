package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type PipelineNotificationType string

const (
	NotifyCreated        PipelineNotificationType = "CREATED"
	NotifyBuildSucceeded PipelineNotificationType = "BUILD_SUCCEEDED"
	NotifyDeploying      PipelineNotificationType = "DEPLOYING"
	NotifyRollingOut     PipelineNotificationType = "ROLLING_OUT"
	NotifyRolloutPaused  PipelineNotificationType = "ROLLOUT_PAUSED"
	NotifySucceeded      PipelineNotificationType = "SUCCEEDED"
	NotifyFailed         PipelineNotificationType = "FAILED"
	NotifyStopped        PipelineNotificationType = "STOPPED"
)

type PipelineNotificationEvent struct {
	Type            PipelineNotificationType
	PipelineID      string
	Namespace       string
	ApplicationName string
	Environment     string
	Branch          string
	DeployMode      domain.DeployMode
	Artifact        string
	OperatorID      string
	CreatedTime     time.Time
	Detail          string
}

func NewPipelineNotification(p *domain.Pipeline, typ PipelineNotificationType, detail string) PipelineNotificationEvent {
	var branch string
	if p.PublishConfig != nil {
		if p.PublishConfig.Type == domain.SourceTypeGit {
			branch = p.PublishConfig.Branch
		} else if p.PublishConfig.Type == domain.SourceTypeImage {
			branch = p.PublishConfig.Tag
		}
	}
	return PipelineNotificationEvent{
		Type:            typ,
		PipelineID:      p.ID,
		Namespace:       p.Namespace,
		ApplicationName: p.ApplicationName,
		Environment:     p.Environment,
		Branch:          branch,
		DeployMode:      p.DeployMode,
		Artifact:        p.Artifact,
		OperatorID:      p.OperatorID,
		CreatedTime:     p.CreatedTime,
		Detail:          detail,
	}
}

type ApplicationAlertType string

const (
	AlertFiring   ApplicationAlertType = "FIRING"
	AlertResolved ApplicationAlertType = "RESOLVED"
)

type ApplicationAlertEvent struct {
	Type             ApplicationAlertType
	Namespace        string
	ApplicationName  string
	Environment      string
	Metric           domain.ResourceMetric
	ThresholdPercent int
	SustainedMinutes int
	OffendingPods    []string
	OwnerUserID      string
	OccurredAt       time.Time
}

type RuntimeSpecChangedEvent struct {
	Environment     string
	Namespace       string
	ApplicationName string
	Replicas        *int
	CPURequest      string
	CPULimit        string
	MemoryRequest   string
	MemoryLimit     string
}

type ExpertConfigChangedEvent struct {
	Environment        string
	Namespace          string
	ApplicationName    string
	ServiceAccountName string
	PriorityManaged    bool
	Priority           string
	NodeNamesManaged   bool
	NodeNames          []string
}

// Notifier dispatches domain events asynchronously (notifications) or synchronously (lifecycle hooks).
type Notifier struct {
	externalMessages *ExternalMessageService
	users            *UserService
	onEnvChanged     func(envName string)
}

func NewNotifier(externalMessages *ExternalMessageService, users *UserService) *Notifier {
	return &Notifier{
		externalMessages: externalMessages,
		users:            users,
	}
}

func (n *Notifier) SetOnEnvironmentChanged(fn func(envName string)) {
	n.onEnvChanged = fn
}

func (n *Notifier) NotifyEnvironmentChanged(envName string) {
	if n != nil && n.onEnvChanged != nil {
		n.onEnvChanged(envName)
	}
}

func (n *Notifier) PublishPipelineNotification(event PipelineNotificationEvent) {
	if n == nil || n.externalMessages == nil || strings.TrimSpace(event.OperatorID) == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		n.handlePipelineNotification(ctx, event)
	}()
}

func (n *Notifier) handlePipelineNotification(ctx context.Context, event PipelineNotificationEvent) {
	operatorName := event.OperatorID
	if n.users != nil {
		if u, err := n.users.FindByID(ctx, event.OperatorID); err == nil && u != nil && strings.TrimSpace(u.Username) != "" {
			operatorName = u.Username
		}
	}
	timeStr := "-"
	if !event.CreatedTime.IsZero() {
		timeStr = event.CreatedTime.Format("2006-01-02 15:04:05")
	}
	modeStr := "-"
	if event.DeployMode != "" {
		modeStr = string(event.DeployMode)
	}
	msg := port.ExternalUserMessage{
		Title: "Oops 发布通知｜" + resolveNotificationTitle(event.Type),
		Level: resolveNotificationLevel(event.Type),
		Facts: []port.ExternalUserFact{
			{Label: "操作人", Value: valueOrDash(operatorName)},
			{Label: "应用", Value: event.Namespace + "/" + event.ApplicationName},
			{Label: "环境", Value: valueOrDash(event.Environment)},
			{Label: "分支", Value: valueOrDash(event.Branch)},
			{Label: "模式", Value: modeStr},
			{Label: "流水线", Value: valueOrDash(event.PipelineID)},
			{Label: "时间", Value: timeStr},
		},
		Detail:   event.Detail,
		Artifact: strings.TrimSpace(event.Artifact),
	}
	n.externalMessages.SendToUser(ctx, event.OperatorID, msg)
}

func (n *Notifier) PublishApplicationAlert(event ApplicationAlertEvent) {
	if n == nil || n.externalMessages == nil || strings.TrimSpace(event.OwnerUserID) == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		n.handleApplicationAlert(ctx, event)
	}()
}

func (n *Notifier) handleApplicationAlert(ctx context.Context, event ApplicationAlertEvent) {
	metricLabel := "CPU"
	if event.Metric == domain.ResourceMetricMemory {
		metricLabel = "内存"
	}
	var title, detail string
	var level port.ExternalMessageLevel
	if event.Type == AlertFiring {
		title = fmt.Sprintf("Oops 资源告警｜%s 使用率持续偏高", metricLabel)
		level = port.MessageLevelError
		detail = fmt.Sprintf("%s 使用率连续 %d 分钟超过 %d%%，受影响 Pod：%s",
			metricLabel, event.SustainedMinutes, event.ThresholdPercent, strings.Join(event.OffendingPods, ", "))
	} else {
		title = fmt.Sprintf("Oops 资源告警恢复｜%s 使用率已恢复正常", metricLabel)
		level = port.MessageLevelSuccess
		detail = fmt.Sprintf("%s 使用率已回落至阈值 %d%% 以下。", metricLabel, event.ThresholdPercent)
	}
	timeStr := "-"
	if !event.OccurredAt.IsZero() {
		timeStr = event.OccurredAt.Format("2006-01-02 15:04:05")
	}
	facts := []port.ExternalUserFact{
		{Label: "应用", Value: event.Namespace + "/" + event.ApplicationName},
		{Label: "环境", Value: valueOrDash(event.Environment)},
		{Label: "指标", Value: metricLabel},
		{Label: "时间", Value: timeStr},
	}
	if len(event.OffendingPods) > 0 {
		facts = append(facts, port.ExternalUserFact{Label: "Pod", Value: strings.Join(event.OffendingPods, ", ")})
	}
	n.externalMessages.SendToUser(ctx, event.OwnerUserID, port.ExternalUserMessage{
		Title:  title,
		Level:  level,
		Facts:  facts,
		Detail: detail,
	})
}

// HandleExternalUserDeactivated disables the corresponding OOPS user synchronously on inbound deactivation events.
func HandleExternalUserDeactivated(
	ctx context.Context,
	event port.ExternalUserDeactivatedEvent,
	extRepo port.ExternalAccountRepository,
	users *UserService,
) {
	slog.Info("Received external user deactivation event",
		"provider", event.Provider, "providerUserId", event.ProviderUserID, "email", event.Email)

	var userID string
	if strings.TrimSpace(event.ProviderUserID) != "" {
		if acc, err := extRepo.FindByProviderAndProviderUserID(ctx, event.Provider, event.ProviderUserID); err == nil && acc != nil && acc.UserID != "" {
			userID = acc.UserID
		}
	}
	if userID == "" && strings.TrimSpace(event.Email) != "" {
		if u, err := users.FindByEmail(ctx, event.Email); err == nil && u != nil {
			userID = u.ID
		}
	}
	if userID == "" {
		slog.Info("No linked OOPS account found for deactivated external user",
			"provider", event.Provider, "providerUserId", event.ProviderUserID)
		return
	}
	changed, err := users.DeactivateUser(ctx, userID)
	if err != nil {
		slog.Warn("Failed to deactivate OOPS user from external event", "userId", userID, "error", err)
		return
	}
	if changed {
		slog.Info("Disabled OOPS user following external deactivation event", "userId", userID, "provider", event.Provider)
	} else {
		slog.Info("Left OOPS user unchanged following external deactivation event", "userId", userID, "provider", event.Provider)
	}
}

func resolveNotificationTitle(t PipelineNotificationType) string {
	switch t {
	case NotifyCreated:
		return "发布任务已创建"
	case NotifyBuildSucceeded:
		return "构建成功"
	case NotifyDeploying:
		return "开始部署"
	case NotifyRollingOut:
		return "发布生效中"
	case NotifyRolloutPaused:
		return "灰度已就绪"
	case NotifySucceeded:
		return "发布成功"
	case NotifyFailed:
		return "发布失败"
	case NotifyStopped:
		return "发布已停止"
	default:
		return string(t)
	}
}

func resolveNotificationLevel(t PipelineNotificationType) port.ExternalMessageLevel {
	switch t {
	case NotifySucceeded:
		return port.MessageLevelSuccess
	case NotifyFailed:
		return port.MessageLevelError
	case NotifyBuildSucceeded, NotifyRolloutPaused:
		return port.MessageLevelWarning
	case NotifyStopped:
		return port.MessageLevelNeutral
	default:
		return port.MessageLevelInfo
	}
}

func valueOrDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
