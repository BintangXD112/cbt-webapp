package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"cbt-platform/apps/api/internal/config"
	"cbt-platform/apps/api/internal/modules/admin"
	"cbt-platform/apps/api/internal/modules/attempts"
	"cbt-platform/apps/api/internal/modules/auth"
	"cbt-platform/apps/api/internal/modules/exams"
	"cbt-platform/apps/api/internal/modules/grading"
	"cbt-platform/apps/api/internal/modules/monitoring"
	"cbt-platform/apps/api/internal/modules/questions"
	"cbt-platform/apps/api/internal/modules/results"
	"cbt-platform/apps/api/internal/modules/settings"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer)
	r.Use(middleware.Timeout(25 * time.Second))
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Referrer-Policy", "same-origin")
			w.Header().Add("Vary", "Origin")
			origin := req.Header.Get("Origin")
			// Vercel forwards the browser's original Host for same-origin aliases.
			sameVercelOrigin := cfg.Vercel && origin == "https://"+req.Host
			trustedOrigin := origin == cfg.WebOrigin || sameVercelOrigin
			if origin != "" && trustedOrigin {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
			if origin != "" && !trustedOrigin && req.Method != http.MethodGet && req.Method != http.MethodHead {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]string{"code": "invalid_origin", "message": "Origin tidak diizinkan."}})
				return
			}
			if req.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, req)
		})
	})
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		// A cold pool needs time to open a connection before checking the schema.
		ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
		defer cancel()
		var ready bool
		err := pool.QueryRow(ctx, `SELECT to_regclass('login_rate_limits') IS NOT NULL`).Scan(&ready)
		if err != nil || !ready {
			reason := "migration_pending"
			if errors.Is(err, context.DeadlineExceeded) {
				reason = "timeout"
			} else if err != nil {
				reason = "database_unavailable"
			}
			logger.Warn("readiness check failed", "reason", reason)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	r.Route("/api/v1", func(r chi.Router) {
		authHandler := auth.New(pool, cfg)
		authHandler.Register(r)
		admin.New(pool).Register(r, authHandler.RequireSession)
		questions.New(pool).Register(r, authHandler.RequireSession)
		exams.New(pool).Register(r, authHandler.RequireSession)
		grading.New(pool).Register(r, authHandler.RequireSession)
		monitoring.New(pool).Register(r, authHandler.RequireSession)
		results.New(pool).Register(r, authHandler.RequireSession)
		settings.New(pool).Register(r, authHandler.RequireSession)
		attempts.New(pool).Register(r, authHandler.RequireSession)
		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": "v1"})
		})
	})
	return r
}
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
