package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/domain"
)

type PipelineRepository struct{ db *sql.DB }

func NewPipelineRepository(db *sql.DB) *PipelineRepository { return &PipelineRepository{db} }

const pipelineFields = "namespace,application_name,status,artifact,environment,publish_type,publish_config,build_config,deploy_mode,rollout_strategy,rollout_state,operator_id,message,trigger_type,rollback_from_pipeline_id,finished_time"
const pipelineColumns = "id,created_time," + pipelineFields
const selectPipeline = "SELECT " + pipelineColumns + " FROM pipeline"

func scanPipeline(s row) (*domain.Pipeline, error) {
	p := new(domain.Pipeline)
	err := s.Scan(&p.ID, nullable(&p.CreatedTime), nullable(&p.Namespace), nullable(&p.ApplicationName),
		nullable(&p.Status), nullable(&p.Artifact), nullable(&p.Environment), nullable(&p.PublishType),
		blob(&p.PublishConfig), blob(&p.BuildConfig), nullable(&p.DeployMode), nullable(&p.RolloutStrategy),
		blob(&p.RolloutState), nullable(&p.OperatorID), nullable(&p.Message), nullable(&p.TriggerType), &p.RollbackFromPipelineID, &p.FinishedTime)
	return p, err
}

func (r *PipelineRepository) Save(ctx context.Context, item *domain.Pipeline) (*domain.Pipeline, error) {
	p := *item
	if p.TriggerType == "" {
		p.TriggerType = domain.TriggerTypeRelease
	}
	err := saveRow(ctx, r.db, "pipeline", &p.ID, &p.CreatedTime, pipelineFields,
		p.Namespace, p.ApplicationName, p.Status, p.Artifact, p.Environment, p.PublishType,
		blob(&p.PublishConfig), blob(&p.BuildConfig), p.DeployMode, p.RolloutStrategy,
		blob(&p.RolloutState), p.OperatorID, p.Message, p.TriggerType, p.RollbackFromPipelineID, p.FinishedTime)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

const byApp = " WHERE namespace=? AND application_name=?"

func (r *PipelineRepository) FindByNamespaceAndApplicationNameAndID(ctx context.Context, namespace, appName, id string) (*domain.Pipeline, error) {
	return one(ctx, r.db, scanPipeline, selectPipeline+byApp+" AND id=?", namespace, appName, id)
}

func (r *PipelineRepository) FindByNamespaceAndApplicationName(ctx context.Context, namespace, appName string) ([]*domain.Pipeline, error) {
	return many(ctx, r.db, scanPipeline, selectPipeline+byApp, namespace, appName)
}

func (r *PipelineRepository) FindByNamespaceAndApplicationNameAndEnvironment(ctx context.Context, namespace, appName, environment string) ([]*domain.Pipeline, error) {
	return many(ctx, r.db, scanPipeline, selectPipeline+byApp+" AND environment=?", namespace, appName, environment)
}

func (r *PipelineRepository) FindAllByStatus(ctx context.Context, status domain.PipelineStatus) ([]*domain.Pipeline, error) {
	return many(ctx, r.db, scanPipeline, selectPipeline+" WHERE status=?", status)
}

func (r *PipelineRepository) FindAllByNamespace(ctx context.Context, namespace string) ([]*domain.Pipeline, error) {
	return many(ctx, r.db, scanPipeline, selectPipeline+" WHERE namespace=?", namespace)
}

func (r *PipelineRepository) FindPage(ctx context.Context, namespace, appName, environment, operatorID string, page, size int) (domain.PageResult[*domain.Pipeline], error) {
	from := "FROM pipeline WHERE 1=1"
	var args []any
	for _, f := range []struct{ column, value string }{{"namespace", namespace}, {"application_name", appName}, {"environment", environment}, {"operator_id", operatorID}} {
		if strings.TrimSpace(f.value) != "" && !strings.EqualFold(f.value, "all") {
			from += " AND " + f.column + "=?"
			args = append(args, f.value)
		}
	}
	return pageOf(ctx, r.db, scanPipeline, pipelineColumns, from, "created_time DESC", args, nil, page, size)
}

func (r *PipelineRepository) FindLatestByStatus(ctx context.Context, namespace, appName string, status domain.PipelineStatus) (*domain.Pipeline, error) {
	return one(ctx, r.db, scanPipeline, selectPipeline+byApp+" AND status=? ORDER BY created_time DESC LIMIT 1", namespace, appName, status)
}

func (r *PipelineRepository) ExistsByAppAndStatusIn(ctx context.Context, namespace, appName string, statuses []domain.PipelineStatus) (bool, error) {
	if len(statuses) == 0 {
		return false, nil
	}
	return exists(ctx, r.db, "pipeline"+byApp+" AND status IN ("+placeholders(len(statuses))+")", append([]any{namespace, appName}, values(statuses)...)...)
}

func (r *PipelineRepository) ExistsByEnvironmentAndStatusIn(ctx context.Context, environment string, statuses []domain.PipelineStatus) (bool, error) {
	if len(statuses) == 0 {
		return false, nil
	}
	return exists(ctx, r.db, "pipeline WHERE environment=? AND status IN ("+placeholders(len(statuses))+")", append([]any{environment}, values(statuses)...)...)
}

func (r *PipelineRepository) FindByStatusIn(ctx context.Context, statuses []domain.PipelineStatus) ([]*domain.Pipeline, error) {
	if len(statuses) == 0 {
		return []*domain.Pipeline{}, nil
	}
	return many(ctx, r.db, scanPipeline, selectPipeline+" WHERE status IN ("+placeholders(len(statuses))+")", values(statuses)...)
}

func (r *PipelineRepository) FindByNamespaceAndStatusIn(ctx context.Context, namespace string, statuses []domain.PipelineStatus) ([]*domain.Pipeline, error) {
	if len(statuses) == 0 {
		return []*domain.Pipeline{}, nil
	}
	return many(ctx, r.db, scanPipeline, selectPipeline+" WHERE namespace=? AND status IN ("+placeholders(len(statuses))+")", append([]any{namespace}, values(statuses)...)...)
}

func (r *PipelineRepository) Query(ctx context.Context, namespace, appName string) ([]*domain.Pipeline, error) {
	query := selectPipeline + " WHERE 1=1"
	var args []any
	if namespace != "" {
		query += " AND namespace=?"
		args = append(args, namespace)
	}
	if appName != "" {
		query += " AND application_name LIKE ?"
		args = append(args, "%"+appName+"%")
	}
	return many(ctx, r.db, scanPipeline, query, args...)
}

func (r *PipelineRepository) MigrateNamespace(ctx context.Context, from, to, appName string) (int64, error) {
	result, err := r.db.ExecContext(ctx, "UPDATE pipeline SET namespace=?"+byApp, to, from, appName)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// A nil finishedTime leaves the previous value intact. An explicit nil
// message or rollout in UpdateStatusAndRolloutIfMatch clears that column.
type statusChange struct {
	set             string
	args            []any
	checkRollout    bool
	expectedRollout *domain.RolloutState
}

func (r *PipelineRepository) change(ctx context.Context, id string, expected, target domain.PipelineStatus, finishedTime *time.Time, change statusChange) (int64, error) {
	query := "UPDATE pipeline SET status=?" + change.set
	args := append([]any{target}, change.args...)
	if finishedTime != nil {
		query += ",finished_time=?"
		args = append(args, finishedTime)
	}
	query += " WHERE id=? AND status=?"
	args = append(args, id, expected)
	if change.checkRollout {
		if change.expectedRollout == nil {
			query += " AND rollout_state IS NULL"
		} else {
			query += " AND CAST(rollout_state AS BINARY)=CAST(? AS BINARY)"
			args = append(args, blob(&change.expectedRollout))
		}
	}
	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (r *PipelineRepository) UpdateStatusIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, finishedTime *time.Time) (int64, error) {
	return r.change(ctx, id, expected, target, finishedTime, statusChange{})
}

func (r *PipelineRepository) UpdateStatusIfMatchAndRolloutState(ctx context.Context, id string, expected domain.PipelineStatus, expectedRollout *domain.RolloutState, target domain.PipelineStatus, finishedTime *time.Time) (int64, error) {
	return r.change(ctx, id, expected, target, finishedTime, statusChange{checkRollout: true, expectedRollout: expectedRollout})
}

func (r *PipelineRepository) UpdateStatusAndMessageIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, message string, finishedTime *time.Time) (int64, error) {
	return r.change(ctx, id, expected, target, finishedTime, statusChange{set: ",message=?", args: []any{message}})
}

func (r *PipelineRepository) UpdateStatusAndArtifactIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, artifact string) (int64, error) {
	return r.change(ctx, id, expected, target, nil, statusChange{set: ",artifact=?", args: []any{artifact}})
}

func (r *PipelineRepository) UpdateStatusAndRolloutIfMatch(ctx context.Context, id string, expected, target domain.PipelineStatus, rolloutState *domain.RolloutState, message *string, finishedTime *time.Time) (int64, error) {
	return r.change(ctx, id, expected, target, finishedTime, statusChange{set: ",rollout_state=?,message=?", args: []any{blob(&rolloutState), message}})
}
