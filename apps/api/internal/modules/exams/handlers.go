package exams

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
		r.Get("/exams", h.list)
		r.Post("/exams", h.create)
		r.Get("/exams/{id}", h.get)
		r.Patch("/exams/{id}", h.update)
		r.Post("/exams/{id}/assignments", h.assign)
		r.Post("/exams/{id}/publish", h.publish)
		r.Post("/exams/{id}/unpublish", h.unpublish)
		r.Post("/exams/{id}/cancel", h.cancel)
		r.Post("/exams/{id}/archive", h.archive)
	})
}

type examInput struct {
	SubjectID          string     `json:"subject_id"`
	Title              string     `json:"title"`
	StartsAt           *time.Time `json:"starts_at"`
	EndsAt             *time.Time `json:"ends_at"`
	DurationMinutes    int        `json:"duration_minutes"`
	MaxAttempts        int        `json:"max_attempts"`
	RandomizeQuestions bool       `json:"randomize_questions"`
	RandomizeOptions   bool       `json:"randomize_options"`
	ResultVisibility   string     `json:"result_visibility"`
	RequireFullscreen  *bool      `json:"require_fullscreen"`
	LogFocusChanges    *bool      `json:"log_focus_changes"`
	LogClipboard       *bool      `json:"log_clipboard"`
	QuestionIDs        []string   `json:"question_ids"`
}
type exam struct {
	ID                 string     `json:"id"`
	SubjectID          string     `json:"subject_id"`
	SubjectName        string     `json:"subject_name,omitempty"`
	Title              string     `json:"title"`
	Status             string     `json:"status"`
	StartsAt           *time.Time `json:"starts_at,omitempty"`
	EndsAt             *time.Time `json:"ends_at,omitempty"`
	DurationMinutes    int        `json:"duration_minutes"`
	MaxAttempts        int        `json:"max_attempts"`
	RandomizeQuestions bool       `json:"randomize_questions"`
	RandomizeOptions   bool       `json:"randomize_options"`
	ResultVisibility   string     `json:"result_visibility"`
	RequireFullscreen  bool       `json:"require_fullscreen"`
	LogFocusChanges    bool       `json:"log_focus_changes"`
	LogClipboard       bool       `json:"log_clipboard"`
	QuestionIDs        []string   `json:"question_ids,omitempty"`
	CreatedAt          time.Time  `json:"created_at,omitempty"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.CurrentPrincipal(r)
	rows, err := h.pool.Query(r.Context(), `SELECT e.id::text,e.subject_id::text,s.name,e.title,e.status,e.starts_at,e.ends_at,e.duration_minutes,e.max_attempts,e.randomize_questions,e.randomize_options,e.result_visibility,e.require_fullscreen,e.log_focus_changes,e.log_clipboard,e.created_at FROM exams e JOIN subjects s ON s.id=e.subject_id WHERE ($1 OR e.owner_id=$2::uuid) ORDER BY e.starts_at NULLS LAST,e.created_at DESC`, allExams(p), p.ID)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer rows.Close()
	items := make([]exam, 0)
	for rows.Next() {
		var x exam
		if rows.Scan(&x.ID, &x.SubjectID, &x.SubjectName, &x.Title, &x.Status, &x.StartsAt, &x.EndsAt, &x.DurationMinutes, &x.MaxAttempts, &x.RandomizeQuestions, &x.RandomizeOptions, &x.ResultVisibility, &x.RequireFullscreen, &x.LogFocusChanges, &x.LogClipboard, &x.CreatedAt) != nil {
			fail(w, 500, "Terjadi kesalahan pada server.")
			return
		}
		items = append(items, x)
	}
	success(w, items)
}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.CurrentPrincipal(r)
	x, err := h.load(r, chi.URLParam(r, "id"), p)
	if err != nil {
		notfound(w, err)
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT question_id::text FROM exam_questions WHERE exam_id=$1::uuid ORDER BY position`, x.ID)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) != nil {
			fail(w, 500, "Terjadi kesalahan pada server.")
			return
		}
		x.QuestionIDs = append(x.QuestionIDs, id)
	}
	success(w, x)
}
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in examInput
	if !decode(w, r, &in) || !valid(in) {
		fail(w, 400, "Data ujian tidak valid.")
		return
	}
	defaults, err := h.monitoringDefaults(r)
	if err != nil {
		fail(w, 500, "Kebijakan ujian tidak dapat dimuat.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO exams(subject_id,owner_id,title,starts_at,ends_at,duration_minutes,max_attempts,randomize_questions,randomize_options,result_visibility,require_fullscreen,log_focus_changes,log_clipboard) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id::text`, in.SubjectID, p.ID, strings.TrimSpace(in.Title), in.StartsAt, in.EndsAt, in.DurationMinutes, in.MaxAttempts, in.RandomizeQuestions, in.RandomizeOptions, in.ResultVisibility, choose(in.RequireFullscreen, defaults.RequireFullscreen), choose(in.LogFocusChanges, defaults.LogFocusChanges), choose(in.LogClipboard, defaults.LogClipboard)).Scan(&id)
	if err != nil {
		conflict(w, err)
		return
	}
	if err = replaceQuestions(r, tx, id, in.SubjectID, in.QuestionIDs, p); err != nil {
		fail(w, 400, "Soal tidak valid, tidak ditemukan, atau bukan dari mata pelajaran ujian.")
		return
	}
	if err = auditTx(r, tx, p.ID, "exam.created", "exam", id); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	successStatus(w, 201, map[string]string{"id": id})
}
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID ujian tidak valid.")
		return
	}
	var in examInput
	if !decode(w, r, &in) || !valid(in) {
		fail(w, 400, "Data ujian tidak valid.")
		return
	}
	defaults, err := h.monitoringDefaults(r)
	if err != nil {
		fail(w, 500, "Kebijakan ujian tidak dapat dimuat.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var owner string
	var status string
	err = tx.QueryRow(r.Context(), `SELECT owner_id::text,status FROM exams WHERE id=$1::uuid FOR UPDATE`, id).Scan(&owner, &status)
	if err != nil {
		notfound(w, err)
		return
	}
	if owner != p.ID && !allExams(p) {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	if status != "draft" {
		fail(w, 409, "Pengaturan hanya dapat diubah saat ujian berstatus draf.")
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE exams SET subject_id=$2::uuid,title=$3,starts_at=$4,ends_at=$5,duration_minutes=$6,max_attempts=$7,randomize_questions=$8,randomize_options=$9,result_visibility=$10,require_fullscreen=$11,log_focus_changes=$12,log_clipboard=$13,updated_at=now() WHERE id=$1::uuid`, id, in.SubjectID, strings.TrimSpace(in.Title), in.StartsAt, in.EndsAt, in.DurationMinutes, in.MaxAttempts, in.RandomizeQuestions, in.RandomizeOptions, in.ResultVisibility, choose(in.RequireFullscreen, defaults.RequireFullscreen), choose(in.LogFocusChanges, defaults.LogFocusChanges), choose(in.LogClipboard, defaults.LogClipboard))
	if err != nil {
		conflict(w, err)
		return
	}
	if err = replaceQuestions(r, tx, id, in.SubjectID, in.QuestionIDs, p); err != nil {
		fail(w, 400, "Soal tidak valid, tidak ditemukan, atau bukan dari mata pelajaran ujian.")
		return
	}
	if err = auditTx(r, tx, p.ID, "exam.updated", "exam", id); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	success(w, map[string]string{"status": "updated"})
}

func (h *Handler) assign(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	var in struct {
		StudentIDs []string `json:"student_ids"`
		ClassIDs   []string `json:"class_ids"`
	}
	if !validUUID(id) || !decode(w, r, &in) || len(in.StudentIDs)+len(in.ClassIDs) == 0 || len(in.StudentIDs) > 5000 || len(in.ClassIDs) > 500 {
		fail(w, 400, "Peserta ujian tidak valid.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var owner, status string
	if err = tx.QueryRow(r.Context(), `SELECT owner_id::text,status FROM exams WHERE id=$1::uuid FOR UPDATE`, id).Scan(&owner, &status); err != nil {
		notfound(w, err)
		return
	}
	if owner != p.ID && !allExams(p) {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	if status != "draft" && status != "scheduled" {
		fail(w, 409, "Peserta hanya dapat diubah sebelum ujian dimulai.")
		return
	}
	for _, sid := range in.StudentIDs {
		if !validUUID(sid) {
			fail(w, 400, "ID siswa tidak valid.")
			return
		}
		var valid bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN roles ro ON ro.id=ur.role_id WHERE u.id=$1::uuid AND u.is_active AND ro.name='student')`, sid).Scan(&valid); e != nil || !valid {
			fail(w, 400, "Siswa tidak valid.")
			return
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO exam_assignments(exam_id,student_id) VALUES($1::uuid,$2::uuid) ON CONFLICT DO NOTHING`, id, sid); e != nil {
			fail(w, 400, "Siswa tidak valid.")
			return
		}
	}
	for _, cid := range in.ClassIDs {
		if !validUUID(cid) {
			fail(w, 400, "ID kelas tidak valid.")
			return
		}
		var valid bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM classes WHERE id=$1::uuid)`, cid).Scan(&valid); e != nil || !valid {
			fail(w, 400, "Kelas tidak ditemukan.")
			return
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO exam_class_assignments(exam_id,class_id) VALUES($1::uuid,$2::uuid) ON CONFLICT DO NOTHING`, id, cid); e != nil {
			fail(w, 400, "Kelas tidak dapat ditetapkan.")
			return
		}
	}
	if err = auditTx(r, tx, p.ID, "exam.assignments_updated", "exam", id); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	success(w, map[string]string{"status": "assigned"})
}
func (h *Handler) publish(w http.ResponseWriter, r *http.Request)   { h.transition(w, r, "publish") }
func (h *Handler) unpublish(w http.ResponseWriter, r *http.Request) { h.transition(w, r, "unpublish") }
func (h *Handler) cancel(w http.ResponseWriter, r *http.Request)    { h.transition(w, r, "cancel") }
func (h *Handler) archive(w http.ResponseWriter, r *http.Request)   { h.transition(w, r, "archive") }
func (h *Handler) transition(w http.ResponseWriter, r *http.Request, action string) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID ujian tidak valid.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var owner, status string
	var start, end *time.Time
	var dbNow time.Time
	err = tx.QueryRow(r.Context(), `SELECT owner_id::text,status,starts_at,ends_at,now() FROM exams WHERE id=$1::uuid FOR UPDATE`, id).Scan(&owner, &status, &start, &end, &dbNow)
	if err != nil {
		notfound(w, err)
		return
	}
	if owner != p.ID && !allExams(p) {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	var next string
	switch action {
	case "publish":
		if status != "draft" {
			fail(w, 409, "Hanya ujian draf yang dapat dipublikasikan.")
			return
		}
		if start == nil || end == nil || !end.After(dbNow) {
			fail(w, 400, "Jadwal ujian tidak valid atau sudah berakhir.")
			return
		}
		var questions, participants int
		if tx.QueryRow(r.Context(), `SELECT count(*) FROM exam_questions WHERE exam_id=$1::uuid`, id).Scan(&questions) != nil || tx.QueryRow(r.Context(), `SELECT count(*) FROM (SELECT ea.student_id FROM exam_assignments ea JOIN users u ON u.id=ea.student_id AND u.is_active WHERE ea.exam_id=$1::uuid UNION SELECT cs.student_id FROM exam_class_assignments eca JOIN class_students cs ON cs.class_id=eca.class_id JOIN users u ON u.id=cs.student_id AND u.is_active WHERE eca.exam_id=$1::uuid) p`, id).Scan(&participants) != nil || questions == 0 || participants == 0 {
			fail(w, 400, "Tambahkan soal dan peserta sebelum mempublikasikan ujian.")
			return
		}
		questionRows, e := tx.Query(r.Context(), `SELECT q.id FROM exam_questions eq JOIN questions q ON q.id=eq.question_id WHERE eq.exam_id=$1::uuid ORDER BY q.id FOR SHARE OF q`, id)
		if e != nil {
			fail(w, 500, "Soal ujian tidak dapat dikunci.")
			return
		}
		for questionRows.Next() {
			var questionID string
			if questionRows.Scan(&questionID) != nil {
				questionRows.Close()
				fail(w, 500, "Soal ujian tidak dapat dikunci.")
				return
			}
		}
		if e = questionRows.Err(); e != nil {
			questionRows.Close()
			fail(w, 500, "Soal ujian tidak dapat dikunci.")
			return
		}
		questionRows.Close()
		if !end.After(*start) {
			fail(w, 400, "Waktu selesai harus setelah waktu mulai.")
			return
		}
		next = "scheduled"
		if !start.After(dbNow) {
			next = "active"
		}
	case "unpublish":
		if status != "scheduled" {
			fail(w, 409, "Hanya ujian terjadwal yang dapat dibatalkan publikasinya.")
			return
		}
		var attempts int
		if tx.QueryRow(r.Context(), `SELECT count(*) FROM exam_attempts WHERE exam_id=$1::uuid`, id).Scan(&attempts) != nil || attempts > 0 {
			fail(w, 409, "Ujian yang sudah memiliki attempt tidak dapat ditarik.")
			return
		}
		next = "draft"
	case "cancel":
		if status != "scheduled" {
			fail(w, 409, "Hanya ujian terjadwal yang dapat dibatalkan.")
			return
		}
		var attempts int
		if tx.QueryRow(r.Context(), `SELECT count(*) FROM exam_attempts WHERE exam_id=$1::uuid`, id).Scan(&attempts) != nil || attempts > 0 {
			fail(w, 409, "Ujian yang sudah memiliki attempt tidak dapat dibatalkan.")
			return
		}
		next = "cancelled"
	case "archive":
		if status == "archived" {
			success(w, map[string]string{"status": status})
			return
		}
		var canArchive bool
		err = tx.QueryRow(r.Context(), `SELECT status='cancelled' OR
    (status='ended' AND (result_visibility='hidden' OR results_published_at IS NOT NULL)
     AND NOT EXISTS (SELECT 1 FROM exam_attempts WHERE exam_id=exams.id AND status='in_progress')
     AND NOT EXISTS (
         SELECT 1 FROM exam_attempts a JOIN attempt_questions aq ON aq.attempt_id=a.id
         JOIN questions q ON q.id=aq.question_id
         LEFT JOIN grading_records g ON g.attempt_id=a.id AND g.question_id=q.id AND g.finalized_at IS NOT NULL
         WHERE a.exam_id=exams.id AND a.status IN ('submitted','expired') AND q.question_type='essay' AND g.id IS NULL
     ))
    FROM exams WHERE id=$1::uuid`, id).Scan(&canArchive)
		if err != nil {
			fail(w, 500, "Status ujian tidak dapat diperbarui.")
			return
		}
		if !canArchive {
			fail(w, 409, "Arsipkan ujian yang dibatalkan atau ujian selesai dengan penilaian tuntas dan hasil diterbitkan atau tersembunyi.")
			return
		}
		next = "archived"
	}
	_, err = tx.Exec(r.Context(), `UPDATE exams SET status=$2,published_at=CASE WHEN $2 IN ('scheduled','active') THEN now() WHEN $2='archived' THEN published_at ELSE NULL END,updated_at=now() WHERE id=$1::uuid`, id, next)
	if err != nil {
		fail(w, 500, "Status ujian tidak dapat diperbarui.")
		return
	}
	if err = auditTx(r, tx, p.ID, "exam."+action, "exam", id); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	success(w, map[string]string{"status": next})
}

func (h *Handler) load(r *http.Request, id string, p auth.Principal) (exam, error) {
	if !validUUID(id) {
		return exam{}, pgx.ErrNoRows
	}
	var x exam
	err := h.pool.QueryRow(r.Context(), `SELECT e.id::text,e.subject_id::text,s.name,e.title,e.status,e.starts_at,e.ends_at,e.duration_minutes,e.max_attempts,e.randomize_questions,e.randomize_options,e.result_visibility,e.require_fullscreen,e.log_focus_changes,e.log_clipboard,e.created_at FROM exams e JOIN subjects s ON s.id=e.subject_id WHERE e.id=$1::uuid AND ($2 OR e.owner_id=$3::uuid)`, id, allExams(p), p.ID).Scan(&x.ID, &x.SubjectID, &x.SubjectName, &x.Title, &x.Status, &x.StartsAt, &x.EndsAt, &x.DurationMinutes, &x.MaxAttempts, &x.RandomizeQuestions, &x.RandomizeOptions, &x.ResultVisibility, &x.RequireFullscreen, &x.LogFocusChanges, &x.LogClipboard, &x.CreatedAt)
	return x, err
}
func replaceQuestions(r *http.Request, tx pgx.Tx, examID, subjectID string, ids []string, p auth.Principal) error {
	if len(ids) > 300 {
		return errors.New("too many questions")
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM exam_questions WHERE exam_id=$1::uuid`, examID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i, id := range ids {
		if !validUUID(id) || seen[id] {
			return errors.New("invalid or duplicate question")
		}
		seen[id] = true
		tag, err := tx.Exec(r.Context(), `INSERT INTO exam_questions(exam_id,question_id,position,points) SELECT $1::uuid,q.id,$3,q.points FROM questions q JOIN question_banks b ON b.id=q.bank_id WHERE q.id=$2::uuid AND b.subject_id=$4::uuid AND ($5 OR b.owner_id=$6::uuid)`, examID, id, i+1, subjectID, allExams(p), p.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("question not found or forbidden")
		}
	}
	return nil
}
func auditTx(r *http.Request, tx pgx.Tx, actor, action, entity, id string) error {
	_, err := tx.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id) VALUES($1::uuid,$2,$3,$4::uuid)`, actor, action, entity, id)
	return err
}
func valid(in examInput) bool {
	if !validUUID(in.SubjectID) || strings.TrimSpace(in.Title) == "" || len(in.Title) > 200 || in.DurationMinutes < 1 || in.DurationMinutes > 600 || in.MaxAttempts < 1 || in.MaxAttempts > 10 || len(in.QuestionIDs) > 300 {
		return false
	}
	if in.StartsAt != nil && in.EndsAt != nil && !in.EndsAt.After(*in.StartsAt) {
		return false
	}
	switch in.ResultVisibility {
	case "hidden", "after_publish", "immediate":
	default:
		return false
	}
	return true
}

type examDefaults struct {
	RequireFullscreen bool `json:"require_fullscreen_default"`
	LogFocusChanges   bool `json:"log_focus_changes_default"`
	LogClipboard      bool `json:"log_clipboard_default"`
}

func (h *Handler) monitoringDefaults(r *http.Request) (examDefaults, error) {
	var raw []byte
	var out examDefaults
	err := h.pool.QueryRow(r.Context(), `SELECT value FROM application_settings WHERE key='monitoring_policy'`).Scan(&raw)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}
func choose(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}
func allExams(p auth.Principal) bool {
	for _, r := range p.Roles {
		if r == "super_admin" || r == "admin" {
			return true
		}
	}
	return false
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func validUUID(v string) bool { return uuidPattern.MatchString(v) }
func decode(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return false
	}
	var extra any
	return d.Decode(&extra) == io.EOF
}
func conflict(w http.ResponseWriter, err error) {
	var p *pgconn.PgError
	if errors.As(err, &p) && p.Code == "23505" {
		fail(w, 409, "Data ujian sudah ada.")
		return
	}
	if errors.As(err, &p) && p.Code == "23503" {
		fail(w, 400, "Mata pelajaran tidak ditemukan.")
		return
	}
	fail(w, 500, "Terjadi kesalahan pada server.")
}
func notfound(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Ujian tidak ditemukan.")
		return
	}
	fail(w, 500, "Terjadi kesalahan pada server.")
}
func fail(w http.ResponseWriter, s int, m string) {
	write(w, s, map[string]any{"error": map[string]string{"code": "request_failed", "message": m}})
}
func success(w http.ResponseWriter, d any)              { successStatus(w, 200, d) }
func successStatus(w http.ResponseWriter, s int, d any) { write(w, s, map[string]any{"data": d}) }
func write(w http.ResponseWriter, s int, d any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(s)
	_ = json.NewEncoder(w).Encode(d)
}
