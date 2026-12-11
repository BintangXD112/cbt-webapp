package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"cbt-platform/apps/api/internal/database"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := database.OpenWithLimits(ctx, os.Getenv("DATABASE_URL"), 1, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "database connection failed:", err)
		os.Exit(1)
	}
	defer pool.Close()
	var dbName, dbUser string
	if err := pool.QueryRow(ctx, `SELECT current_database(),current_user`).Scan(&dbName, &dbUser); err != nil {
		fmt.Fprintln(os.Stderr, "database identity query failed:", err)
		os.Exit(1)
	}
	var tables int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE'`).Scan(&tables); err != nil {
		fmt.Fprintln(os.Stderr, "database catalog query failed:", err)
		os.Exit(1)
	}
	var goose bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.goose_db_version') IS NOT NULL`).Scan(&goose); err != nil {
		fmt.Fprintln(os.Stderr, "migration catalog query failed:", err)
		os.Exit(1)
	}
	fmt.Printf("database=%s user=%s public_tables=%d goose_migrations=%t\n", dbName, dbUser, tables, goose)
}
