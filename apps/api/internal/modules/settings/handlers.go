package settings

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"cbt-platform/apps/api/internal/modules/auth"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }
func (h *Handler) Register(r chi.Router, session func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(session)
		r.Use(auth.RequireRoles("super_admin"))
		r.Get("/settings", h.get)
		r.Patch("/settings/school", h.school)
		r.Patch("/settings/monitoring", h.monitoring)
	})
}

type schoolProfile struct {
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	Locale   string `json:"locale"`
}
type monitoringPolicy struct {
	RequireFullscreen bool `json:"require_fullscreen_default"`
	LogFocusChanges   bool `json:"log_focus_changes_default"`
	LogClipboard      bool `json:"log_clipboard_default"`
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	var schoolRaw, monitorRaw []byte
	err := h.pool.QueryRow(r.Context(), `SELECT value FROM application_settings WHERE key='school_profile'`).Scan(&schoolRaw)
	if err != nil {
		fail(w, 500, "Pengaturan sekolah tidak dapat dimuat.")
		return
	}
	if err = h.pool.QueryRow(r.Context(), `SELECT value FROM application_settings WHERE key='monitoring_policy'`).Scan(&monitorRaw); err != nil {
		fail(w, 500, "Pengaturan pemantauan tidak dapat dimuat.")
		return
	}
	var s schoolProfile
	var m monitoringPolicy
	if json.Unmarshal(schoolRaw, &s) != nil || json.Unmarshal(monitorRaw, &m) != nil {
		fail(w, 500, "Pengaturan tidak valid.")
		return
	}
	success(w, map[string]any{"school": s, "monitoring": m})
}
func (h *Handler) school(w http.ResponseWriter, r *http.Request) {
	var in schoolProfile
	if !decode(w, r, &in) || strings.TrimSpace(in.Name) == "" || len(in.Name) > 180 {
		fail(w, 400, "Profil sekolah tidak valid.")
		return
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil {
		fail(w, 400, "Zona waktu tidak dikenal.")
		return
	}
	if in.Locale != "id-ID" {
		fail(w, 400, "Bahasa aplikasi saat ini harus id-ID.")
		return
	}
	h.update(w, r, "school_profile", in)
}
func (h *Handler) monitoring(w http.ResponseWriter, r *http.Request) {
	var in monitoringPolicy
	if !decode(w, r, &in) {
		fail(w, 400, "Kebijakan pemantauan tidak valid.")
		return
	}
	h.update(w, r, "monitoring_policy", in)
}
func (h *Handler) update(w http.ResponseWriter, r *http.Request, key string, value any) {
	raw, err := json.Marshal(value)
	if err != nil {
		fail(w, 400, "Data pengaturan tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	_, err = tx.Exec(r.Context(), `UPDATE application_settings SET value=$2::jsonb,updated_by=$3::uuid,updated_at=now() WHERE key=$1`, key, raw, p.ID)
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,entity_type,metadata) VALUES($1::uuid,'settings.updated','application_setting',jsonb_build_object('key',$2::text))`, p.ID, key)
	}
	if err != nil {
		fail(w, 500, "Pengaturan tidak dapat disimpan.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Pengaturan tidak dapat disimpan.")
		return
	}
	success(w, map[string]any{"key": key, "value": value})
}
func decode(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return false
	}
	var extra any
	return d.Decode(&extra) == io.EOF
}
func fail(w http.ResponseWriter, s int, m string) {
	write(w, s, map[string]any{"error": map[string]string{"code": "request_failed", "message": m}})
}
func success(w http.ResponseWriter, d any) { write(w, 200, map[string]any{"data": d}) }
func write(w http.ResponseWriter, s int, d any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(s)
	_ = json.NewEncoder(w).Encode(d)
}
