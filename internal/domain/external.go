package domain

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

// ExternalUserDeactivatedEvent is emitted by inbound identity providers (e.g. Feishu WS).
type ExternalUserDeactivatedEvent struct {
	Provider       ExternalAccountProvider
	ProviderUserID string
	Email          string
}
