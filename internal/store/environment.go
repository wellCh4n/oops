package store

import (
	"context"
	"database/sql"

	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

var _ port.EnvironmentRepository = (*EnvironmentRepository)(nil)

type EnvironmentRepository struct {
	db     *sql.DB
	cipher *crypto.Cipher
}

func NewEnvironmentRepository(db *sql.DB, cipher *crypto.Cipher) *EnvironmentRepository {
	return &EnvironmentRepository{db, cipher}
}

var _ port.DomainRepository = (*DomainRepository)(nil)

type DomainRepository struct {
	db     *sql.DB
	cipher *crypto.Cipher
}

func NewDomainRepository(db *sql.DB, cipher *crypto.Cipher) *DomainRepository {
	return &DomainRepository{db, cipher}
}

const environmentColumns = "name,work_namespace,build_storage_class,api_server_url,api_server_token,image_repository_url,image_repository_username,image_repository_password,git_credential"
const selectEnvironment = "SELECT id," + environmentColumns + " FROM environment"

func (r *EnvironmentRepository) scan(s row) (*domain.Environment, error) {
	e := new(domain.Environment)
	var url, token, registry, username, password *string
	err := s.Scan(&e.ID, nullable(&e.Name), nullable(&e.WorkNamespace), nullable(&e.BuildStorageClass),
		&url, secretText{&token, r.cipher}, &registry, &username, secretText{&password, r.cipher},
		jsonColumn[*domain.GitCredential]{&e.GitCredential, r.cipher})
	if err != nil {
		return nil, err
	}
	if url != nil || token != nil {
		e.KubernetesApiServer = &domain.KubernetesApiServer{URL: str(url), Token: str(token)}
	}
	if registry != nil || username != nil || password != nil {
		e.ImageRepository = &domain.ImageRepository{URL: str(registry), Username: str(username), Password: str(password)}
	}
	return e, nil
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (r *EnvironmentRepository) Save(ctx context.Context, env *domain.Environment) (*domain.Environment, error) {
	e := *env
	var url, token, registry, username, password *string
	if api := e.KubernetesApiServer; api != nil {
		url, token = &api.URL, &api.Token
	}
	if repo := e.ImageRepository; repo != nil {
		registry, username, password = &repo.URL, &repo.Username, &repo.Password
	}
	err := saveRow(ctx, r.db, "environment", &e.ID, nil, environmentColumns, e.Name, e.WorkNamespace, e.BuildStorageClass,
		url, secretText{&token, r.cipher}, registry, username, secretText{&password, r.cipher},
		jsonColumn[*domain.GitCredential]{&e.GitCredential, r.cipher})
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *EnvironmentRepository) FindByName(ctx context.Context, name string) (*domain.Environment, error) {
	return one(ctx, r.db, r.scan, selectEnvironment+" WHERE name=?", name)
}

const domainColumns = "host,description,https,cert_mode,cert_pem,key_pem,cert_subject,cert_not_after,environment"
const selectDomain = "SELECT id,created_time," + domainColumns + " FROM domain"

func (r *DomainRepository) scan(s row) (*domain.Domain, error) {
	d := new(domain.Domain)
	err := s.Scan(&d.ID, nullable(&d.CreatedTime), nullable(&d.Host), nullable(&d.Description), nullable(&d.HTTPS), &d.CertMode,
		secretText{&d.CertPEM, r.cipher}, secretText{&d.KeyPEM, r.cipher},
		&d.CertSubject, &d.CertNotAfter, nullable(&d.Environment))
	return d, err
}

func (r *DomainRepository) Save(ctx context.Context, item *domain.Domain) (*domain.Domain, error) {
	d := *item
	err := saveRow(ctx, r.db, "domain", &d.ID, &d.CreatedTime, domainColumns, d.Host, d.Description, d.HTTPS, d.CertMode,
		secretText{&d.CertPEM, r.cipher}, secretText{&d.KeyPEM, r.cipher},
		d.CertSubject, d.CertNotAfter, d.Environment)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *DomainRepository) ExistsByID(ctx context.Context, id string) (bool, error) {
	return exists(ctx, r.db, "domain WHERE id=?", id)
}

func (r *DomainRepository) ExistsByHost(ctx context.Context, host string) (bool, error) {
	return exists(ctx, r.db, "domain WHERE host=?", host)
}

func (r *DomainRepository) FindAll(ctx context.Context) ([]*domain.Domain, error) {
	return many(ctx, r.db, r.scan, selectDomain)
}

func (r *DomainRepository) FindByID(ctx context.Context, id string) (*domain.Domain, error) {
	return one(ctx, r.db, r.scan, selectDomain+" WHERE id=?", id)
}

func (r *DomainRepository) DeleteByID(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM domain WHERE id=?", id)
	return err
}

func (r *EnvironmentRepository) FindAll(ctx context.Context) ([]*domain.Environment, error) {
	return many(ctx, r.db, r.scan, selectEnvironment)
}

func (r *EnvironmentRepository) FindByID(ctx context.Context, id string) (*domain.Environment, error) {
	return one(ctx, r.db, r.scan, selectEnvironment+" WHERE id=?", id)
}

func (r *EnvironmentRepository) DeleteByID(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM environment WHERE id=?", id)
	return err
}
