package grading

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"cbt-platform/apps/api/internal/modules/auth"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }
func (h *Handler) Register(r chi.Router, session func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(session)
		r.Use(auth.RequireRoles("super_admin", "admin", "teacher"))
		r.Get("/grading/pending", h.pending)
		r.Get("/grading/attempts/{id}", h.getAttempt)
		r.Put("/grading/attempts/{id}/questions/{questionID}", h.saveGrade)
	})
}

type essay struct {
	QuestionID  string          `json:"question_id"`
	Content     json.RawMessage `json:"content"`
	Answer      json.RawMessage `json:"answer"`
	MaxPoints   float64         `json:"max_points"`
	Points      *float64        `json:"points_awarded,omitempty"`
	Feedback    string          `json:"feedback,omitempty"`
	FinalizedAt *time.Time      `json:"finalized_at,omitempty"`
}
type essayAttempt struct {
	ID          string     `json:"id"`
	ExamID      string     `json:"exam_id"`
	ExamTitle   string     `json:"exam_title"`
	StudentID   string     `json:"student_id"`
	StudentName string     `json:"student_name"`
	Status      string     `json:"status"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Essays      []essay    `json:"essays"`
}

func (h *Handler) pending(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.CurrentPrincipal(r)
	rows, err := h.pool.Query(r.Context(), `SELECT a.id::text,a.exam_id::text,e.title,u.id::text,u.full_name,a.status,a.submitted_at,count(*)::int FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN users u ON u.id=a.student_id JOIN attempt_questions aq ON aq.attempt_id=a.id JOIN questions q ON q.id=aq.question_id LEFT JOIN grading_records g ON g.attempt_id=a.id AND g.question_id=q.id AND g.finalized_at IS NOT NULL WHERE a.status IN ('submitted','expired') AND q.question_type='essay' AND ($1 OR e.owner_id=$2::uuid) AND g.finalized_at IS NULL AND e.status<>'archived' GROUP BY a.id,e.id,u.id ORDER BY a.submitted_at NULLS LAST`, adminRole(p), p.ID)
	if err != nil {
		fail(w, 500, "Daftar penilaian tidak dapat dimuat.")
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, examID, title, studentID, name, status string
		var submitted *time.Time
		var pending int
		if rows.Scan(&id, &examID, &title, &studentID, &name, &status, &submitted, &pending) != nil {
			fail(w, 500, "Daftar penilaian tidak dapat dimuat.")
			return
		}
		items = append(items, map[string]any{"attempt_id": id, "exam_id": examID, "exam_title": title, "student_id": studentID, "student_name": name, "status": status, "submitted_at": submitted, "essays_pending": pending})
	}
	if rows.Err() != nil {
		fail(w, 500, "Daftar penilaian tidak dapat dimuat.")
		return
	}
	success(w, items)
}
func (h *Handler) getAttempt(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID percobaan tidak valid.")
		return
	}
	x, err := h.loadAttempt(r, id, p)
	if err != nil {
		notfound(w, err)
		return
	}
	success(w, x)
}
func (h *Handler) loadAttempt(r *http.Request, id string, p auth.Principal) (essayAttempt, error) {
	var x essayAttempt
	err := h.pool.QueryRow(r.Context(), `SELECT a.id::text,a.exam_id::text,e.title,u.id::text,u.full_name,a.status,a.submitted_at FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN users u ON u.id=a.student_id WHERE a.id=$1::uuid AND a.status IN ('submitted','expired','graded') AND ($2 OR e.owner_id=$3::uuid)`, id, adminRole(p), p.ID).Scan(&x.ID, &x.ExamID, &x.ExamTitle, &x.StudentID, &x.StudentName, &x.Status, &x.SubmittedAt)
	if err != nil {
		return x, err
	}
	rows, err := h.pool.Query(r.Context(), `SELECT q.id::text,q.content,sa.answer,eq.points,g.points_awarded,coalesce(g.feedback,''),g.finalized_at FROM attempt_questions aq JOIN questions q ON q.id=aq.question_id JOIN exam_attempts a ON a.id=aq.attempt_id JOIN exam_questions eq ON eq.exam_id=a.exam_id AND eq.question_id=q.id LEFT JOIN student_answers sa ON sa.attempt_id=a.id AND sa.question_id=q.id LEFT JOIN grading_records g ON g.attempt_id=a.id AND g.question_id=q.id WHERE a.id=$1::uuid AND q.question_type='essay' ORDER BY aq.position`, id)
	if err != nil {
		return x, err
	}
	defer rows.Close()
	x.Essays = make([]essay, 0)
	for rows.Next() {
		var e essay
		if rows.Scan(&e.QuestionID, &e.Content, &e.Answer, &e.MaxPoints, &e.Points, &e.Feedback, &e.FinalizedAt) != nil {
			return x, errors.New("essay read failed")
		}
		x.Essays = append(x.Essays, e)
	}
	return x, rows.Err()
}
func (h *Handler) saveGrade(w http.ResponseWriter, r *http.Request) {
	attemptID, qid := chi.URLParam(r, "id"), chi.URLParam(r, "questionID")
	p, _ := auth.CurrentPrincipal(r)
	var in struct {
		Points    float64 `json:"points_awarded"`
		Feedback  string  `json:"feedback"`
		Finalized bool    `json:"finalized"`
	}
	if !validUUID(attemptID) || !validUUID(qid) || !decode(w, r, &in) || in.Points < 0 || len(in.Feedback) > 4000 {
		fail(w, 400, "Nilai atau umpan balik tidak valid.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var owner, examID, status string
	err = tx.QueryRow(r.Context(), `SELECT e.owner_id::text,e.id::text,a.status FROM exam_attempts a JOIN exams e ON e.id=a.exam_id WHERE a.id=$1::uuid FOR UPDATE OF a`, attemptID).Scan(&owner, &examID, &status)
	if err != nil {
		notfound(w, err)
		return
	}
	if owner != p.ID && !adminRole(p) {
		fail(w, 404, "Percobaan tidak ditemukan.")
		return
	}
	if status != "submitted" && status != "expired" && status != "graded" {
		fail(w, 409, "Attempt belum dapat dinilai.")
		return
	}
	var max float64
	err = tx.QueryRow(r.Context(), `SELECT eq.points FROM attempt_questions aq JOIN questions q ON q.id=aq.question_id JOIN exam_attempts a ON a.id=aq.attempt_id JOIN exam_questions eq ON eq.exam_id=a.exam_id AND eq.question_id=q.id WHERE a.id=$1::uuid AND q.id=$2::uuid AND q.question_type='essay'`, attemptID, qid).Scan(&max)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Jawaban esai tidak ditemukan.")
		return
	}
	if err != nil || in.Points > max {
		fail(w, 400, "Nilai melebihi poin maksimum soal.")
		return
	}
	var recordID string
	var oldPoints *float64
	var oldFeedback string
	var oldFinalized *time.Time
	err = tx.QueryRow(r.Context(), `SELECT id::text,points_awarded,feedback,finalized_at FROM grading_records WHERE attempt_id=$1::uuid AND question_id=$2::uuid FOR UPDATE`, attemptID, qid).Scan(&recordID, &oldPoints, &oldFeedback, &oldFinalized)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		fail(w, 500, "Nilai tidak dapat disimpan.")
		return
	}
	isNew := errors.Is(err, pgx.ErrNoRows)
	var finalizedAt any
	if in.Finalized {
		var now time.Time
		if err = tx.QueryRow(r.Context(), `SELECT now()`).Scan(&now); err != nil {
			fail(w, 500, "Nilai tidak dapat disimpan.")
			return
		}
		finalizedAt = now
	}
	if isNew {
		err = tx.QueryRow(r.Context(), `INSERT INTO grading_records(attempt_id,question_id,grader_id,points_awarded,feedback,finalized_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6) RETURNING id::text`, attemptID, qid, p.ID, in.Points, strings.TrimSpace(in.Feedback), finalizedAt).Scan(&recordID)
	} else {
		if _, err = tx.Exec(r.Context(), `INSERT INTO grading_record_revisions(grading_record_id,grader_id,old_points,old_feedback,new_points,new_feedback,finalized) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7)`, recordID, p.ID, *oldPoints, oldFeedback, in.Points, strings.TrimSpace(in.Feedback), in.Finalized); err == nil {
			_, err = tx.Exec(r.Context(), `UPDATE grading_records SET grader_id=$2::uuid,points_awarded=$3,feedback=$4,finalized_at=$5 WHERE id=$1::uuid`, recordID, p.ID, in.Points, strings.TrimSpace(in.Feedback), finalizedAt)
		}
	}
	if err != nil {
		fail(w, 500, "Nilai tidak dapat disimpan.")
		return
	}
	var total float64
	err = tx.QueryRow(r.Context(), `SELECT coalesce(sum(points_awarded),0) FROM grading_records WHERE attempt_id=$1::uuid AND finalized_at IS NOT NULL`, attemptID).Scan(&total)
	if err != nil {
		fail(w, 500, "Total nilai tidak dapat dihitung.")
		return
	}
	var allFinal bool
	err = tx.QueryRow(r.Context(), `SELECT NOT EXISTS(SELECT 1 FROM attempt_questions aq JOIN questions q ON q.id=aq.question_id LEFT JOIN grading_records g ON g.attempt_id=aq.attempt_id AND g.question_id=q.id AND g.finalized_at IS NOT NULL WHERE aq.attempt_id=$1::uuid AND q.question_type='essay' AND g.id IS NULL)`, attemptID).Scan(&allFinal)
	if err != nil {
		fail(w, 500, "Status penilaian tidak dapat dihitung.")
		return
	}
	nextStatus := "submitted"
	if allFinal {
		nextStatus = "graded"
	}
	if _, err = tx.Exec(r.Context(), `UPDATE exam_attempts SET score=$2,status=$3,updated_at=now() WHERE id=$1::uuid`, attemptID, total, nextStatus); err == nil {
		var tag pgconn.CommandTag
		tag, err = tx.Exec(r.Context(), `UPDATE exams SET results_published_at=NULL WHERE id=$1::uuid AND status<>'archived'`, examID)
		if err == nil && tag.RowsAffected() == 0 {
			fail(w, 409, "Nilai ujian yang diarsipkan tidak dapat diubah.")
			return
		}
	}
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id,metadata) VALUES($1::uuid,'grading.saved','attempt',$2::uuid,jsonb_build_object('question_id',$3::text,'points',$4::double precision,'finalized',$5::boolean))`, p.ID, attemptID, qid, in.Points, in.Finalized)
	}
	if err != nil {
		fail(w, 500, "Nilai tidak dapat diperbarui.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Nilai tidak dapat disimpan.")
		return
	}
	success(w, map[string]any{"status": nextStatus, "score": total, "finalized": in.Finalized})
}
func adminRole(p auth.Principal) bool {
	for _, r := range p.Roles {
		if r == "admin" || r == "super_admin" {
			return true
		}
	}
	return false
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func validUUID(v string) bool { return uuidPattern.MatchString(v) }
func decode(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return false
	}
	var x any
	return d.Decode(&x) == io.EOF
}
func fail(w http.ResponseWriter, s int, m string) {
	write(w, s, map[string]any{"error": map[string]string{"code": "request_failed", "message": m}})
}
func success(w http.ResponseWriter, d any) { write(w, 200, map[string]any{"data": d}) }
func notfound(w http.ResponseWriter, e error) {
	if errors.Is(e, pgx.ErrNoRows) {
		fail(w, 404, "Percobaan tidak ditemukan.")
		return
	}
	fail(w, 500, "Terjadi kesalahan pada server.")
}
func write(w http.ResponseWriter, s int, d any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(s)
	_ = json.NewEncoder(w).Encode(d)
}
