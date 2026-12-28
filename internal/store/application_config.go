package store

import (
	"context"
	"database/sql"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

const fieldsBuildConfig = "namespace,application_name,source_type,source_config,docker_file_config,build_image,environment_configs"
const selectBuildConfig = "SELECT id,created_time," + fieldsBuildConfig + " FROM application_build_config"

func scanBuildConfig(s row) (*domain.ApplicationBuildConfig, error) {
	c := new(domain.ApplicationBuildConfig)
	err := s.Scan(&c.ID, nullable(&c.CreatedTime), nullable(&c.Namespace), nullable(&c.ApplicationName),
		nullable(&c.SourceType), blob(&c.SourceConfig), blob(&c.DockerFileConfig), nullable(&c.BuildImage),
		blob(&c.EnvironmentConfigs))
	return c, err
}

func saveBuildConfig(ctx context.Context, tx *sql.Tx, namespace, name string, item *domain.ApplicationBuildConfig) (*domain.ApplicationBuildConfig, error) {
	c := *item
	c.Namespace, c.ApplicationName = namespace, name
	err := saveRow(ctx, tx, "application_build_config", &c.ID, &c.CreatedTime, fieldsBuildConfig, namespace, name,
		c.SourceType, blob(&c.SourceConfig), blob(&c.DockerFileConfig), c.BuildImage,
		blob(&c.EnvironmentConfigs))
	if err != nil {
		return nil, err
	}
	return &c, nil
}

const fieldsRuntimeSpec = "namespace,application_name,environment_configs,health_check"
const selectRuntimeSpec = "SELECT id,created_time," + fieldsRuntimeSpec + " FROM application_runtime_spec"

func scanRuntimeSpec(s row) (*domain.ApplicationRuntimeSpec, error) {
	c := new(domain.ApplicationRuntimeSpec)
	err := s.Scan(&c.ID, nullable(&c.CreatedTime), nullable(&c.Namespace), nullable(&c.ApplicationName),
		blob(&c.EnvironmentConfigs), blob(&c.HealthCheck))
	return c, err
}

func saveRuntimeSpec(ctx context.Context, tx *sql.Tx, namespace, name string, item *domain.ApplicationRuntimeSpec) (*domain.ApplicationRuntimeSpec, error) {
	c := *item
	c.Namespace, c.ApplicationName = namespace, name
	err := saveRow(ctx, tx, "application_runtime_spec", &c.ID, &c.CreatedTime, fieldsRuntimeSpec, namespace, name,
		blob(&c.EnvironmentConfigs), blob(&c.HealthCheck))
	if err != nil {
		return nil, err
	}
	return &c, nil
}

const fieldsServiceConfig = "namespace,application_name,port,internal_ports,environment_configs"
const selectServiceConfig = "SELECT id,created_time," + fieldsServiceConfig + " FROM application_service_config"

func scanServiceConfig(s row) (*domain.ApplicationServiceConfig, error) {
	c := new(domain.ApplicationServiceConfig)
	err := s.Scan(&c.ID, nullable(&c.CreatedTime), nullable(&c.Namespace), nullable(&c.ApplicationName),
		&c.Port, blob(&c.InternalPorts),
		blob(&c.EnvironmentConfigs))
	return c, err
}

func saveServiceConfig(ctx context.Context, tx *sql.Tx, namespace, name string, item *domain.ApplicationServiceConfig) (*domain.ApplicationServiceConfig, error) {
	c := *item
	c.Namespace, c.ApplicationName = namespace, name
	err := saveRow(ctx, tx, "application_service_config", &c.ID, &c.CreatedTime, fieldsServiceConfig, namespace, name,
		c.Port, blob(&c.InternalPorts),
		blob(&c.EnvironmentConfigs))
	if err != nil {
		return nil, err
	}
	return &c, nil
}

const fieldsExpertConfig = "namespace,application_name,environment_configs"
const selectExpertConfig = "SELECT id,created_time," + fieldsExpertConfig + " FROM application_expert_config"

func scanExpertConfig(s row) (*domain.ApplicationExpertConfig, error) {
	c := new(domain.ApplicationExpertConfig)
	err := s.Scan(&c.ID, nullable(&c.CreatedTime), nullable(&c.Namespace), nullable(&c.ApplicationName),
		blob(&c.EnvironmentConfigs))
	return c, err
}

func saveExpertConfig(ctx context.Context, tx *sql.Tx, namespace, name string, item *domain.ApplicationExpertConfig) (*domain.ApplicationExpertConfig, error) {
	c := *item
	c.Namespace, c.ApplicationName = namespace, name
	err := saveRow(ctx, tx, "application_expert_config", &c.ID, &c.CreatedTime, fieldsExpertConfig, namespace, name,
		blob(&c.EnvironmentConfigs))
	if err != nil {
		return nil, err
	}
	return &c, nil
}

const selectBindings = "SELECT id,created_time,namespace,application_name,environment FROM application_environment" + byApp + " ORDER BY created_time"
const selectCollaborators = "SELECT id,created_time,namespace,application_name,user_id FROM application_collaborator" + byApp + " ORDER BY created_time"

func scanBinding(s row) (domain.ApplicationEnvironment, error) {
	var e domain.ApplicationEnvironment
	err := s.Scan(&e.ID, nullable(&e.CreatedTime), nullable(&e.Namespace), nullable(&e.ApplicationName), nullable(&e.Environment))
	return e, err
}

func scanCollaborator(s row) (domain.ApplicationCollaborator, error) {
	var c domain.ApplicationCollaborator
	err := s.Scan(&c.ID, nullable(&c.CreatedTime), nullable(&c.Namespace), nullable(&c.ApplicationName), nullable(&c.UserID))
	return c, err
}

func replaceBindings(ctx context.Context, tx *sql.Tx, app *domain.Application) error {
	// nil leaves the collection unchanged. A non-nil empty slice clears it.
	if app.Environments != nil {
		if _, err := tx.ExecContext(ctx, "DELETE FROM application_environment"+byApp, app.Namespace, app.Name); err != nil {
			return err
		}
		for _, e := range app.Environments {
			if err := insertRow(ctx, tx, "application_environment", &e.ID, &e.CreatedTime, "namespace,application_name,environment", app.Namespace, app.Name, e.Environment); err != nil {
				return err
			}
		}
	}
	if app.Collaborators != nil {
		if _, err := tx.ExecContext(ctx, "DELETE FROM application_collaborator"+byApp, app.Namespace, app.Name); err != nil {
			return err
		}
		for _, c := range app.Collaborators {
			// The Java adapter always assigns a fresh collaborator id on replacement.
			c.ID = ""
			if err := insertRow(ctx, tx, "application_collaborator", &c.ID, &c.CreatedTime, "namespace,application_name,user_id", app.Namespace, app.Name, c.UserID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *ApplicationRepository) UpdateRuntimeSpecLocked(ctx context.Context, namespace, name string, updater func(*domain.ApplicationRuntimeSpec) (*domain.ApplicationRuntimeSpec, error)) (port.RuntimeSpecUpdateResult, error) {
	var result port.RuntimeSpecUpdateResult
	err := transaction(ctx, r.db, func(tx *sql.Tx) error {
		found, err := lockApp(ctx, tx, namespace, name)
		if err != nil || !found {
			return err
		}
		result.ApplicationFound = true
		current, err := one(ctx, tx, scanRuntimeSpec, selectRuntimeSpec+byApp+" FOR UPDATE", namespace, name)
		if err != nil {
			return err
		}
		next, err := updater(current)
		if err != nil {
			return err
		}
		if next == nil {
			result.RuntimeSpec = current
			return nil
		}
		if current != nil && next.ID == "" {
			copy := *next
			copy.ID, copy.CreatedTime = current.ID, current.CreatedTime
			next = &copy
		}
		result.RuntimeSpec, err = saveRuntimeSpec(ctx, tx, namespace, name, next)
		result.Updated = err == nil
		return err
	})
	if err != nil {
		return port.RuntimeSpecUpdateResult{}, err
	}
	return result, nil
}

func (r *ApplicationRepository) UpdateExpertConfigLocked(ctx context.Context, namespace, name string, updater func(*domain.ApplicationExpertConfig) (*domain.ApplicationExpertConfig, error)) (port.ExpertConfigUpdateResult, error) {
	var result port.ExpertConfigUpdateResult
	err := transaction(ctx, r.db, func(tx *sql.Tx) error {
		found, err := lockApp(ctx, tx, namespace, name)
		if err != nil || !found {
			return err
		}
		result.ApplicationFound = true
		current, err := one(ctx, tx, scanExpertConfig, selectExpertConfig+byApp+" FOR UPDATE", namespace, name)
		if err != nil {
			return err
		}
		next, err := updater(current)
		if err != nil {
			return err
		}
		if next == nil {
			result.ExpertConfig = current
			return nil
		}
		if current != nil && next.ID == "" {
			copy := *next
			copy.ID, copy.CreatedTime = current.ID, current.CreatedTime
			next = &copy
		}
		result.ExpertConfig, err = saveExpertConfig(ctx, tx, namespace, name, next)
		result.Updated = err == nil
		return err
	})
	if err != nil {
		return port.ExpertConfigUpdateResult{}, err
	}
	return result, nil
}

// Lock the parent first so concurrent initial writes serialize even when
// there is no child row yet and no unique constraint on the child key.
func lockApp(ctx context.Context, tx *sql.Tx, namespace, name string) (bool, error) {
	var id string
	err := tx.QueryRowContext(ctx, "SELECT id FROM application"+appWhere+" FOR UPDATE", namespace, name).Scan(&id)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}
