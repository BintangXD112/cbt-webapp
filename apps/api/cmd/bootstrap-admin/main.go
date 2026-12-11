package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"cbt-platform/apps/api/internal/database"
	"cbt-platform/apps/api/internal/platform/security"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "bootstrap-admin:", err)
		os.Exit(1)
	}
}
func run() error {
	username, email, password := strings.TrimSpace(os.Getenv("BOOTSTRAP_USERNAME")), strings.TrimSpace(os.Getenv("BOOTSTRAP_EMAIL")), os.Getenv("BOOTSTRAP_PASSWORD")
	if len(username) < 3 || len(username) > 80 || strings.ContainsAny(username, " \t\r\n") || len(password) < 12 || len(password) > 1024 {
		return errors.New("BOOTSTRAP_USERNAME and a 12+ character BOOTSTRAP_PASSWORD are required")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = database.Migrate(ctx, pool); err != nil {
		return err
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(617482,1)`); err != nil {
		return err
	}
	var count int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return errors.New("bootstrap is allowed only before the first user is created")
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO users(username,email,password_hash,full_name) VALUES($1,NULLIF($2,''),$3,$4) RETURNING id::text`, username, email, hash, username).Scan(&id)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO user_roles(user_id,role_id) SELECT $1::uuid,id FROM roles WHERE name='super_admin'`, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id) VALUES($1::uuid,'system.bootstrap_admin.created','user',$1::uuid)`, id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Println("Super admin created. Store the credentials in your password manager and remove the bootstrap environment values.")
	return nil
}
