package attempts

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"math/big"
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
		r.Use(auth.RequireRoles("student"))
		r.Get("/student/exams", h.availableExams)
		r.Post("/exams/{id}/attempts", h.start)
		r.Get("/attempts/{id}", h.get)
		r.Put("/attempts/{id}/answers/{questionID}", h.saveAnswer)
		r.Put("/attempts/{id}/questions/{questionID}/review", h.review)
		r.Post("/attempts/{id}/submit", h.submit)
		r.Post("/attempts/{id}/activity", h.activity)
	})
}

func (h *Handler) availableExams(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.CurrentPrincipal(r)
	rows, err := h.pool.Query(r.Context(), `SELECT e.id::text,e.title,s.name,e.status,e.starts_at,e.ends_at,e.duration_minutes,e.max_attempts,e.require_fullscreen,(SELECT count(*)::int FROM exam_attempts a WHERE a.exam_id=e.id AND a.student_id=$1::uuid),(SELECT id::text FROM exam_attempts a WHERE a.exam_id=e.id AND a.student_id=$1::uuid AND a.status='in_progress' LIMIT 1),now() FROM exams e JOIN subjects s ON s.id=e.subject_id WHERE e.published_at IS NOT NULL AND e.status<>'archived' AND (EXISTS(SELECT 1 FROM exam_assignments ea JOIN users u ON u.id=ea.student_id AND u.is_active WHERE ea.exam_id=e.id AND ea.student_id=$1::uuid) OR EXISTS(SELECT 1 FROM exam_class_assignments eca JOIN class_students cs ON cs.class_id=eca.class_id JOIN users u ON u.id=cs.student_id AND u.is_active WHERE eca.exam_id=e.id AND cs.student_id=$1::uuid)) ORDER BY e.starts_at NULLS LAST,e.title`, p.ID)
	if err != nil {
		fail(w, 500, "Jadwal ujian tidak dapat dimuat.")
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, title, subject, status string
		var start, end time.Time
		var duration, maxTries, used int
		var requireFullscreen bool
		var active *string
		var now time.Time
		if rows.Scan(&id, &title, &subject, &status, &start, &end, &duration, &maxTries, &requireFullscreen, &used, &active, &now) != nil {
			fail(w, 500, "Jadwal ujian tidak dapat dimuat.")
			return
		}
		items = append(items, map[string]any{"id": id, "title": title, "subject_name": subject, "status": status, "starts_at": start, "ends_at": end, "duration_minutes": duration, "max_attempts": maxTries, "require_fullscreen": requireFullscreen, "attempts_used": used, "active_attempt_id": active, "can_start": (status == "active" || status == "scheduled") && !now.Before(start) && now.Before(end) && (used < maxTries || active != nil)})
	}
	if rows.Err() != nil {
		fail(w, 500, "Jadwal ujian tidak dapat dimuat.")
		return
	}
	success(w, items)
}

type startExam struct {
	ID                string            `json:"id"`
	ExamID            string            `json:"exam_id"`
	Title             string            `json:"title"`
	SubjectName       string            `json:"subject_name"`
	Status            string            `json:"status"`
	StartedAt         time.Time         `json:"started_at"`
	DeadlineAt        time.Time         `json:"deadline_at"`
	ServerTime        time.Time         `json:"server_time"`
	RequireFullscreen bool              `json:"require_fullscreen"`
	LogFocusChanges   bool              `json:"log_focus_changes"`
	LogClipboard      bool              `json:"log_clipboard"`
	Questions         []attemptQuestion `json:"questions"`
	Answers           []savedAnswer     `json:"answers"`
}
type attemptQuestion struct {
	ID      string          `json:"id"`
	Number  int             `json:"number"`
	Marked  bool            `json:"marked_for_review"`
	Type    string          `json:"question_type"`
	Content json.RawMessage `json:"content"`
	Points  float64         `json:"points"`
	Options []attemptOption `json:"options,omitempty"`
}
type attemptOption struct {
	ID      string          `json:"id"`
	Content json.RawMessage `json:"content"`
	Number  int             `json:"number"`
}
type savedAnswer struct {
	QuestionID string          `json:"question_id"`
	Answer     json.RawMessage `json:"answer"`
	Version    int64           `json:"version"`
	SavedAt    time.Time       `json:"saved_at"`
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	examID := strings.ToLower(chi.URLParam(r, "id"))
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
	if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, examID+":"+p.ID); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	var existing string
	err = tx.QueryRow(r.Context(), `SELECT id::text FROM exam_attempts WHERE exam_id=$1::uuid AND student_id=$2::uuid AND status='in_progress'`, examID, p.ID).Scan(&existing)
	if err == nil {
		tx.Rollback(r.Context())
		payload, e := h.load(r.Context(), existing, p.ID)
		if e != nil {
			fail(w, 500, "Attempt tidak dapat dipulihkan.")
			return
		}
		success(w, payload)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	var title, subject, status string
	var start, end time.Time
	var dbNow time.Time
	var duration, maxAttempts int
	var randomQuestions, randomOptions bool
	var requireFullscreen, logFocus, logClipboard bool
	err = tx.QueryRow(r.Context(), `SELECT e.title,s.name,e.status,e.starts_at,e.ends_at,e.duration_minutes,e.max_attempts,e.randomize_questions,e.randomize_options,e.require_fullscreen,e.log_focus_changes,e.log_clipboard FROM exams e JOIN subjects s ON s.id=e.subject_id WHERE e.id=$1::uuid AND e.published_at IS NOT NULL AND (EXISTS(SELECT 1 FROM exam_assignments ea JOIN users u ON u.id=ea.student_id AND u.is_active WHERE ea.exam_id=e.id AND ea.student_id=$2::uuid) OR EXISTS(SELECT 1 FROM exam_class_assignments eca JOIN class_students cs ON cs.class_id=eca.class_id JOIN users u ON u.id=cs.student_id AND u.is_active WHERE eca.exam_id=e.id AND cs.student_id=$2::uuid)) FOR SHARE OF e`, examID, p.ID).Scan(&title, &subject, &status, &start, &end, &duration, &maxAttempts, &randomQuestions, &randomOptions, &requireFullscreen, &logFocus, &logClipboard)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Ujian tidak ditemukan atau Anda tidak terdaftar sebagai peserta.")
		return
	}
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if status != "scheduled" && status != "active" {
		fail(w, 409, "Ujian tidak sedang tersedia.")
		return
	}
	if err = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&dbNow); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if dbNow.Before(start) || !dbNow.Before(end) {
		fail(w, 409, "Ujian belum dimulai atau waktu ujian telah berakhir.")
		return
	}
	var count int
	err = tx.QueryRow(r.Context(), `SELECT count(*)::int FROM exam_attempts WHERE exam_id=$1::uuid AND student_id=$2::uuid`, examID, p.ID).Scan(&count)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if count >= maxAttempts {
		fail(w, 409, "Jumlah percobaan ujian Anda telah habis.")
		return
	}
	deadline := effectiveDeadline(dbNow, duration, end)
	var attemptID string
	err = tx.QueryRow(r.Context(), `INSERT INTO exam_attempts(exam_id,student_id,attempt_number,status,started_at,deadline_at) VALUES($1::uuid,$2::uuid,$3,'in_progress',$4,$5) RETURNING id::text`, examID, p.ID, count+1, dbNow, deadline).Scan(&attemptID)
	if err != nil {
		fail(w, 409, "Percobaan ujian tidak dapat dimulai. Muat ulang untuk melanjutkan.")
		return
	}
	type qrow struct {
		id       string
		typ      string
		content  json.RawMessage
		points   float64
		position int
		options  json.RawMessage
	}
	rows, err := tx.Query(r.Context(), `SELECT q.id::text,q.question_type,q.content,eq.points,eq.position,COALESCE(jsonb_agg(jsonb_build_object('id',qo.id::text,'content',qo.content) ORDER BY qo.position) FILTER(WHERE qo.id IS NOT NULL),'[]'::jsonb) FROM exam_questions eq JOIN questions q ON q.id=eq.question_id LEFT JOIN question_options qo ON qo.question_id=q.id WHERE eq.exam_id=$1::uuid GROUP BY q.id,eq.points,eq.position ORDER BY eq.position`, examID)
	if err != nil {
		fail(w, 500, "Soal ujian tidak dapat dimuat.")
		return
	}
	qs := make([]qrow, 0)
	for rows.Next() {
		var q qrow
		if rows.Scan(&q.id, &q.typ, &q.content, &q.points, &q.position, &q.options) != nil {
			rows.Close()
			fail(w, 500, "Soal ujian tidak dapat dimuat.")
			return
		}
		qs = append(qs, q)
	}
	rows.Close()
	if rows.Err() != nil {
		fail(w, 500, "Soal ujian tidak dapat dimuat.")
		return
	}
	if len(qs) == 0 {
		fail(w, 409, "Ujian belum memiliki soal.")
		return
	}
	if randomQuestions {
		if err = shuffleQuestions(qs); err != nil {
			fail(w, 500, "Urutan soal tidak dapat dibuat.")
			return
		}
	}
	result := startExam{ID: attemptID, ExamID: examID, Title: title, SubjectName: subject, Status: "in_progress", StartedAt: dbNow, DeadlineAt: deadline, ServerTime: dbNow, RequireFullscreen: requireFullscreen, LogFocusChanges: logFocus, LogClipboard: logClipboard, Questions: make([]attemptQuestion, 0, len(qs)), Answers: []savedAnswer{}}
	for i, q := range qs {
		opts := make([]attemptOption, 0)
		if err = json.Unmarshal(q.options, &opts); err != nil {
			fail(w, 500, "Pilihan jawaban tidak dapat dimuat.")
			return
		}
		if randomOptions && len(opts) > 1 {
			if err = shuffleOptions(opts); err != nil {
				fail(w, 500, "Urutan pilihan tidak dapat dibuat.")
				return
			}
		}
		optionIDs := make([]string, 0, len(opts))
		outOpts := make([]attemptOption, len(opts))
		for j, o := range opts {
			o.Number = j + 1
			outOpts[j] = o
			optionIDs = append(optionIDs, o.ID)
		}
		if _, err = tx.Exec(r.Context(), `INSERT INTO attempt_questions(attempt_id,question_id,position,option_order) VALUES($1::uuid,$2::uuid,$3,$4::uuid[])`, attemptID, q.id, i+1, optionIDs); err != nil {
			fail(w, 500, "Urutan soal tidak dapat disimpan.")
			return
		}
		result.Questions = append(result.Questions, attemptQuestion{ID: q.id, Number: i + 1, Type: q.typ, Content: q.content, Points: q.points, Options: outOpts})
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Percobaan ujian tidak dapat dimulai.")
		return
	}
	successStatus(w, 201, result)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID percobaan tidak valid.")
		return
	}
	out, err := h.load(r.Context(), id, p.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Percobaan tidak ditemukan.")
		return
	}
	if err != nil {
		fail(w, 500, "Percobaan tidak dapat dimuat.")
		return
	}
	success(w, out)
}
func (h *Handler) load(ctx context.Context, id, studentID string) (startExam, error) {
	var out startExam
	var status string
	err := h.pool.QueryRow(ctx, `SELECT a.id::text,a.exam_id::text,e.title,s.name,a.status,a.started_at,a.deadline_at,now(),e.require_fullscreen,e.log_focus_changes,e.log_clipboard FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN subjects s ON s.id=e.subject_id WHERE a.id=$1::uuid AND a.student_id=$2::uuid`, id, studentID).Scan(&out.ID, &out.ExamID, &out.Title, &out.SubjectName, &status, &out.StartedAt, &out.DeadlineAt, &out.ServerTime, &out.RequireFullscreen, &out.LogFocusChanges, &out.LogClipboard)
	if err != nil {
		return out, err
	}
	out.Status = status
	rows, err := h.pool.Query(ctx, `SELECT q.id::text,aq.position,aq.marked_for_review,q.question_type,q.content,eq.points,COALESCE(jsonb_agg(jsonb_build_object('id',qo.id::text,'content',qo.content,'number',ord.n) ORDER BY ord.n) FILTER(WHERE qo.id IS NOT NULL),'[]'::jsonb) FROM attempt_questions aq JOIN questions q ON q.id=aq.question_id JOIN exam_questions eq ON eq.exam_id=(SELECT exam_id FROM exam_attempts WHERE id=aq.attempt_id) AND eq.question_id=aq.question_id LEFT JOIN LATERAL unnest(aq.option_order) WITH ORDINALITY AS ord(option_id,n) ON true LEFT JOIN question_options qo ON qo.id=ord.option_id WHERE aq.attempt_id=$1::uuid GROUP BY q.id,aq.position,aq.marked_for_review,eq.points ORDER BY aq.position`, id)
	if err != nil {
		return out, err
	}
	out.Questions = make([]attemptQuestion, 0)
	for rows.Next() {
		var q attemptQuestion
		var options json.RawMessage
		if rows.Scan(&q.ID, &q.Number, &q.Marked, &q.Type, &q.Content, &q.Points, &options) != nil {
			rows.Close()
			return out, errors.New("question read failed")
		}
		if err = json.Unmarshal(options, &q.Options); err != nil {
			rows.Close()
			return out, errors.New("option read failed")
		}
		out.Questions = append(out.Questions, q)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return out, err
	}
	aRows, err := h.pool.Query(ctx, `SELECT question_id::text,answer,version,saved_at FROM student_answers WHERE attempt_id=$1::uuid ORDER BY question_id`, id)
	if err != nil {
		return out, err
	}
	out.Answers = make([]savedAnswer, 0)
	for aRows.Next() {
		var a savedAnswer
		if aRows.Scan(&a.QuestionID, &a.Answer, &a.Version, &a.SavedAt) != nil {
			aRows.Close()
			return out, errors.New("answer read failed")
		}
		out.Answers = append(out.Answers, a)
	}
	aRows.Close()
	return out, aRows.Err()
}

func (h *Handler) saveAnswer(w http.ResponseWriter, r *http.Request) {
	attemptID, qid := chi.URLParam(r, "id"), chi.URLParam(r, "questionID")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(attemptID) || !validUUID(qid) {
		fail(w, 400, "ID tidak valid.")
		return
	}
	var in struct {
		Answer  json.RawMessage `json:"answer"`
		Version int64           `json:"version"`
	}
	if !decode(w, r, &in) || !validAnswerJSON(in.Answer) || in.Version < 1 {
		fail(w, 400, "Jawaban tidak valid.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var deadline time.Time
	var status string
	var now time.Time
	err = tx.QueryRow(r.Context(), `SELECT status,deadline_at FROM exam_attempts WHERE id=$1::uuid AND student_id=$2::uuid FOR UPDATE`, attemptID, p.ID).Scan(&status, &deadline)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Percobaan tidak ditemukan.")
		return
	}
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if status != "in_progress" {
		fail(w, 409, "Percobaan sudah dikirim atau ditutup.")
		return
	}
	if err = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&now); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if !now.Before(deadline) {
		if err = expireLocked(r.Context(), tx, attemptID, now); err != nil {
			fail(w, 500, "Percobaan tidak dapat ditutup.")
			return
		}
		if err = tx.Commit(r.Context()); err != nil {
			fail(w, 500, "Percobaan tidak dapat ditutup.")
			return
		}
		fail(w, 409, "Waktu ujian telah berakhir.")
		return
	}
	var typ string
	var optionIDs []string
	err = tx.QueryRow(r.Context(), `SELECT q.question_type,aq.option_order FROM attempt_questions aq JOIN questions q ON q.id=aq.question_id WHERE aq.attempt_id=$1::uuid AND aq.question_id=$2::uuid`, attemptID, qid).Scan(&typ, &optionIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Soal tidak termasuk dalam percobaan ini.")
		return
	}
	if err != nil {
		fail(w, 500, "Jawaban tidak dapat disimpan.")
		return
	}
	if !validAnswer(typ, in.Answer, optionIDs) {
		fail(w, 400, "Format jawaban tidak sesuai dengan tipe soal.")
		return
	}
	var savedVersion int64
	var savedAt time.Time
	err = tx.QueryRow(r.Context(), `INSERT INTO student_answers(attempt_id,question_id,answer,version,saved_at) VALUES($1::uuid,$2::uuid,$3::jsonb,$4,now()) ON CONFLICT(attempt_id,question_id) DO UPDATE SET answer=EXCLUDED.answer,version=EXCLUDED.version,saved_at=now() WHERE student_answers.version<EXCLUDED.version RETURNING version,saved_at`, attemptID, qid, in.Answer, in.Version).Scan(&savedVersion, &savedAt)
	if err != nil {
		var current int64
		var sameAnswer bool
		var currentSaved time.Time
		if e := tx.QueryRow(r.Context(), `SELECT version,answer=$3::jsonb,saved_at FROM student_answers WHERE attempt_id=$1::uuid AND question_id=$2::uuid`, attemptID, qid, in.Answer).Scan(&current, &sameAnswer, &currentSaved); e != nil {
			fail(w, 500, "Jawaban tidak dapat disimpan.")
			return
		}
		if current == in.Version && sameAnswer {
			success(w, map[string]any{"status": "saved", "version": current, "saved_at": currentSaved})
			return
		}
		write(w, http.StatusConflict, map[string]any{"error": map[string]string{
			"code": "answer_version_conflict", "message": "Jawaban lebih baru sudah tersimpan.",
		}})
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Jawaban tidak dapat disimpan.")
		return
	}
	success(w, map[string]any{"status": "saved", "version": savedVersion, "saved_at": savedAt})
}

func (h *Handler) review(w http.ResponseWriter, r *http.Request) {
	attemptID, qid := chi.URLParam(r, "id"), chi.URLParam(r, "questionID")
	p, _ := auth.CurrentPrincipal(r)
	var in struct {
		Marked bool `json:"marked_for_review"`
	}
	if !validUUID(attemptID) || !validUUID(qid) || !decode(w, r, &in) {
		fail(w, 400, "Data penanda soal tidak valid.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var status string
	var deadline, now time.Time
	if err = tx.QueryRow(r.Context(), `SELECT status,deadline_at FROM exam_attempts WHERE id=$1::uuid AND student_id=$2::uuid FOR UPDATE`, attemptID, p.ID).Scan(&status, &deadline); errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Percobaan tidak ditemukan.")
		return
	} else if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if err = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&now); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if status != "in_progress" || !now.Before(deadline) {
		fail(w, 409, "Percobaan sudah ditutup.")
		return
	}
	tag, err := tx.Exec(r.Context(), `UPDATE attempt_questions SET marked_for_review=$3 WHERE attempt_id=$1::uuid AND question_id=$2::uuid`, attemptID, qid, in.Marked)
	if err != nil {
		fail(w, 500, "Penanda tidak dapat disimpan.")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Soal tidak ditemukan dalam percobaan ini.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Penanda tidak dapat disimpan.")
		return
	}
	success(w, map[string]bool{"marked_for_review": in.Marked})
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID percobaan tidak valid.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var status, visibility string
	var deadline, now time.Time
	var submittedAt *time.Time
	var score float64
	err = tx.QueryRow(r.Context(), `SELECT a.status,a.deadline_at,a.submitted_at,coalesce(a.score,0),e.result_visibility FROM exam_attempts a JOIN exams e ON e.id=a.exam_id WHERE a.id=$1::uuid AND a.student_id=$2::uuid FOR UPDATE OF a`, id, p.ID).Scan(&status, &deadline, &submittedAt, &score, &visibility)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Percobaan tidak ditemukan.")
		return
	}
	if err != nil {
		fail(w, 500, "Pengumpulan jawaban gagal.")
		return
	}
	if status == "submitted" || status == "expired" || status == "graded" {
		success(w, submission(status, submittedAt, visibility, score))
		return
	}
	if status != "in_progress" {
		fail(w, 409, "Percobaan tidak dapat dikirim.")
		return
	}
	if err = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&now); err != nil {
		fail(w, 500, "Pengumpulan jawaban gagal.")
		return
	}
	next := "submitted"
	if !now.Before(deadline) {
		next = "expired"
	}
	if err = finalizeLocked(r.Context(), tx, id, next, now); err != nil {
		fail(w, 500, "Nilai tidak dapat dihitung.")
		return
	}
	if visibility == "immediate" {
		if err = tx.QueryRow(r.Context(), `SELECT coalesce(score,0) FROM exam_attempts WHERE id=$1::uuid`, id).Scan(&score); err != nil {
			fail(w, 500, "Nilai tidak dapat dihitung.")
			return
		}
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Pengumpulan jawaban gagal.")
		return
	}
	success(w, submission(next, &now, visibility, score))
}

func submission(status string, submittedAt *time.Time, visibility string, score float64) map[string]any {
	out := map[string]any{"status": status, "submitted_at": submittedAt}
	if visibility == "immediate" {
		out["score"] = score
	}
	return out
}

func (h *Handler) activity(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	var in struct {
		Type    string         `json:"event_type"`
		Details map[string]any `json:"details"`
	}
	if !validUUID(id) || !decode(w, r, &in) || !validEvent(in.Type) {
		fail(w, 400, "Aktivitas tidak valid.")
		return
	}
	data, _ := json.Marshal(in.Details)
	if len(data) > 4096 {
		fail(w, 400, "Rincian aktivitas terlalu besar.")
		return
	}
	tag, err := h.pool.Exec(r.Context(), `INSERT INTO exam_activity_logs(attempt_id,event_type,details) SELECT $1::uuid,$3,$4::jsonb WHERE EXISTS(SELECT 1 FROM exam_attempts a JOIN exams e ON e.id=a.exam_id WHERE a.id=$1::uuid AND a.student_id=$2::uuid AND a.status='in_progress' AND (CASE WHEN $3 IN ('visibility_hidden','visibility_visible') THEN e.log_focus_changes WHEN $3='fullscreen_exit' THEN e.log_focus_changes OR e.require_fullscreen WHEN $3 IN ('copy_attempt','paste_attempt') THEN e.log_clipboard ELSE true END))`, id, p.ID, in.Type, data)
	if err != nil {
		fail(w, 500, "Aktivitas tidak dapat dicatat.")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Percobaan tidak ditemukan.")
		return
	}
	success(w, map[string]string{"status": "recorded"})
}

func expireLocked(ctx context.Context, tx pgx.Tx, id string, now time.Time) error {
	return finalizeLocked(ctx, tx, id, "expired", now)
}
func finalizeLocked(ctx context.Context, tx pgx.Tx, id, status string, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO grading_records(attempt_id,question_id,points_awarded,finalized_at)
SELECT $1::uuid,eq.question_id,
       CASE WHEN sa.answer->>'option_id'=correct.id::text THEN eq.points ELSE 0 END,
       $2
FROM exam_attempts a
JOIN exam_questions eq ON eq.exam_id=a.exam_id
JOIN questions q ON q.id=eq.question_id AND q.question_type='single_choice'
JOIN question_options correct ON correct.question_id=q.id AND correct.is_correct
LEFT JOIN student_answers sa ON sa.attempt_id=a.id AND sa.question_id=q.id
WHERE a.id=$1::uuid
ON CONFLICT(attempt_id,question_id) DO UPDATE
SET points_awarded=EXCLUDED.points_awarded,finalized_at=EXCLUDED.finalized_at`, id, now)
	if err != nil {
		return err
	}
	var score float64
	if err = tx.QueryRow(ctx, `SELECT coalesce(sum(gr.points_awarded),0) FROM grading_records gr JOIN questions q ON q.id=gr.question_id WHERE gr.attempt_id=$1::uuid AND q.question_type='single_choice'`, id).Scan(&score); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE exam_attempts SET status=$2,submitted_at=$3,score=$4,updated_at=$3 WHERE id=$1::uuid`, id, status, now, score)
	return err
}
func shuffleQuestions[T any](items []T) error {
	for i := len(items) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return err
		}
		j := int(n.Int64())
		items[i], items[j] = items[j], items[i]
	}
	return nil
}
func shuffleOptions(items []attemptOption) error { return shuffleQuestions(items) }
func validAnswerJSON(b json.RawMessage) bool {
	if len(b) == 0 || len(b) > 64<<10 {
		return false
	}
	var m map[string]any
	return json.Unmarshal(b, &m) == nil && m != nil
}
func validAnswer(typ string, b json.RawMessage, opts []string) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		return false
	}
	switch typ {
	case "essay":
		var text string
		if json.Unmarshal(m["text"], &text) != nil {
			return false
		}
		return len(text) <= 60000
	case "single_choice":
		var id string
		if json.Unmarshal(m["option_id"], &id) != nil {
			return false
		}
		for _, o := range opts {
			if o == id {
				return true
			}
		}
	}
	return false
}
func validEvent(s string) bool {
	switch s {
	case "visibility_hidden", "visibility_visible", "fullscreen_exit", "copy_attempt", "paste_attempt", "connection_lost", "connection_restored":
		return true
	}
	return false
}
func effectiveDeadline(start time.Time, durationMinutes int, examEnd time.Time) time.Time {
	deadline := start.Add(time.Duration(durationMinutes) * time.Minute)
	if examEnd.Before(deadline) {
		return examEnd
	}
	return deadline
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func validUUID(s string) bool { return uuidPattern.MatchString(s) }
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return false
	}
	var x any
	return d.Decode(&x) == io.EOF
}
func fail(w http.ResponseWriter, s int, m string) {
	write(w, s, map[string]any{"error": map[string]string{"code": "request_failed", "message": m}})
}
func success(w http.ResponseWriter, d any)              { write(w, 200, map[string]any{"data": d}) }
func successStatus(w http.ResponseWriter, s int, d any) { write(w, s, map[string]any{"data": d}) }
func write(w http.ResponseWriter, s int, d any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(s)
	_ = json.NewEncoder(w).Encode(d)
}
func trim(v string) string { return strings.TrimSpace(v) }
