package feishu

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
	larkauthen "github.com/larksuite/oapi-sdk-go/v3/service/authen/v1"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
)

var emailSanitizer = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// ExternalAccountStore is the minimal account persistence surface required by Feishu OAuth.
type ExternalAccountStore interface {
	FindByProviderAndProviderUserID(ctx context.Context, provider domain.ExternalAccountProvider, providerUserID string) (*domain.ExternalAccount, error)
	Save(ctx context.Context, account *domain.ExternalAccount) (*domain.ExternalAccount, error)
}

// UserStore is the minimal user persistence surface required by Feishu OAuth.
type UserStore interface {
	FindByID(ctx context.Context, id string) (*domain.User, error)
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	Save(ctx context.Context, user *domain.User) (*domain.User, error)
}

// AuthStrategy implements Feishu OAuth login.
type AuthStrategy struct {
	config   config.FeishuConfig
	accounts ExternalAccountStore
	users    UserStore
	jwt      *crypto.JWTManager
	client   *lark.Client
}

// NewAuthStrategy constructs a Feishu auth strategy.
func NewAuthStrategy(cfg config.FeishuConfig, accounts ExternalAccountStore, users UserStore, jwt *crypto.JWTManager) *AuthStrategy {
	return NewAuthStrategyWithClient(cfg, accounts, users, jwt, lark.NewClient(cfg.AppID, cfg.AppSecret))
}

// NewAuthStrategyWithClient constructs a Feishu auth strategy with a custom SDK client.
func NewAuthStrategyWithClient(cfg config.FeishuConfig, accounts ExternalAccountStore, users UserStore, jwt *crypto.JWTManager, client *lark.Client) *AuthStrategy {
	return &AuthStrategy{
		config:   cfg,
		accounts: accounts,
		users:    users,
		jwt:      jwt,
		client:   client,
	}
}

func (s *AuthStrategy) Provider() domain.ExternalAccountProvider {
	return domain.ProviderFeishu
}

func (s *AuthStrategy) IsEnabled() bool {
	return s.config.Enabled
}

func (s *AuthStrategy) LoginURL() string {
	return "https://open.feishu.cn/open-apis/authen/v1/authorize" +
		"?app_id=" + s.config.AppID +
		"&redirect_uri=" + url.QueryEscape(s.config.RedirectURI) +
		"&state=feishu"
}

func (s *AuthStrategy) Authenticate(ctx context.Context, code string) (string, error) {
	tokenResp, err := s.client.Authen.AccessToken.Create(ctx, larkauthen.NewCreateAccessTokenReqBuilder().
		Body(larkauthen.NewCreateAccessTokenReqBodyBuilder().
			GrantType("authorization_code").
			Code(code).
			Build()).
		Build())
	if err != nil {
		return "", fmt.Errorf("Feishu API error: %w", err)
	}
	if !tokenResp.Success() {
		return "", fmt.Errorf("Failed to get access token: %s, code: %d", tokenResp.Msg, tokenResp.Code)
	}
	if tokenResp.Data == nil || tokenResp.Data.AccessToken == nil || strings.TrimSpace(*tokenResp.Data.AccessToken) == "" {
		return "", fmt.Errorf("Failed to get access token: empty token")
	}

	userInfoResp, err := s.client.Authen.UserInfo.Get(ctx, larkcore.WithUserAccessToken(*tokenResp.Data.AccessToken))
	if err != nil {
		return "", fmt.Errorf("Feishu API error: %w", err)
	}
	if !userInfoResp.Success() {
		return "", fmt.Errorf("Failed to get user info: %s, code: %d", userInfoResp.Msg, userInfoResp.Code)
	}
	if userInfoResp.Data == nil {
		return "", fmt.Errorf("Feishu user id is missing")
	}

	providerUserID := larkcore.StringValue(userInfoResp.Data.UserId)
	if !hasText(providerUserID) {
		return "", fmt.Errorf("Feishu user id is missing")
	}
	email := resolveEmail(
		larkcore.StringValue(userInfoResp.Data.EnterpriseEmail),
		larkcore.StringValue(userInfoResp.Data.Email),
		providerUserID,
	)

	existing, err := s.accounts.FindByProviderAndProviderUserID(ctx, domain.ProviderFeishu, providerUserID)
	if err != nil {
		return "", err
	}

	var user *domain.User
	if existing != nil {
		user, err = s.users.FindByID(ctx, existing.UserID)
		if err != nil {
			return "", err
		}
		if user == nil {
			user, err = s.findOrCreateUser(ctx, larkcore.StringValue(userInfoResp.Data.Name), email)
			if err != nil {
				return "", err
			}
			existing.UserID = user.ID
			existing.Email = email
			if _, err = s.accounts.Save(ctx, existing); err != nil {
				return "", err
			}
		}
	} else {
		user, err = s.findOrCreateUser(ctx, larkcore.StringValue(userInfoResp.Data.Name), email)
		if err != nil {
			return "", err
		}
		account := &domain.ExternalAccount{
			ID:             crypto.NewNanoID(),
			CreatedTime:    time.Now(),
			Provider:       domain.ProviderFeishu,
			ProviderUserID: providerUserID,
			UserID:         user.ID,
			Email:          email,
		}
		if _, err = s.accounts.Save(ctx, account); err != nil {
			return "", err
		}
	}

	if user == nil {
		return "", fmt.Errorf("Account is disabled")
	}
	if !user.Enabled {
		return "", fmt.Errorf("Account is disabled")
	}
	return s.jwt.Generate(user.ID, user.Username, string(user.Role))
}

func (s *AuthStrategy) findOrCreateUser(ctx context.Context, name, email string) (*domain.User, error) {
	existing, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	username := name
	if !hasText(username) {
		username = fmt.Sprintf("feishu_%d", time.Now().UnixMilli())
	}
	user := &domain.User{
		ID:          crypto.NewNanoID(),
		CreatedTime: time.Now(),
		Username:    username,
		Email:       email,
		Role:        domain.UserRoleUser,
		Enabled:     true,
	}
	return s.users.Save(ctx, user)
}

func resolveEmail(enterpriseEmail, userEmail, providerUserID string) string {
	if hasText(enterpriseEmail) {
		return enterpriseEmail
	}
	if hasText(userEmail) {
		return userEmail
	}
	return "feishu_" + emailSanitizer.ReplaceAllString(providerUserID, "_") + "@feishu.invalid"
}

func hasText(value string) bool {
	return strings.TrimSpace(value) != ""
}
