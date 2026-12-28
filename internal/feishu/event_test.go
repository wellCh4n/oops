package feishu

import (
	"context"
	"testing"

	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func TestPublishesADeactivationWhenSomeoneLeaves(t *testing.T) {
	var published []port.ExternalUserDeactivatedEvent
	client := NewEventClient(config.FeishuConfig{
		Enabled:              true,
		AppID:                "cli_test",
		AppSecret:            "secret",
		SyncUserDeactivation: true,
	}, func(event port.ExternalUserDeactivatedEvent) {
		published = append(published, event)
	})

	err := client.Dispatch(context.Background(), []byte(`{"schema":"2.0",
                 "header":{"event_id":"evt-1","event_type":"contact.user.deleted_v3","create_time":"1608725989000",
                           "app_id":"cli_test","tenant_key":"tenant"},
                 "event":{"object":{"open_id":"ou_x","user_id":"e33ggbyz","name":"张三",
                                    "email":"zhangsan@example.com"}}}`))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if len(published) != 1 {
		t.Fatalf("published = %d", len(published))
	}
	if published[0].Provider != domain.ProviderFeishu {
		t.Fatalf("provider = %s", published[0].Provider)
	}
	if published[0].ProviderUserID != "e33ggbyz" {
		t.Fatalf("user id = %s", published[0].ProviderUserID)
	}
	if published[0].Email != "zhangsan@example.com" {
		t.Fatalf("email = %s", published[0].Email)
	}
}

func TestPrefersTheEnterpriseEmail(t *testing.T) {
	var published []port.ExternalUserDeactivatedEvent
	client := NewEventClient(config.FeishuConfig{Enabled: true, AppID: "cli_test", AppSecret: "secret", SyncUserDeactivation: true}, func(event port.ExternalUserDeactivatedEvent) {
		published = append(published, event)
	})

	err := client.Dispatch(context.Background(), []byte(`{"schema":"2.0",
                 "header":{"event_id":"evt-4","event_type":"contact.user.deleted_v3","create_time":"1608725989000"},
                 "event":{"object":{"user_id":"e33ggbyz","name":"张三","email":"personal@example.com",
                                    "enterprise_email":"zhangsan@corp.example.com"}}}`))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if len(published) != 1 || published[0].Email != "zhangsan@corp.example.com" {
		t.Fatalf("published = %+v", published)
	}
}

func TestToleratesAnEventWithoutAUserId(t *testing.T) {
	var published []port.ExternalUserDeactivatedEvent
	client := NewEventClient(config.FeishuConfig{Enabled: true, AppID: "cli_test", AppSecret: "secret", SyncUserDeactivation: true}, func(event port.ExternalUserDeactivatedEvent) {
		published = append(published, event)
	})

	err := client.Dispatch(context.Background(), []byte(`{"schema":"2.0",
                 "header":{"event_id":"evt-3","event_type":"contact.user.deleted_v3","create_time":"1608725989000"},
                 "event":{"object":{"open_id":"ou_x"}}}`))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if len(published) != 0 {
		t.Fatalf("published = %+v", published)
	}
}

func TestEventClientIsOptIn(t *testing.T) {
	cases := []struct {
		name    string
		cfg     config.FeishuConfig
		enabled bool
	}{
		{name: "nothing configured", cfg: config.FeishuConfig{}, enabled: false},
		{name: "only feishu enabled", cfg: config.FeishuConfig{Enabled: true}, enabled: false},
		{name: "only sync enabled", cfg: config.FeishuConfig{SyncUserDeactivation: true}, enabled: false},
		{name: "both on", cfg: config.FeishuConfig{Enabled: true, SyncUserDeactivation: true}, enabled: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			client := NewEventClient(testCase.cfg, nil)
			if client.Enabled() != testCase.enabled {
				t.Fatalf("enabled = %v, want %v", client.Enabled(), testCase.enabled)
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			client.Start(ctx)
		})
	}
}
