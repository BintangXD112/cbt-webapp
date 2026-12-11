package testfixture

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"cbt-platform/apps/api/internal/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Open applies the real migrations in a fresh schema and returns an idempotent
// cleanup function. Use a dedicated test database with schema creation grants.
func Open(ctx context.Context, dsn string, limit int32) (*pgxpool.Pool, func(), error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid test database URL")
	}
	admin, err := pgxpool.NewWithConfig(ctx, cfg.Copy())
	if err != nil {
		return nil, nil, err
	}
	var suffix [8]byte
	if _, err = rand.Read(suffix[:]); err != nil {
		admin.Close()
		return nil, nil, err
	}
	schema := "cbt_fixture_" + hex.EncodeToString(suffix[:])
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		return nil, nil, err
	}
	cfg.MaxConns = limit
	cfg.MinConns = 0
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.ConnConfig.RuntimeParams["application_name"] = schema
	var pool *pgxpool.Pool
	cleanup := func() {
		if pool != nil {
			pool.Close()
		}
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			fmt.Printf("fixture schema cleanup failed for %s: %v\n", schema, err)
		}
		admin.Close()
	}
	pool, err = pgxpool.NewWithConfig(ctx, cfg)
	if err == nil {
		err = database.Migrate(ctx, pool)
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return pool, cleanup, nil
}
