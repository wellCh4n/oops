package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/wellch4n/oops/internal/domain"
)

type UserRepository struct{ db *sql.DB }

func NewUserRepository(db *sql.DB) *UserRepository { return &UserRepository{db} }

type ExternalAccountRepository struct{ db *sql.DB }

func NewExternalAccountRepository(db *sql.DB) *ExternalAccountRepository {
	return &ExternalAccountRepository{db}
}

type NamespaceRepository struct{ db *sql.DB }

func NewNamespaceRepository(db *sql.DB) *NamespaceRepository { return &NamespaceRepository{db} }

const userColumns = "id,created_time,username,email,password,role,access_token,COALESCE(enabled,1)"
const selectUser = "SELECT " + userColumns + " FROM `user`"

func scanUser(s row) (*domain.User, error) {
	u := new(domain.User)
	err := s.Scan(&u.ID, nullable(&u.CreatedTime), nullable(&u.Username), nullable(&u.Email), nullable(&u.Password), nullable(&u.Role), &u.AccessToken, &u.Enabled)
	return u, err
}

func uniqueUser(ctx context.Context, q dbtx, query string, args ...any) (*domain.User, error) {
	items, err := many(ctx, q, scanUser, query+" LIMIT 2", args...)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	if len(items) > 1 {
		return nil, fmt.Errorf("query returned more than one user")
	}
	return items[0], nil
}

func (r *UserRepository) FindByUsername(ctx context.Context, value string) (*domain.User, error) {
	return uniqueUser(ctx, r.db, selectUser+" WHERE username=?", value)
}

func (r *UserRepository) FindByID(ctx context.Context, value string) (*domain.User, error) {
	return one(ctx, r.db, scanUser, selectUser+" WHERE id=?", value)
}

func (r *UserRepository) FindByEmail(ctx context.Context, value string) (*domain.User, error) {
	return uniqueUser(ctx, r.db, selectUser+" WHERE email=?", value)
}

func (r *UserRepository) FindByAccessToken(ctx context.Context, value string) (*domain.User, error) {
	return one(ctx, r.db, scanUser, selectUser+" WHERE access_token=?", value)
}

func (r *UserRepository) FindByUsernameOrEmail(ctx context.Context, identifier string) (*domain.User, error) {
	user, err := r.FindByUsername(ctx, identifier)
	if user != nil || err != nil {
		return user, err
	}
	return r.FindByEmail(ctx, identifier)
}

func (r *UserRepository) FindAllByIDs(ctx context.Context, ids []string) ([]*domain.User, error) {
	if len(ids) == 0 {
		return []*domain.User{}, nil
	}
	return many(ctx, r.db, scanUser, selectUser+" WHERE id IN ("+placeholders(len(ids))+")", values(ids)...)
}

func (r *UserRepository) FindAll(ctx context.Context) ([]*domain.User, error) {
	return many(ctx, r.db, scanUser, selectUser)
}

func (r *UserRepository) FindPage(ctx context.Context, keyword string, page, size int) (domain.PageResult[*domain.User], error) {
	like := "%" + keyword + "%"
	return pageOf(ctx, r.db, scanUser, userColumns, "FROM `user` WHERE LOWER(username) LIKE LOWER(?) OR LOWER(COALESCE(email,'')) LIKE LOWER(?)", "created_time DESC", []any{like, like}, nil, page, size)
}

func (r *UserRepository) Save(ctx context.Context, user *domain.User) (*domain.User, error) {
	u := *user
	err := saveRow(ctx, r.db, "`user`", &u.ID, &u.CreatedTime, "username,email,password,role,access_token,enabled",
		u.Username, u.Email, u.Password, u.Role, u.AccessToken, u.Enabled)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *UserRepository) DeleteByID(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM `user` WHERE id=?", id)
	return err
}

func (r *UserRepository) ExistsByRole(ctx context.Context, role domain.UserRole) (bool, error) {
	return exists(ctx, r.db, "`user` WHERE role=?", role)
}

func (r *UserRepository) CountEnabledByRole(ctx context.Context, role domain.UserRole) (int64, error) {
	var n int64
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `user` WHERE role=? AND (enabled IS NULL OR enabled=TRUE)", role).Scan(&n)
	return n, err
}

const selectAccount = "SELECT id,created_time,user_id,email,provider,provider_user_id FROM external_account"

func scanAccount(s row) (*domain.ExternalAccount, error) {
	a := new(domain.ExternalAccount)
	err := s.Scan(&a.ID, nullable(&a.CreatedTime), nullable(&a.UserID), nullable(&a.Email), nullable(&a.Provider), nullable(&a.ProviderUserID))
	return a, err
}

func (r *ExternalAccountRepository) FindByProviderAndProviderUserID(ctx context.Context, provider domain.ExternalAccountProvider, providerUserID string) (*domain.ExternalAccount, error) {
	return one(ctx, r.db, scanAccount, selectAccount+" WHERE provider=? AND provider_user_id=?", provider, providerUserID)
}

func (r *ExternalAccountRepository) FindByProviderAndUserID(ctx context.Context, provider domain.ExternalAccountProvider, userID string) (*domain.ExternalAccount, error) {
	return one(ctx, r.db, scanAccount, selectAccount+" WHERE provider=? AND user_id=?", provider, userID)
}

func (r *ExternalAccountRepository) Save(ctx context.Context, account *domain.ExternalAccount) (*domain.ExternalAccount, error) {
	a := *account
	err := saveRow(ctx, r.db, "external_account", &a.ID, &a.CreatedTime, "user_id,email,provider,provider_user_id", a.UserID, a.Email, a.Provider, a.ProviderUserID)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

const selectNamespace = "SELECT id,created_time,name,description FROM namespace"

func scanNamespace(s row) (*domain.Namespace, error) {
	n := new(domain.Namespace)
	err := s.Scan(&n.ID, nullable(&n.CreatedTime), nullable(&n.Name), nullable(&n.Description))
	return n, err
}

func (r *NamespaceRepository) FindAll(ctx context.Context) ([]*domain.Namespace, error) {
	return many(ctx, r.db, scanNamespace, selectNamespace)
}

func (r *NamespaceRepository) FindByName(ctx context.Context, name string) (*domain.Namespace, error) {
	return one(ctx, r.db, scanNamespace, selectNamespace+" WHERE name=? LIMIT 1", name)
}

func (r *NamespaceRepository) Save(ctx context.Context, ns *domain.Namespace) (*domain.Namespace, error) {
	n := *ns
	if err := saveRow(ctx, r.db, "namespace", &n.ID, &n.CreatedTime, "name,description", n.Name, n.Description); err != nil {
		return nil, err
	}
	return &n, nil
}
