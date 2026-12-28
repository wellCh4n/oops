package feishu

import (
	"context"
	"log"
	"strings"

	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkcontact "github.com/larksuite/oapi-sdk-go/v3/service/contact/v3"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

// EventHandler receives provider-neutral deactivation events.
type EventHandler func(event port.ExternalUserDeactivatedEvent)

// EventClient receives Feishu event subscriptions over the SDK long connection.
type EventClient struct {
	config     config.FeishuConfig
	handler    EventHandler
	dispatcher *dispatcher.EventDispatcher
	client     *larkws.Client
}

// NewEventClient constructs a Feishu event client. The long connection is only
// opened when both feishu.enabled and feishu.sync-user-deactivation are true.
func NewEventClient(cfg config.FeishuConfig, handler EventHandler) *EventClient {
	client := &EventClient{config: cfg, handler: handler}
	client.dispatcher = dispatcher.NewEventDispatcher("", "").
		OnP2UserDeletedV3(func(ctx context.Context, event *larkcontact.P2UserDeletedV3) error {
			client.onUserDeleted(event)
			return nil
		})
	client.client = larkws.NewClient(cfg.AppID, cfg.AppSecret, larkws.WithEventHandler(client.dispatcher))
	return client
}

// Enabled reports whether resignation syncing is opted in.
func (c *EventClient) Enabled() bool {
	return c.config.Enabled && c.config.SyncUserDeactivation
}

// Start dials Feishu asynchronously so an unreachable provider never blocks startup.
func (c *EventClient) Start(ctx context.Context) {
	if !c.Enabled() {
		return
	}
	go func() {
		if err := c.client.Start(ctx); err != nil {
			log.Printf("Feishu event long connection failed to start, resignation events will not arrive: %v", err)
			return
		}
		log.Printf("Feishu event long connection established, syncing user deactivation")
	}()
}

// Dispatch delivers a raw event payload through the same dispatcher the connection feeds.
func (c *EventClient) Dispatch(ctx context.Context, payload []byte) error {
	_, err := c.dispatcher.Do(ctx, payload)
	return err
}

func (c *EventClient) onUserDeleted(event *larkcontact.P2UserDeletedV3) {
	var deleted *larkcontact.UserEvent
	if event != nil && event.Event != nil {
		deleted = event.Event.Object
	}
	if deleted == nil || deleted.UserId == nil || strings.TrimSpace(*deleted.UserId) == "" {
		log.Printf("Feishu user deletion event carries no user id, ignoring")
		return
	}
	name := ""
	if deleted.Name != nil {
		name = *deleted.Name
	}
	log.Printf("Feishu reported user %s (%s) as removed from the organisation", *deleted.UserId, name)
	if c.handler == nil {
		return
	}
	c.handler(port.ExternalUserDeactivatedEvent{
		Provider:       domain.ProviderFeishu,
		ProviderUserID: *deleted.UserId,
		Email:          resolveDeletedEmail(deleted),
	})
}

func resolveDeletedEmail(deleted *larkcontact.UserEvent) string {
	if deleted.EnterpriseEmail != nil && strings.TrimSpace(*deleted.EnterpriseEmail) != "" {
		return *deleted.EnterpriseEmail
	}
	if deleted.Email != nil && strings.TrimSpace(*deleted.Email) != "" {
		return *deleted.Email
	}
	return ""
}
