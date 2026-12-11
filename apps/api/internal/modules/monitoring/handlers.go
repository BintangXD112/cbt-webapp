package monitoring

import (
	"encoding/json"
	"net/http"
	"regexp"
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
		r.Use(auth.RequireRoles("super_admin", "admin", "teacher", "supervisor"))
		r.Get("/monitoring/exams", h.exams)
		r.Get("/monitoring/exams/{id}", h.participants)
		r.Get("/monitoring/exams/{id}/activity", h.activity)
	})
}
func (h *Handler) exams(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.CurrentPrincipal(r)
	all := false
	for _, role := range p.Roles {
		if role == "admin" || role == "super_admin" || role == "supervisor" {
			all = true
		}
	}
	rows, err := h.pool.Query(r.Context(), `SELECT e.id::text,e.title,e.status,s.name FROM exams e JOIN subjects s ON s.id=e.subject_id WHERE ($1 OR e.owner_id=$2::uuid) AND e.status IN ('scheduled','active','ended') ORDER BY e.starts_at DESC NULLS LAST,e.created_at DESC`, all, p.ID)
	if err != nil {
		fail(w, 500, "Daftar ujian tidak dapat dimuat.")
		return
	}
	defer rows.Close()
	items := make([]map[string]string, 0)
	for rows.Next() {
		var id, title, status, subject string
		if rows.Scan(&id, &title, &status, &subject) != nil {
			fail(w, 500, "Daftar ujian tidak dapat dimuat.")
			return
		}
		items = append(items, map[string]string{"id": id, "title": title, "status": status, "subject_name": subject})
	}
	if rows.Err() != nil {
		fail(w, 500, "Daftar ujian tidak dapat dimuat.")
		return
	}
	success(w, items)
}
func (h *Handler) participants(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) || !h.authorized(r, id, p) {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT a.id::text,u.id::text,u.username,u.full_name,a.status,a.started_at,a.deadline_at,a.submitted_at,a.score,(SELECT event_type FROM exam_activity_logs l WHERE l.attempt_id=a.id ORDER BY occurred_at DESC LIMIT 1),(SELECT occurred_at FROM exam_activity_logs l WHERE l.attempt_id=a.id ORDER BY occurred_at DESC LIMIT 1) FROM exam_attempts a JOIN users u ON u.id=a.student_id WHERE a.exam_id=$1::uuid ORDER BY a.started_at DESC`, id)
	if err != nil {
		fail(w, 500, "Pemantauan ujian tidak dapat dimuat.")
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var attemptID, studentID, username, name, status string
		var started, deadline time.Time
		var submitted, latest *time.Time
		var score *float64
		var event *string
		if rows.Scan(&attemptID, &studentID, &username, &name, &status, &started, &deadline, &submitted, &score, &event, &latest) != nil {
			fail(w, 500, "Pemantauan ujian tidak dapat dimuat.")
			return
		}
		items = append(items, map[string]any{"attempt_id": attemptID, "student_id": studentID, "username": username, "student_name": name, "status": status, "started_at": started, "deadline_at": deadline, "submitted_at": submitted, "score": score, "last_activity": event, "last_activity_at": latest})
	}
	success(w, items)
}
func (h *Handler) activity(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) || !h.authorized(r, id, p) {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT l.id::text,l.attempt_id::text,u.username,u.full_name,l.event_type,l.details,l.occurred_at FROM exam_activity_logs l JOIN exam_attempts a ON a.id=l.attempt_id JOIN users u ON u.id=a.student_id WHERE a.exam_id=$1::uuid ORDER BY l.occurred_at DESC LIMIT 1000`, id)
	if err != nil {
		fail(w, 500, "Aktivitas ujian tidak dapat dimuat.")
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, attempt, username, name, event string
		var details json.RawMessage
		var at time.Time
		if rows.Scan(&id, &attempt, &username, &name, &event, &details, &at) != nil {
			fail(w, 500, "Aktivitas ujian tidak dapat dimuat.")
			return
		}
		items = append(items, map[string]any{"id": id, "attempt_id": attempt, "username": username, "student_name": name, "event_type": event, "details": details, "occurred_at": at})
	}
	success(w, items)
}
func (h *Handler) authorized(r *http.Request, id string, p auth.Principal) bool {
	for _, role := range p.Roles {
		if role == "admin" || role == "super_admin" || role == "supervisor" {
			return true
		}
	}
	var ok bool
	err := h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM exams WHERE id=$1::uuid AND owner_id=$2::uuid)`, id, p.ID).Scan(&ok)
	return err == nil && ok
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func validUUID(s string) bool { return uuidPattern.MatchString(s) }
func fail(w http.ResponseWriter, s int, m string) {
	write(w, s, map[string]any{"error": map[string]string{"code": "request_failed", "message": m}})
}
func success(w http.ResponseWriter, data any) { write(w, 200, map[string]any{"data": data}) }
func write(w http.ResponseWriter, s int, d any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(s)
	_ = json.NewEncoder(w).Encode(d)
}
