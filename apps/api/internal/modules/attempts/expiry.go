package attempts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ExpireDue closes at most 250 due attempts per call. Row locks make it safe
// for multiple API instances to run the same periodic worker.
func ExpireDue(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `SELECT id::text FROM exam_attempts WHERE status='in_progress' AND deadline_at<=now() ORDER BY deadline_at LIMIT 250`)
	if err != nil {
		return err
	}
	ids := make([]string, 0, 250)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range ids {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		var status string
		var deadline, now time.Time
		err = tx.QueryRow(ctx, `SELECT status,deadline_at,now() FROM exam_attempts WHERE id=$1::uuid FOR UPDATE SKIP LOCKED`, id).Scan(&status, &deadline, &now)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = tx.Rollback(ctx)
			continue
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if status == "in_progress" && !now.Before(deadline) {
			if err = finalizeLocked(ctx, tx, id, "expired", now); err != nil {
				_ = tx.Rollback(ctx)
				return err
			}
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}
