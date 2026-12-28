package port

import (
	"context"

	"github.com/wellch4n/oops/internal/domain"
)

type ExternalMessageLevel string

const (
	MessageLevelInfo    ExternalMessageLevel = "INFO"
	MessageLevelSuccess ExternalMessageLevel = "SUCCESS"
	MessageLevelWarning ExternalMessageLevel = "WARNING"
	MessageLevelError   ExternalMessageLevel = "ERROR"
	MessageLevelNeutral ExternalMessageLevel = "NEUTRAL"
)

type ExternalUserFact struct {
	Label string
	Value string
}

type ExternalUserMessage struct {
	Title    string
	Level    ExternalMessageLevel
	Facts    []ExternalUserFact
	Detail   string
	Artifact string
}

type ExternalAuthStrategy interface {
	Provider() domain.ExternalAccountProvider
	IsEnabled() bool
	LoginURL() string
	Authenticate(ctx context.Context, code string) (string, error) // returns OOPS JWT token
}

type ExternalMessageStrategy interface {
	Provider() domain.ExternalAccountProvider
	IsEnabled() bool
	SendToUser(ctx context.Context, userID string, msg ExternalUserMessage) error
}

// ExternalUserDeactivatedEvent is published by inbound identity adapters (e.g. Feishu WS).
type ExternalUserDeactivatedEvent struct {
	Provider       domain.ExternalAccountProvider
	ProviderUserID string
	Email          string
}
