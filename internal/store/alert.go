package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

var _ port.AlertStateRepository = (*AlertStateRepository)(nil)

type AlertStateRepository struct{ db *sql.DB }

func NewAlertStateRepository(db *sql.DB) *AlertStateRepository { return &AlertStateRepository{db} }

const alertColumns = "id,created_time,namespace,application_name,environment,metric,firing,firing_since,last_notified_time"

func scanAlert(s row) (*domain.ApplicationAlertState, error) {
	a := new(domain.ApplicationAlertState)
	err := s.Scan(&a.ID, nullable(&a.CreatedTime), nullable(&a.Namespace), nullable(&a.ApplicationName),
		nullable(&a.Environment), nullable(&a.Metric), (*BitBool)(&a.Firing), &a.FiringSince, &a.LastNotifiedTime)
	return a, err
}

func (r *AlertStateRepository) FindAll(ctx context.Context) ([]*domain.ApplicationAlertState, error) {
	return many(ctx, r.db, scanAlert, "SELECT "+alertColumns+" FROM application_alert_state")
}

func (r *AlertStateRepository) SaveAll(ctx context.Context, states []*domain.ApplicationAlertState) error {
	if len(states) == 0 {
		return nil
	}
	return transaction(ctx, r.db, func(tx *sql.Tx) error {
		// Keep each statement below the server's prepared statement parameter limit.
		for len(states) > 0 {
			n := min(len(states), 500)
			args := make([]any, 0, 9*n)
			for _, item := range states[:n] {
				if item == nil {
					return errors.New("nil application alert state")
				}
				s := *item
				if s.ID == "" {
					s.ID = crypto.NewNanoID()
				}
				if s.CreatedTime.IsZero() {
					s.CreatedTime = time.Now()
				}
				args = append(args, s.ID, s.CreatedTime, s.Namespace, s.ApplicationName, s.Environment, s.Metric, BitBool(s.Firing), s.FiringSince, s.LastNotifiedTime)
			}
			query := "INSERT INTO application_alert_state (" + alertColumns + ") VALUES " + strings.TrimSuffix(strings.Repeat("(?,?,?,?,?,?,?,?,?),", n), ",") +
				" ON DUPLICATE KEY UPDATE firing=VALUES(firing),firing_since=VALUES(firing_since),last_notified_time=VALUES(last_notified_time)"
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return err
			}
			states = states[n:]
		}
		return nil
	})
}
