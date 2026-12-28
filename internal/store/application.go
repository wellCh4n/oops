package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

var _ port.ApplicationRepository = (*ApplicationRepository)(nil)

type ApplicationRepository struct{ db *sql.DB }

func NewApplicationRepository(db *sql.DB) *ApplicationRepository { return &ApplicationRepository{db} }

const appFields = "name,description,icon,namespace,owner"
const appColumns = "id,created_time," + appFields
const selectApp = "SELECT " + appColumns + " FROM application"
const appWhere = " WHERE namespace=? AND name=?"

func scanApp(s row) (*domain.Application, error) {
	a := new(domain.Application)
	err := s.Scan(&a.ID, nullable(&a.CreatedTime), nullable(&a.Name), nullable(&a.Description), &a.Icon, nullable(&a.Namespace), nullable(&a.Owner))
	return a, err
}

func (r *ApplicationRepository) FindPageByNamespaceAndKeywordOrderedByOwner(ctx context.Context, namespace, keyword, currentUserID, ownerID string, page, size int) (port.PageResult[*domain.Application], error) {
	from := "FROM application a WHERE (LOWER(a.name) LIKE LOWER(?) OR LOWER(COALESCE(a.description,'')) LIKE LOWER(?))"
	args := []any{"%" + keyword + "%", "%" + keyword + "%"}
	if namespace != "" && !strings.EqualFold(namespace, "all") {
		from += " AND a.namespace=?"
		args = append(args, namespace)
	}
	if ownerID != "" {
		from += " AND a.owner=?"
		args = append(args, ownerID)
	}
	// As in ApplicationRepository.java, recent publishes by this user rank
	// ahead of ownership. Keep the correlated subquery out of the count.
	order := `(SELECT MAX(p.created_time) FROM pipeline p
 WHERE p.namespace=a.namespace AND p.application_name=a.name AND p.operator_id=?) DESC,
 CASE WHEN a.owner=? THEN 0 ELSE 1 END, a.created_time DESC`
	return pageOf(ctx, r.db, scanApp, appColumns, from, order, args, []any{currentUserID, currentUserID}, page, size)
}

func (r *ApplicationRepository) FindByNameContainingIgnoreCase(ctx context.Context, keyword string) ([]*domain.Application, error) {
	escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(keyword)
	return many(ctx, r.db, scanApp, selectApp+" WHERE LOWER(name) LIKE LOWER(?) ESCAPE '!'", "%"+escaped+"%")
}

func (r *ApplicationRepository) Query(ctx context.Context, namespace, name string) ([]*domain.Application, error) {
	query := selectApp + " WHERE 1=1"
	var args []any
	if strings.TrimSpace(namespace) != "" {
		query += " AND namespace=?"
		args = append(args, namespace)
	}
	if strings.TrimSpace(name) != "" {
		query += " AND name LIKE ?"
		args = append(args, "%"+name+"%")
	}
	return many(ctx, r.db, scanApp, query, args...)
}

func (r *ApplicationRepository) FindByNamespacesAndNames(ctx context.Context, namespaces, names []string) ([]*domain.Application, error) {
	if len(namespaces) == 0 || len(names) == 0 {
		return []*domain.Application{}, nil
	}
	return many(ctx, r.db, scanApp, selectApp+" WHERE namespace IN ("+placeholders(len(namespaces))+") AND name IN ("+placeholders(len(names))+")", append(values(namespaces), values(names)...)...)
}

func (r *ApplicationRepository) FindBuildConfigs(ctx context.Context, namespaces, names []string) ([]*domain.ApplicationBuildConfig, error) {
	if len(namespaces) == 0 || len(names) == 0 {
		return []*domain.ApplicationBuildConfig{}, nil
	}
	return many(ctx, r.db, scanBuildConfig, selectBuildConfig+" WHERE namespace IN ("+placeholders(len(namespaces))+") AND application_name IN ("+placeholders(len(names))+")", append(values(namespaces), values(names)...)...)
}

func (r *ApplicationRepository) FindServiceConfigsByHostLikeExcludingSelf(ctx context.Context, pattern, namespace, name string) ([]*domain.ApplicationServiceConfig, error) {
	return many(ctx, r.db, scanServiceConfig, selectServiceConfig+" WHERE environment_configs LIKE ? AND NOT (namespace=? AND application_name=?)", "%"+pattern+"%", namespace, name)
}

func (r *ApplicationRepository) FindAllServiceConfigs(ctx context.Context) ([]*domain.ApplicationServiceConfig, error) {
	return many(ctx, r.db, scanServiceConfig, selectServiceConfig)
}

func (r *ApplicationRepository) FindAllExpertConfigs(ctx context.Context) ([]*domain.ApplicationExpertConfig, error) {
	return many(ctx, r.db, scanExpertConfig, selectExpertConfig)
}

func (r *ApplicationRepository) FindAllEnvironmentsByApp(ctx context.Context, namespace, name string) ([]domain.ApplicationEnvironment, error) {
	return many(ctx, r.db, scanBinding, selectBindings, namespace, name)
}

func (r *ApplicationRepository) FindByEnvironmentWithRuntimeSpec(ctx context.Context, environment string) ([]*domain.Application, error) {
	// A semi-join keeps duplicate bindings from multiplying applications.
	const bound = " IN (SELECT namespace,application_name FROM application_environment WHERE environment=?)"
	apps, err := many(ctx, r.db, scanApp, selectApp+" WHERE (namespace,name)"+bound, environment)
	if err != nil || len(apps) == 0 {
		return apps, err
	}
	specs, err := many(ctx, r.db, scanRuntimeSpec, selectRuntimeSpec+" WHERE (namespace,application_name)"+bound, environment)
	if err != nil {
		return nil, err
	}
	type key struct{ namespace, name string }
	byKey := make(map[key]*domain.ApplicationRuntimeSpec, len(specs))
	for _, spec := range specs {
		byKey[key{spec.Namespace, spec.ApplicationName}] = spec
	}
	for _, app := range apps {
		app.RuntimeSpec = byKey[key{app.Namespace, app.Name}]
	}
	return apps, nil
}

func (r *ApplicationRepository) FindAggregate(ctx context.Context, namespace, name string) (*domain.Application, error) {
	return findAggregate(ctx, r.db, namespace, name)
}

func findAggregate(ctx context.Context, q dbtx, namespace, name string) (*domain.Application, error) {
	a, err := one(ctx, q, scanApp, selectApp+appWhere, namespace, name)
	if err != nil || a == nil {
		return nil, err
	}
	if a.BuildConfig, err = one(ctx, q, scanBuildConfig, selectBuildConfig+byApp, namespace, name); err != nil {
		return nil, err
	}
	if a.RuntimeSpec, err = one(ctx, q, scanRuntimeSpec, selectRuntimeSpec+byApp, namespace, name); err != nil {
		return nil, err
	}
	if a.ServiceConfig, err = one(ctx, q, scanServiceConfig, selectServiceConfig+byApp, namespace, name); err != nil {
		return nil, err
	}
	if a.ExpertConfig, err = one(ctx, q, scanExpertConfig, selectExpertConfig+byApp, namespace, name); err != nil {
		return nil, err
	}
	if a.Environments, err = many(ctx, q, scanBinding, selectBindings, namespace, name); err != nil {
		return nil, err
	}
	if a.Collaborators, err = many(ctx, q, scanCollaborator, selectCollaborators, namespace, name); err != nil {
		return nil, err
	}
	return a, nil
}

func saveApp(ctx context.Context, q dbtx, app *domain.Application) (*domain.Application, error) {
	a := &domain.Application{ID: app.ID, CreatedTime: app.CreatedTime, Name: app.Name, Description: app.Description, Icon: app.Icon, Namespace: app.Namespace, Owner: app.Owner}
	err := saveRow(ctx, q, "application", &a.ID, &a.CreatedTime, appFields, a.Name, a.Description, a.Icon, a.Namespace, a.Owner)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (r *ApplicationRepository) SaveBasic(ctx context.Context, app *domain.Application) (*domain.Application, error) {
	return saveApp(ctx, r.db, app)
}

func (r *ApplicationRepository) SaveAggregate(ctx context.Context, app *domain.Application) (*domain.Application, error) {
	var saved *domain.Application
	err := transaction(ctx, r.db, func(tx *sql.Tx) error {
		a, err := saveApp(ctx, tx, app)
		if err != nil {
			return err
		}
		if app.BuildConfig != nil {
			if _, err := saveBuildConfig(ctx, tx, a.Namespace, a.Name, app.BuildConfig); err != nil {
				return err
			}
		}
		if app.RuntimeSpec != nil {
			if _, err := saveRuntimeSpec(ctx, tx, a.Namespace, a.Name, app.RuntimeSpec); err != nil {
				return err
			}
		}
		if app.ServiceConfig != nil {
			if _, err := saveServiceConfig(ctx, tx, a.Namespace, a.Name, app.ServiceConfig); err != nil {
				return err
			}
		}
		if app.ExpertConfig != nil {
			if _, err := saveExpertConfig(ctx, tx, a.Namespace, a.Name, app.ExpertConfig); err != nil {
				return err
			}
		}
		if err := replaceBindings(ctx, tx, app); err != nil {
			return err
		}
		saved, err = findAggregate(ctx, tx, a.Namespace, a.Name)
		return err
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// Pipelines have an independent lifecycle and their own migration operation.
var childTables = []string{
	"application_environment", "application_build_config", "application_runtime_spec",
	"application_service_config", "application_expert_config", "application_collaborator", "application_alert_state",
}

func (r *ApplicationRepository) DeleteAggregate(ctx context.Context, namespace, name string) error {
	return transaction(ctx, r.db, func(tx *sql.Tx) error {
		for _, table := range childTables {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+byApp, namespace, name); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM application"+appWhere, namespace, name)
		return err
	})
}

func (r *ApplicationRepository) MigrateNamespace(ctx context.Context, from, to, name string) error {
	return transaction(ctx, r.db, func(tx *sql.Tx) error {
		for _, table := range childTables {
			if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET namespace=?"+byApp, to, from, name); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "UPDATE application SET namespace=?"+appWhere, to, from, name)
		return err
	})
}
