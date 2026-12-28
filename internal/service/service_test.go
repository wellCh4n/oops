package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type stubUserRepo struct {
	users map[string]*domain.User
}

func newStubUserRepo() *stubUserRepo { return &stubUserRepo{users: map[string]*domain.User{}} }

func (r *stubUserRepo) FindByUsername(_ context.Context, username string) (*domain.User, error) {
	for _, u := range r.users {
		if u.Username == username {
			return u, nil
		}
	}
	return nil, nil
}
func (r *stubUserRepo) FindByID(_ context.Context, id string) (*domain.User, error) {
	return r.users[id], nil
}
func (r *stubUserRepo) FindByEmail(_ context.Context, email string) (*domain.User, error) {
	for _, u := range r.users {
		if u.Email == email {
			return u, nil
		}
	}
	return nil, nil
}
func (r *stubUserRepo) FindByAccessToken(_ context.Context, token string) (*domain.User, error) {
	for _, u := range r.users {
		if u.AccessToken != nil && *u.AccessToken == token {
			return u, nil
		}
	}
	return nil, nil
}
func (r *stubUserRepo) FindAllByIDs(_ context.Context, ids []string) ([]*domain.User, error) {
	var out []*domain.User
	for _, id := range ids {
		if u, ok := r.users[id]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}
func (r *stubUserRepo) FindByUsernameOrEmail(ctx context.Context, identifier string) (*domain.User, error) {
	if u, _ := r.FindByUsername(ctx, identifier); u != nil {
		return u, nil
	}
	return r.FindByEmail(ctx, identifier)
}
func (r *stubUserRepo) Save(_ context.Context, user *domain.User) (*domain.User, error) {
	if user.ID == "" {
		user.ID = "u-" + user.Username
		user.CreatedTime = time.Now()
	}
	r.users[user.ID] = user
	return user, nil
}
func (r *stubUserRepo) FindAll(_ context.Context) ([]*domain.User, error) {
	var out []*domain.User
	for _, u := range r.users {
		out = append(out, u)
	}
	return out, nil
}
func (r *stubUserRepo) FindPage(_ context.Context, _ string, _, size int) (port.PageResult[*domain.User], error) {
	all, _ := r.FindAll(context.Background())
	return port.NewPageResult(all, int64(len(all)), size), nil
}
func (r *stubUserRepo) DeleteByID(_ context.Context, id string) error {
	delete(r.users, id)
	return nil
}
func (r *stubUserRepo) ExistsByRole(_ context.Context, role domain.UserRole) (bool, error) {
	for _, u := range r.users {
		if u.Role == role {
			return true, nil
		}
	}
	return false, nil
}
func (r *stubUserRepo) CountEnabledByRole(_ context.Context, role domain.UserRole) (int64, error) {
	var count int64
	for _, u := range r.users {
		if u.Role == role && u.Enabled {
			count++
		}
	}
	return count, nil
}

func TestUserServiceDeactivateProtectsLastAdmin(t *testing.T) {
	repo := newStubUserRepo()
	svc := NewUserService(repo)
	ctx := context.Background()

	require.NoError(t, svc.EnsureDefaultAdmin(ctx, "secret123"))
	admin, err := svc.FindByUsername(ctx, "admin")
	require.NoError(t, err)
	require.NotNil(t, admin)
	assert.True(t, svc.CheckPassword(admin, "secret123"))

	// Cannot deactivate the last enabled admin
	changed, err := svc.DeactivateUser(ctx, admin.ID)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.True(t, admin.Enabled)

	// Regular user can be deactivated
	user, err := svc.CreateUser(ctx, "alice", "alice@example.com", "pw123", domain.UserRoleUser)
	require.NoError(t, err)
	changed, err = svc.DeactivateUser(ctx, user.ID)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.False(t, user.Enabled)

	// Access token reset starts with sk-oops-
	tok, err := svc.ResetMyAccessToken(ctx, admin.ID)
	require.NoError(t, err)
	assert.True(t, len(tok) > 10 && tok[:8] == "sk-oops-")
}

func TestFeatureServiceAndSandboxRuntimes(t *testing.T) {
	cfg := config.Defaults()
	cfg.Oops.Feishu.Enabled = true
	cfg.Oops.IDE.Enabled = true
	cfg.Oops.IDE.Domain = "ide.example.com"
	cfg.Oops.IDE.HTTPS = true
	cfg.Oops.ObjectStorage.Enabled = true
	cfg.Oops.Sandbox.Images = []string{"python:3.12-slim", "node:20-slim"}

	fv := NewFeatureService(cfg).GetFeatures()
	assert.True(t, fv.Feishu)
	assert.True(t, fv.IDE)
	require.NotNil(t, fv.IDEHost)
	assert.Equal(t, "ide.example.com", *fv.IDEHost)
	assert.True(t, fv.IDEHTTPS)
	assert.True(t, fv.ObjectStorage)

	sb := NewSandboxService(nil, nil, nil, cfg.Oops.Sandbox)
	runtimes := sb.ListRuntimes()
	assert.Equal(t, []string{"alpine-mate", "node:20-slim", "python:3.12-slim"}, runtimes)
}
