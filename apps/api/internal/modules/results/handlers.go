package results

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"cbt-platform/apps/api/internal/modules/auth"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }
func (h *Handler) Register(r chi.Router, session func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(session)
		r.Get("/student/results", h.studentResults)
		r.Get("/results/{id}", h.getResult)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireRoles("super_admin", "admin", "teacher"))
			r.Get("/results/exams/{id}", h.examResults)
			r.Post("/exams/{id}/results/publish", h.publish)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireRoles("super_admin", "admin"))
			r.Get("/results/exams/{id}/export.csv", h.exportCSV)
		})
	})
}

type resultRow struct {
	AttemptID   string     `json:"attempt_id"`
	ExamID      string     `json:"exam_id"`
	ExamTitle   string     `json:"exam_title"`
	Subject     string     `json:"subject_name"`
	StudentID   string     `json:"student_id,omitempty"`
	StudentName string     `json:"student_name,omitempty"`
	Status      string     `json:"status"`
	Score       float64    `json:"score"`
	MaxScore    float64    `json:"max_score"`
	Percent     float64    `json:"percent"`
	IsFinal     bool       `json:"is_final"`
	SubmittedAt *time.Time `json:"submitted_at"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
}

func (h *Handler) studentResults(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.CurrentPrincipal(r)
	if !isStudent(p) {
		fail(w, 403, "Halaman ini hanya tersedia untuk siswa.")
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT a.id::text,e.id::text,e.title,s.name,a.status,coalesce(a.score,0),coalesce((SELECT sum(points) FROM exam_questions WHERE exam_id=e.id),0),a.submitted_at,e.results_published_at,(a.status='graded' OR NOT EXISTS (SELECT 1 FROM attempt_questions aq JOIN questions q ON q.id=aq.question_id WHERE aq.attempt_id=a.id AND q.question_type='essay')) FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN subjects s ON s.id=e.subject_id WHERE a.student_id=$1::uuid AND e.result_visibility<>'hidden' AND (e.results_published_at IS NOT NULL OR e.result_visibility='immediate') AND a.status IN ('submitted','expired','graded') ORDER BY a.submitted_at DESC NULLS LAST`, p.ID)
	if err != nil {
		fail(w, 500, "Hasil ujian tidak dapat dimuat.")
		return
	}
	defer rows.Close()
	out := make([]resultRow, 0)
	for rows.Next() {
		var x resultRow
		if rows.Scan(&x.AttemptID, &x.ExamID, &x.ExamTitle, &x.Subject, &x.Status, &x.Score, &x.MaxScore, &x.SubmittedAt, &x.PublishedAt, &x.IsFinal) != nil {
			fail(w, 500, "Hasil ujian tidak dapat dimuat.")
			return
		}
		x.Percent = percentage(x.Score, x.MaxScore)
		out = append(out, x)
	}
	if rows.Err() != nil {
		fail(w, 500, "Hasil ujian tidak dapat dimuat.")
		return
	}
	success(w, out)
}
func (h *Handler) getResult(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID hasil tidak valid.")
		return
	}
	var x resultRow
	var owner, visibility string
	err := h.pool.QueryRow(r.Context(), `SELECT a.id::text,e.id::text,e.title,s.name,a.student_id::text,u.full_name,a.status,coalesce(a.score,0),coalesce((SELECT sum(points) FROM exam_questions WHERE exam_id=e.id),0),a.submitted_at,e.results_published_at,e.result_visibility,e.owner_id::text,(a.status='graded' OR NOT EXISTS (SELECT 1 FROM attempt_questions aq JOIN questions q ON q.id=aq.question_id WHERE aq.attempt_id=a.id AND q.question_type='essay')) FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN subjects s ON s.id=e.subject_id JOIN users u ON u.id=a.student_id WHERE a.id=$1::uuid`, id).Scan(&x.AttemptID, &x.ExamID, &x.ExamTitle, &x.Subject, &x.StudentID, &x.StudentName, &x.Status, &x.Score, &x.MaxScore, &x.SubmittedAt, &x.PublishedAt, &visibility, &owner, &x.IsFinal)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Hasil tidak ditemukan.")
		return
	}
	if err != nil {
		fail(w, 500, "Hasil tidak dapat dimuat.")
		return
	}
	if isStudent(p) {
		if x.StudentID != p.ID || x.Status == "in_progress" || visibility == "hidden" || (x.PublishedAt == nil && visibility != "immediate") {
			fail(w, 404, "Hasil tidak ditemukan.")
			return
		}
	} else if owner != p.ID && !hasRole(p, "admin") && !hasRole(p, "super_admin") {
		fail(w, 404, "Hasil tidak ditemukan.")
		return
	}
	x.Percent = percentage(x.Score, x.MaxScore)
	success(w, x)
}
func (h *Handler) examResults(w http.ResponseWriter, r *http.Request) {
	examID := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(examID) || !h.authorized(r, examID, p) {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT a.id::text,e.id::text,e.title,s.name,a.student_id::text,u.full_name,a.status,coalesce(a.score,0),coalesce((SELECT sum(points) FROM exam_questions WHERE exam_id=e.id),0),a.submitted_at,e.results_published_at,(a.status='graded' OR NOT EXISTS (SELECT 1 FROM attempt_questions aq JOIN questions q ON q.id=aq.question_id WHERE aq.attempt_id=a.id AND q.question_type='essay')) FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN subjects s ON s.id=e.subject_id JOIN users u ON u.id=a.student_id WHERE e.id=$1::uuid ORDER BY u.full_name,a.attempt_number`, examID)
	if err != nil {
		fail(w, 500, "Hasil ujian tidak dapat dimuat.")
		return
	}
	defer rows.Close()
	out := make([]resultRow, 0)
	for rows.Next() {
		var x resultRow
		if rows.Scan(&x.AttemptID, &x.ExamID, &x.ExamTitle, &x.Subject, &x.StudentID, &x.StudentName, &x.Status, &x.Score, &x.MaxScore, &x.SubmittedAt, &x.PublishedAt, &x.IsFinal) != nil {
			fail(w, 500, "Hasil ujian tidak dapat dimuat.")
			return
		}
		x.Percent = percentage(x.Score, x.MaxScore)
		out = append(out, x)
	}
	if rows.Err() != nil {
		fail(w, 500, "Hasil ujian tidak dapat dimuat.")
		return
	}
	success(w, out)
}
func (h *Handler) publish(w http.ResponseWriter, r *http.Request) {
	examID := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(examID) {
		fail(w, 400, "ID ujian tidak valid.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var owner, status, visibility string
	err = tx.QueryRow(r.Context(), `SELECT owner_id::text,status,result_visibility FROM exams WHERE id=$1::uuid FOR UPDATE`, examID).Scan(&owner, &status, &visibility)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if owner != p.ID && !hasRole(p, "admin") && !hasRole(p, "super_admin") {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	if status != "ended" {
		fail(w, 409, "Hasil dapat diterbitkan setelah ujian berakhir.")
		return
	}
	if visibility == "hidden" {
		fail(w, 409, "Visibilitas hasil ujian disetel tersembunyi.")
		return
	}
	var incomplete bool
	err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM exam_attempts a WHERE a.exam_id=$1::uuid AND a.status='in_progress') OR EXISTS(SELECT 1 FROM exam_attempts a JOIN attempt_questions aq ON aq.attempt_id=a.id JOIN questions q ON q.id=aq.question_id LEFT JOIN grading_records g ON g.attempt_id=a.id AND g.question_id=q.id AND g.finalized_at IS NOT NULL WHERE a.exam_id=$1::uuid AND q.question_type='essay' AND g.id IS NULL)`, examID).Scan(&incomplete)
	if err != nil {
		fail(w, 500, "Status penilaian tidak dapat dimuat.")
		return
	}
	if incomplete {
		fail(w, 409, "Pastikan seluruh ujian selesai dan semua jawaban esai telah dinilai.")
		return
	}
	var published time.Time
	if err = tx.QueryRow(r.Context(), `UPDATE exams SET results_published_at=now(),updated_at=now() WHERE id=$1::uuid RETURNING results_published_at`, examID).Scan(&published); err != nil {
		fail(w, 500, "Hasil tidak dapat diterbitkan.")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id) VALUES($1::uuid,'results.published','exam',$2::uuid)`, p.ID, examID); err != nil {
		fail(w, 500, "Hasil tidak dapat diterbitkan.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Hasil tidak dapat diterbitkan.")
		return
	}
	success(w, map[string]any{"status": "published", "published_at": published})
}
func (h *Handler) exportCSV(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) || !h.authorized(r, id, p) {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT u.username,u.full_name,a.status,coalesce(a.score,0)::text,a.submitted_at FROM exam_attempts a JOIN users u ON u.id=a.student_id WHERE a.exam_id=$1::uuid ORDER BY u.full_name,a.attempt_number`, id)
	if err != nil {
		fail(w, 500, "Hasil tidak dapat diekspor.")
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="hasil-ujian.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"username", "nama_siswa", "status", "nilai", "waktu_pengumpulan"})
	for rows.Next() {
		var username, name, status, score string
		var submitted *time.Time
		if rows.Scan(&username, &name, &status, &score, &submitted) != nil {
			continue
		}
		date := ""
		if submitted != nil {
			date = submitted.UTC().Format(time.RFC3339)
		}
		_ = cw.Write([]string{safeCSV(username), safeCSV(name), safeCSV(status), score, date})
	}
	cw.Flush()
}

func (h *Handler) authorized(r *http.Request, id string, p auth.Principal) bool {
	if hasRole(p, "admin") || hasRole(p, "super_admin") {
		return true
	}
	var ok bool
	err := h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM exams WHERE id=$1::uuid AND owner_id=$2::uuid)`, id, p.ID).Scan(&ok)
	return err == nil && ok
}

func percentage(score, max float64) float64 {
	if max <= 0 {
		return 0
	}
	return score * 100 / max
}
func isStudent(p auth.Principal) bool { return hasRole(p, "student") }
func hasRole(p auth.Principal, role string) bool {
	for _, x := range p.Roles {
		if x == role {
			return true
		}
	}
	return false
}
func safeCSV(s string) string {
	if len(s) > 0 && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func validUUID(s string) bool { return uuidPattern.MatchString(s) }
func fail(w http.ResponseWriter, s int, m string) {
	write(w, s, map[string]any{"error": map[string]string{"code": "request_failed", "message": m}})
}
func success(w http.ResponseWriter, d any) { write(w, 200, map[string]any{"data": d}) }
func write(w http.ResponseWriter, s int, d any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(s)
	_ = json.NewEncoder(w).Encode(d)
}
