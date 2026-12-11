package jobs

import (
	"context"
	"log/slog"
	"time"

	"cbt-platform/apps/api/internal/modules/attempts"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if err := Process(ctx, pool); err != nil {
			logger.Error("background exam processing failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func Process(ctx context.Context, pool *pgxpool.Pool) error {
	if err := attempts.ExpireDue(ctx, pool); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `UPDATE exams SET status=CASE WHEN ends_at<=now() THEN 'ended' ELSE 'active' END,updated_at=now() WHERE (status='scheduled' AND starts_at<=now() AND ends_at>now()) OR (status IN ('scheduled','active') AND ends_at<=now()) RETURNING id::text,status`)
	if err != nil {
		return err
	}
	type changed struct{ id, status string }
	items := make([]changed, 0)
	for rows.Next() {
		var x changed
		if err = rows.Scan(&x.id, &x.status); err != nil {
			rows.Close()
			return err
		}
		items = append(items, x)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, x := range items {
		if _, err = tx.Exec(ctx, `INSERT INTO audit_logs(action,entity_type,entity_id,metadata) VALUES($1,'exam',$2::uuid,jsonb_build_object('status',$3::text))`, "system.exam."+x.status, x.id, x.status); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM login_rate_limits WHERE expires_at<=now()`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
