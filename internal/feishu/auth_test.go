package feishu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func TestLoginURLContainsAppIDAndRedirect(t *testing.T) {
	strategy := NewAuthStrategy(config.FeishuConfig{
		Enabled:     true,
		AppID:       "cli_test",
		AppSecret:   "secret",
		RedirectURI: "https://oops.example/auth/feishu/callback",
	}, newMemoryAccounts(), newMemoryUsers(), crypto.NewJWTManager("0123456789abcdef0123456789abcdef", time.Hour))

	loginURL := strategy.LoginURL()
	parsed, err := url.Parse(loginURL)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Query().Get("app_id") != "cli_test" {
		t.Fatalf("app_id = %s", parsed.Query().Get("app_id"))
	}
	if parsed.Query().Get("redirect_uri") != "https://oops.example/auth/feishu/callback" {
		t.Fatalf("redirect_uri = %s", parsed.Query().Get("redirect_uri"))
	}
	if parsed.Query().Get("state") != "feishu" {
		t.Fatalf("state = %s", parsed.Query().Get("state"))
	}
	if !strategy.IsEnabled() {
		t.Fatal("expected enabled")
	}
	if strategy.Provider() != domain.ProviderFeishu {
		t.Fatalf("provider = %s", strategy.Provider())
	}
}

func TestAuthenticateCreatesUserAndReturnsJWT(t *testing.T) {
	server := newFeishuAPIServer(t)
	defer server.Close()

	users := newMemoryUsers()
	accounts := newMemoryAccounts()
	jwt := crypto.NewJWTManager("0123456789abcdef0123456789abcdef", time.Hour)
	client := lark.NewClient("cli_test", "secret", lark.WithOpenBaseUrl(server.URL))
	strategy := NewAuthStrategyWithClient(config.FeishuConfig{
		Enabled:     true,
		AppID:       "cli_test",
		AppSecret:   "secret",
		RedirectURI: "https://oops.example/callback",
	}, accounts, users, jwt, client)

	token, err := strategy.Authenticate(context.Background(), "auth-code")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	claims, err := jwt.Parse(token)
	if err != nil {
		t.Fatalf("parse jwt: %v", err)
	}
	if claims.Subject != "张三" {
		t.Fatalf("username = %s", claims.Subject)
	}
	if len(users.byID) != 1 {
		t.Fatalf("users = %d", len(users.byID))
	}
	account, err := accounts.FindByProviderAndProviderUserID(context.Background(), domain.ProviderFeishu, "e33ggbyz")
	if err != nil || account == nil {
		t.Fatalf("account missing: %v", err)
	}
	if account.Email != "zhangsan@corp.example.com" {
		t.Fatalf("email = %s", account.Email)
	}
}

func TestResolveEmailPrefersEnterpriseAddress(t *testing.T) {
	if got := resolveEmail("corp@example.com", "user@example.com", "uid"); got != "corp@example.com" {
		t.Fatalf("email = %s", got)
	}
	if got := resolveEmail("", "user@example.com", "uid"); got != "user@example.com" {
		t.Fatalf("email = %s", got)
	}
	if got := resolveEmail("", "", "user/id"); !strings.HasSuffix(got, "@feishu.invalid") {
		t.Fatalf("fallback email = %s", got)
	}
}

func newFeishuAPIServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	writeJSON := func(writer http.ResponseWriter, payload any) {
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(payload)
	}
	mux.HandleFunc("/open-apis/auth/v3/app_access_token/internal", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, map[string]any{
			"code":             0,
			"app_access_token": "app-token",
			"expire":           7200,
		})
	})
	mux.HandleFunc("/open-apis/auth/v3/tenant_access_token/internal", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, map[string]any{
			"code":                0,
			"tenant_access_token": "tenant-token",
			"expire":              7200,
		})
	})
	mux.HandleFunc("/open-apis/authen/v1/access_token", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, map[string]any{
			"code": 0,
			"msg":  "ok",
			"data": map[string]any{"access_token": "user-token"},
		})
	})
	mux.HandleFunc("/open-apis/authen/v1/user_info", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, map[string]any{
			"code": 0,
			"msg":  "ok",
			"data": map[string]any{
				"name":             "张三",
				"user_id":          "e33ggbyz",
				"email":            "personal@example.com",
				"enterprise_email": "zhangsan@corp.example.com",
			},
		})
	})
	return httptest.NewServer(mux)
}

type memoryUsers struct {
	byID    map[string]*domain.User
	byEmail map[string]*domain.User
}

func newMemoryUsers() *memoryUsers {
	return &memoryUsers{byID: map[string]*domain.User{}, byEmail: map[string]*domain.User{}}
}

func (m *memoryUsers) FindByUsername(context.Context, string) (*domain.User, error) { return nil, nil }
func (m *memoryUsers) FindByID(_ context.Context, id string) (*domain.User, error) {
	return m.byID[id], nil
}
func (m *memoryUsers) FindByEmail(_ context.Context, email string) (*domain.User, error) {
	return m.byEmail[email], nil
}
func (m *memoryUsers) FindByAccessToken(context.Context, string) (*domain.User, error) {
	return nil, nil
}
func (m *memoryUsers) FindAllByIDs(context.Context, []string) ([]*domain.User, error) {
	return nil, nil
}
func (m *memoryUsers) FindByUsernameOrEmail(context.Context, string) (*domain.User, error) {
	return nil, nil
}
func (m *memoryUsers) Save(_ context.Context, user *domain.User) (*domain.User, error) {
	m.byID[user.ID] = user
	if user.Email != "" {
		m.byEmail[user.Email] = user
	}
	return user, nil
}
func (m *memoryUsers) FindAll(context.Context) ([]*domain.User, error) { return nil, nil }
func (m *memoryUsers) FindPage(context.Context, string, int, int) (port.PageResult[*domain.User], error) {
	return port.PageResult[*domain.User]{}, nil
}
func (m *memoryUsers) DeleteByID(context.Context, string) error { return nil }
func (m *memoryUsers) ExistsByRole(context.Context, domain.UserRole) (bool, error) {
	return false, nil
}
func (m *memoryUsers) CountEnabledByRole(context.Context, domain.UserRole) (int64, error) {
	return 0, nil
}

type memoryAccounts struct {
	byProviderUser map[string]*domain.ExternalAccount
	byUser         map[string]*domain.ExternalAccount
}

func newMemoryAccounts() *memoryAccounts {
	return &memoryAccounts{
		byProviderUser: map[string]*domain.ExternalAccount{},
		byUser:         map[string]*domain.ExternalAccount{},
	}
}

func (m *memoryAccounts) FindByProviderAndProviderUserID(_ context.Context, provider domain.ExternalAccountProvider, providerUserID string) (*domain.ExternalAccount, error) {
	return m.byProviderUser[string(provider)+"|"+providerUserID], nil
}
func (m *memoryAccounts) FindByProviderAndUserID(_ context.Context, provider domain.ExternalAccountProvider, userID string) (*domain.ExternalAccount, error) {
	return m.byUser[string(provider)+"|"+userID], nil
}
func (m *memoryAccounts) Save(_ context.Context, account *domain.ExternalAccount) (*domain.ExternalAccount, error) {
	m.byProviderUser[string(account.Provider)+"|"+account.ProviderUserID] = account
	m.byUser[string(account.Provider)+"|"+account.UserID] = account
	return account, nil
}
