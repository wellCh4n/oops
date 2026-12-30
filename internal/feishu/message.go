package feishu

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
)

const cardTag = "tag"

// UserAccountFinder looks up a linked external account for an OOPS user.
type UserAccountFinder interface {
	FindByProviderAndUserID(ctx context.Context, provider domain.ExternalAccountProvider, userID string) (*domain.ExternalAccount, error)
}

// MessageStrategy sends interactive Feishu cards to linked users.
type MessageStrategy struct {
	config   config.FeishuConfig
	accounts UserAccountFinder
	client   *lark.Client
}

// NewMessageStrategy constructs a Feishu message strategy.
func NewMessageStrategy(cfg config.FeishuConfig, accounts UserAccountFinder) *MessageStrategy {
	return NewMessageStrategyWithClient(cfg, accounts, lark.NewClient(cfg.AppID, cfg.AppSecret))
}

// NewMessageStrategyWithClient constructs a Feishu message strategy with a custom SDK client.
func NewMessageStrategyWithClient(cfg config.FeishuConfig, accounts UserAccountFinder, client *lark.Client) *MessageStrategy {
	return &MessageStrategy{config: cfg, accounts: accounts, client: client}
}

func (s *MessageStrategy) Provider() domain.ExternalAccountProvider {
	return domain.ProviderFeishu
}

func (s *MessageStrategy) IsEnabled() bool {
	return s.config.Enabled
}

func (s *MessageStrategy) SendToUser(ctx context.Context, userID string, msg domain.ExternalUserMessage) error {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(msg.Title) == "" {
		return nil
	}
	account, err := s.accounts.FindByProviderAndUserID(ctx, domain.ProviderFeishu, userID)
	if err != nil {
		return err
	}
	if account == nil || strings.TrimSpace(account.ProviderUserID) == "" {
		return nil
	}

	content, err := json.Marshal(BuildCard(msg))
	if err != nil {
		slog.Warn("Failed to marshal Feishu notification card", "userId", userID, "error", err)
		return nil
	}

	resp, err := s.client.Im.Message.Create(ctx, larkim.NewCreateMessageReqBuilder().
		ReceiveIdType(larkim.CreateMessageV1ReceiveIDTypeUserId).
		Body(larkim.NewCreateMessageReqBodyBuilder().
			ReceiveId(account.ProviderUserID).
			MsgType("interactive").
			Content(string(content)).
			Uuid(crypto.NewNanoID()).
			Build()).
		Build())
	if err != nil {
		slog.Warn("Failed to send Feishu notification", "userId", userID, "error", err)
		return nil
	}
	if !resp.Success() {
		slog.Warn("Feishu notification rejected", "userId", userID, "code", resp.Code, "msg", resp.Msg)
	}
	return nil
}

// BuildCard formats an ExternalUserMessage as a Feishu interactive card.
func BuildCard(message domain.ExternalUserMessage) map[string]any {
	card := map[string]any{
		"header": map[string]any{
			"template": resolveTemplate(message.Level),
			"title":    map[string]any{cardTag: "plain_text", "content": message.Title},
		},
	}
	elements := []map[string]any{
		{cardTag: "div", "fields": buildFactFields(message.Facts)},
	}
	if strings.TrimSpace(message.Artifact) != "" {
		elements = append(elements, map[string]any{
			cardTag: "div",
			"text":  markdown("**制品**\n" + message.Artifact),
		})
	}
	if strings.TrimSpace(message.Detail) != "" {
		elements = append(elements, map[string]any{
			cardTag: "div",
			"text":  markdown("**说明**\n" + message.Detail),
		})
	}
	card["elements"] = elements
	return card
}

func buildFactFields(facts []domain.ExternalUserFact) []map[string]any {
	fields := make([]map[string]any, 0, len(facts))
	for _, fact := range facts {
		if strings.TrimSpace(fact.Label) == "" {
			continue
		}
		value := fact.Value
		if value == "" {
			value = "-"
		}
		fields = append(fields, map[string]any{
			"is_short": true,
			"text":     markdown("**" + fact.Label + "**\n" + value),
		})
	}
	return fields
}

func markdown(content string) map[string]any {
	return map[string]any{cardTag: "lark_md", "content": content}
}

func resolveTemplate(level domain.ExternalMessageLevel) string {
	switch level {
	case domain.MessageLevelSuccess:
		return "green"
	case domain.MessageLevelError:
		return "red"
	case domain.MessageLevelWarning:
		return "orange"
	case domain.MessageLevelNeutral:
		return "grey"
	default:
		return "blue"
	}
}
