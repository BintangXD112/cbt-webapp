package handler

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"cbt-platform/apps/api/internal/config"
	"cbt-platform/apps/api/internal/database"
	"cbt-platform/apps/api/internal/jobs"
	"cbt-platform/apps/api/internal/platform/httpserver"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	initOnce sync.Once
	app      http.Handler
	pool     *pgxpool.Pool
	initErr  error
	logger   = slog.New(slog.NewJSONHandler(os.Stdout, nil))
)

// Handler adapts the existing Chi application to Vercel's Go function runtime.
// The initialized pool is reused for warm invocations in the same function instance.
func Handler(w http.ResponseWriter, r *http.Request) {
	// The Vercel project rewrites /api/v1/* to this single function and passes
	// the original path in a private query parameter.
	if originalPath := r.URL.Query().Get("__vercel_path"); strings.HasPrefix(originalPath, "/") {
		query := r.URL.Query()
		query.Del("__vercel_path")
		r.URL.Path = originalPath
		r.URL.RawPath = ""
		r.URL.RawQuery = query.Encode()
	}

	// Liveness is independent of database and deployment configuration.
	if r.URL.Path == "/healthz" && r.Method == http.MethodGet {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}

	initOnce.Do(initialize)
	if initErr != nil {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}

	if r.URL.Path == "/api/v1/internal/cron" {
		handleCron(w, r, pool)
		return
	}
	app.ServeHTTP(w, r)
}

func initialize() {
	var cfg config.Config
	cfg, initErr = config.Load()
	if initErr != nil {
		logger.Error("Vercel function configuration failed", "error", initErr)
		return
	}
	pool, initErr = database.NewPool(context.Background(), cfg.DatabaseURL, 5, 0)
	if initErr != nil {
		logger.Error("Vercel function pool configuration failed", "error", initErr)
		return
	}
	app = httpserver.New(pool, cfg, logger)
}

func handleCron(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	secret := os.Getenv("CRON_SECRET")
	authorization := r.Header.Get("Authorization")
	expected := "Bearer " + secret
	if secret == "" || len(authorization) != len(expected) || subtle.ConstantTimeCompare([]byte(authorization), []byte(expected)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := jobs.Process(ctx, db); err != nil {
		logger.Error("Vercel scheduled maintenance failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "maintenance failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
