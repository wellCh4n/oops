package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
)

const accessTokenPrefix = "sk-oops-"

type UserService struct {
	repo UserRepository
}

func NewUserService(repo UserRepository) *UserService {
	return &UserService{repo: repo}
}

// EnsureDefaultAdmin creates the default admin user on first startup if no ADMIN exists.
func (s *UserService) EnsureDefaultAdmin(ctx context.Context, adminPassword string) error {
	exists, err := s.repo.ExistsByRole(ctx, domain.UserRoleAdmin)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if strings.TrimSpace(adminPassword) == "" {
		adminPassword = "admin123"
	}
	_, err = s.CreateUser(ctx, "admin", "admin@oops.local", adminPassword, domain.UserRoleAdmin)
	if err != nil {
		return err
	}
	slog.Info("Initialized default admin user", "username", "admin")
	return nil
}

func (s *UserService) FindByUsername(ctx context.Context, username string) (*domain.User, error) {
	return s.repo.FindByUsername(ctx, username)
}

func (s *UserService) FindByID(ctx context.Context, id string) (*domain.User, error) {
	return s.repo.FindByID(ctx, id)
}

func (s *UserService) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	return s.repo.FindByEmail(ctx, email)
}

func (s *UserService) FindByAccessToken(ctx context.Context, token string) (*domain.User, error) {
	return s.repo.FindByAccessToken(ctx, token)
}

func (s *UserService) FindByUsernameOrEmail(ctx context.Context, identifier string) (*domain.User, error) {
	return s.repo.FindByUsernameOrEmail(ctx, identifier)
}

func (s *UserService) FindOperatorByID(ctx context.Context, userID string) (domain.Operator, bool, error) {
	if strings.TrimSpace(userID) == "" {
		return domain.Operator{}, false, nil
	}
	u, err := s.repo.FindByID(ctx, userID)
	if err != nil || u == nil {
		return domain.Operator{}, false, err
	}
	return domain.Operator{UserID: u.ID, Role: u.Role, Enabled: u.Enabled}, true, nil
}

func (s *UserService) GetUsernameMapByIDs(ctx context.Context, ids []string) (map[string]string, error) {
	if len(ids) == 0 {
		return map[string]string{}, nil
	}
	users, err := s.repo.FindAllByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string, len(users))
	for _, u := range users {
		if _, exists := result[u.ID]; !exists {
			result[u.ID] = u.Username
		}
	}
	return result, nil
}

func (s *UserService) CheckPassword(user *domain.User, rawPassword string) bool {
	if user == nil {
		return false
	}
	return crypto.VerifyPassword(rawPassword, user.Password)
}

func (s *UserService) CreateUser(ctx context.Context, username, email, rawPassword string, role domain.UserRole) (*domain.User, error) {
	user := &domain.User{
		Username: username,
		Email:    email,
		Role:     role,
		Enabled:  true,
	}
	if strings.TrimSpace(rawPassword) != "" {
		hashed, err := crypto.HashPassword(rawPassword)
		if err != nil {
			return nil, err
		}
		user.Password = hashed
	}
	saved, err := s.repo.Save(ctx, user)
	if err != nil {
		return nil, err
	}
	slog.Info("User created", "userId", saved.ID, "username", saved.Username, "role", saved.Role)
	return saved, nil
}

func (s *UserService) ListUsers(ctx context.Context) ([]*domain.User, error) {
	return s.repo.FindAll(ctx)
}

func (s *UserService) ListUsersPage(ctx context.Context, keyword string, page, size int) (domain.PageResult[*domain.User], error) {
	return s.repo.FindPage(ctx, keyword, page, size)
}

func (s *UserService) DeleteUser(ctx context.Context, id string) error {
	if err := s.repo.DeleteByID(ctx, id); err != nil {
		return err
	}
	slog.Info("User deleted", "userId", id)
	return nil
}

func (s *UserService) UpdateMyProfile(ctx context.Context, userID, email string) error {
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return apperr.New("User not found")
	}
	user.Email = strings.TrimSpace(email)
	_, err = s.repo.Save(ctx, user)
	return err
}

func (s *UserService) ChangeMyPassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	if strings.TrimSpace(newPassword) == "" {
		return apperr.New("New password is required")
	}
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return apperr.New("User not found")
	}
	if !s.CheckPassword(user, oldPassword) {
		return apperr.New("Old password is incorrect")
	}
	hashed, err := crypto.HashPassword(newPassword)
	if err != nil {
		return err
	}
	user.Password = hashed
	if _, err = s.repo.Save(ctx, user); err != nil {
		return err
	}
	slog.Info("User password changed", "userId", userID)
	return nil
}

func (s *UserService) UpdateUser(ctx context.Context, id string, role domain.UserRole, email, rawPassword string, enabled *bool) error {
	user, err := s.repo.FindByID(ctx, id)
	if err != nil || user == nil {
		return err
	}
	if role != "" {
		if role != domain.UserRoleAdmin && role != domain.UserRoleUser {
			return apperr.Newf("Invalid user role: %s", role)
		}
		user.Role = role
	}
	user.Email = email
	if strings.TrimSpace(rawPassword) != "" {
		hashed, err := crypto.HashPassword(rawPassword)
		if err != nil {
			return err
		}
		user.Password = hashed
	}
	if enabled != nil {
		user.Enabled = *enabled
	}
	if _, err = s.repo.Save(ctx, user); err != nil {
		return err
	}
	slog.Info("User updated", "userId", id, "role", user.Role, "enabled", user.Enabled, "passwordChanged", strings.TrimSpace(rawPassword) != "")
	return nil
}

func (s *UserService) DeactivateUser(ctx context.Context, id string) (bool, error) {
	user, err := s.repo.FindByID(ctx, id)
	if err != nil || user == nil || !user.Enabled {
		return false, err
	}
	if user.Role == domain.UserRoleAdmin {
		count, err := s.repo.CountEnabledByRole(ctx, domain.UserRoleAdmin)
		if err != nil {
			return false, err
		}
		if count <= 1 {
			slog.Warn("Refusing to disable user — it is the last enabled admin", "userId", id)
			return false, nil
		}
	}
	user.Enabled = false
	_, err = s.repo.Save(ctx, user)
	return err == nil, err
}

func (s *UserService) ResetMyAccessToken(ctx context.Context, userID string) (string, error) {
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if user == nil {
		return "", apperr.New("User not found")
	}
	token := accessTokenPrefix + crypto.NewNanoID()
	user.AccessToken = &token
	if _, err := s.repo.Save(ctx, user); err != nil {
		return "", err
	}
	slog.Info("User access token reset", "userId", userID)
	return token, nil
}

// --- External Account & Message Services ---

type ExternalAccountService struct {
	strategies map[string]ExternalAuthStrategy
}

func NewExternalAccountService(strategies ...ExternalAuthStrategy) *ExternalAccountService {
	m := make(map[string]ExternalAuthStrategy, len(strategies))
	for _, st := range strategies {
		if st != nil {
			m[strings.ToLower(string(st.Provider()))] = st
		}
	}
	return &ExternalAccountService{strategies: m}
}

func (s *ExternalAccountService) GetEnabledProviders() []string {
	out := make([]string, 0, len(s.strategies))
	for name, st := range s.strategies {
		if st.IsEnabled() {
			out = append(out, name)
		}
	}
	return out
}

func (s *ExternalAccountService) GetLoginURL(provider string) (string, error) {
	st, err := s.getEnabledStrategy(provider)
	if err != nil {
		return "", err
	}
	return st.LoginURL(), nil
}

func (s *ExternalAccountService) Authenticate(ctx context.Context, provider, code string) (string, error) {
	st, err := s.getEnabledStrategy(provider)
	if err != nil {
		return "", err
	}
	token, err := st.Authenticate(ctx, code)
	if err != nil {
		detail := strings.TrimSpace(err.Error())
		if detail == "" {
			return "", apperr.Wrap("Authentication failed", err)
		}
		return "", apperr.Wrap("Authentication failed: "+detail, err)
	}
	return token, nil
}

func (s *ExternalAccountService) getEnabledStrategy(provider string) (ExternalAuthStrategy, error) {
	st, ok := s.strategies[strings.ToLower(strings.TrimSpace(provider))]
	if !ok {
		return nil, apperr.Newf("Unsupported external login provider: %s", provider)
	}
	if !st.IsEnabled() {
		return nil, apperr.Newf("External login provider is disabled: %s", provider)
	}
	return st, nil
}

type ExternalMessageService struct {
	strategies []ExternalMessageStrategy
}

func NewExternalMessageService(strategies ...ExternalMessageStrategy) *ExternalMessageService {
	out := make([]ExternalMessageStrategy, 0, len(strategies))
	for _, st := range strategies {
		if st != nil {
			out = append(out, st)
		}
	}
	return &ExternalMessageService{strategies: out}
}

func (s *ExternalMessageService) SendToUser(ctx context.Context, userID string, msg domain.ExternalUserMessage) {
	for _, st := range s.strategies {
		if st.IsEnabled() {
			if err := st.SendToUser(ctx, userID, msg); err != nil {
				slog.Warn("External message send failed", "provider", st.Provider(), "userId", userID, "error", err)
			}
		}
	}
}
