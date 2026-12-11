package questions

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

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
		r.Route("/question-banks", func(r chi.Router) {
			r.Use(auth.RequireRoles("super_admin", "admin", "teacher"))
			r.Get("/", h.listBanks)
			r.Post("/", h.createBank)
			r.Get("/{id}", h.getBank)
			r.Patch("/{id}", h.updateBank)
			r.Delete("/{id}", h.deleteBank)
			r.Get("/{id}/questions", h.listQuestions)
			r.Post("/{id}/questions", h.createQuestion)
		})
		r.Route("/questions", func(r chi.Router) {
			r.Use(auth.RequireRoles("super_admin", "admin", "teacher"))
			r.Get("/{id}", h.getQuestion)
			r.Put("/{id}", h.replaceQuestion)
			r.Delete("/{id}", h.deleteQuestion)
		})
	})
}

func (h *Handler) listBanks(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.CurrentPrincipal(r)
	rows, err := h.pool.Query(r.Context(), `SELECT qb.id::text,qb.subject_id::text,s.name,qb.owner_id::text,qb.name,qb.description,count(q.id)::int,qb.created_at FROM question_banks qb JOIN subjects s ON s.id=qb.subject_id LEFT JOIN questions q ON q.bank_id=qb.id WHERE ($1 OR qb.owner_id=$2::uuid) AND ($3='' OR qb.name ILIKE '%'||$3||'%' OR s.name ILIKE '%'||$3||'%') GROUP BY qb.id,s.id ORDER BY qb.updated_at DESC`, canManageAll(p), p.ID, strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer rows.Close()
	items := make([]bank, 0)
	for rows.Next() {
		var b bank
		if rows.Scan(&b.ID, &b.SubjectID, &b.SubjectName, &b.OwnerID, &b.Name, &b.Description, &b.QuestionCount, &b.CreatedAt) != nil {
			fail(w, 500, "Terjadi kesalahan pada server.")
			return
		}
		items = append(items, b)
	}
	if rows.Err() != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	success(w, items)
}

type bank struct {
	ID            string `json:"id"`
	SubjectID     string `json:"subject_id"`
	SubjectName   string `json:"subject_name,omitempty"`
	OwnerID       string `json:"owner_id,omitempty"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	QuestionCount int    `json:"question_count,omitempty"`
	CreatedAt     any    `json:"created_at,omitempty"`
}

func (h *Handler) createBank(w http.ResponseWriter, r *http.Request) {
	var in bank
	if !decode(w, r, &in) || !validBank(in) {
		fail(w, 400, "Data bank soal tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	var id string
	err := h.pool.QueryRow(r.Context(), `INSERT INTO question_banks(subject_id,owner_id,name,description) SELECT $1::uuid,$2::uuid,$3,$4 WHERE EXISTS(SELECT 1 FROM subjects WHERE id=$1::uuid) RETURNING id::text`, in.SubjectID, p.ID, strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 400, "Mata pelajaran tidak ditemukan.")
		return
	}
	if err != nil {
		conflict(w, err)
		return
	}
	if h.audit(r, p.ID, "question_bank.created", "question_bank", id) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	successStatus(w, 201, map[string]string{"id": id})
}
func (h *Handler) getBank(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.CurrentPrincipal(r)
	b, err := h.fetchBank(r, chi.URLParam(r, "id"), p)
	if err != nil {
		notfound(w, err)
		return
	}
	success(w, b)
}
func (h *Handler) updateBank(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID bank soal tidak valid.")
		return
	}
	if !h.ownsBank(r, id, p) {
		fail(w, 404, "Bank soal tidak ditemukan.")
		return
	}
	var in struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if !decode(w, r, &in) || in.Name == nil && in.Description == nil {
		fail(w, 400, "Perubahan tidak valid.")
		return
	}
	if in.Name != nil && (strings.TrimSpace(*in.Name) == "" || len(*in.Name) > 160) || in.Description != nil && len(*in.Description) > 2000 {
		fail(w, 400, "Data bank soal tidak valid.")
		return
	}
	tag, err := h.pool.Exec(r.Context(), `UPDATE question_banks SET name=COALESCE(NULLIF($2,''),name),description=COALESCE($3,description),updated_at=now() WHERE id=$1::uuid`, id, trim(in.Name), in.Description)
	if err != nil {
		conflict(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Bank soal tidak ditemukan.")
		return
	}
	if h.audit(r, p.ID, "question_bank.updated", "question_bank", id) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	success(w, map[string]string{"status": "updated"})
}
func (h *Handler) deleteBank(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID bank soal tidak valid.")
		return
	}
	if !h.ownsBank(r, id, p) {
		fail(w, 404, "Bank soal tidak ditemukan.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	tag, err := tx.Exec(r.Context(), `DELETE FROM question_banks WHERE id=$1::uuid`, id)
	if err != nil {
		fail(w, 409, "Bank soal masih digunakan oleh ujian.")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Bank soal tidak ditemukan.")
		return
	}
	if err = auditTx(r, tx, p.ID, "question_bank.deleted", "question_bank", id); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) listQuestions(w http.ResponseWriter, r *http.Request) {
	bankID := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !h.ownsBank(r, bankID, p) {
		fail(w, 404, "Bank soal tidak ditemukan.")
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT id::text,bank_id::text,question_type,content,difficulty,points,created_at FROM questions WHERE bank_id=$1::uuid ORDER BY created_at`, bankID)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer rows.Close()
	out := make([]question, 0)
	for rows.Next() {
		var q question
		if rows.Scan(&q.ID, &q.BankID, &q.Type, &q.Content, &q.Difficulty, &q.Points, &q.CreatedAt) != nil {
			fail(w, 500, "Terjadi kesalahan pada server.")
			return
		}
		out = append(out, q)
	}
	success(w, out)
}

type optionInput struct {
	Content  json.RawMessage `json:"content"`
	Correct  bool            `json:"is_correct"`
	Position int             `json:"position"`
}
type questionInput struct {
	Type       string          `json:"question_type"`
	Content    json.RawMessage `json:"content"`
	Difficulty string          `json:"difficulty"`
	Points     float64         `json:"points"`
	Options    []optionInput   `json:"options"`
}
type question struct {
	ID         string          `json:"id"`
	BankID     string          `json:"bank_id"`
	Type       string          `json:"question_type"`
	Content    json.RawMessage `json:"content"`
	Difficulty string          `json:"difficulty"`
	Points     float64         `json:"points"`
	Options    []option        `json:"options,omitempty"`
	CreatedAt  any             `json:"created_at,omitempty"`
}
type option struct {
	ID       string          `json:"id"`
	Content  json.RawMessage `json:"content"`
	Correct  bool            `json:"is_correct"`
	Position int             `json:"position"`
}

func (h *Handler) createQuestion(w http.ResponseWriter, r *http.Request) {
	bankID := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !h.ownsBank(r, bankID, p) {
		fail(w, 404, "Bank soal tidak ditemukan.")
		return
	}
	var in questionInput
	if !decode(w, r, &in) || !validQuestion(in) {
		fail(w, 400, "Data soal tidak valid.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO questions(bank_id,question_type,content,difficulty,points) VALUES($1::uuid,$2,$3::jsonb,$4,$5) RETURNING id::text`, bankID, in.Type, in.Content, in.Difficulty, in.Points).Scan(&id)
	if err != nil {
		fail(w, 500, "Soal tidak dapat disimpan.")
		return
	}
	if err = insertOptions(r, tx, id, in.Options); err != nil {
		fail(w, 500, "Pilihan jawaban tidak dapat disimpan.")
		return
	}
	if err = auditTx(r, tx, p.ID, "question.created", "question", id); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	q := question{ID: id, BankID: bankID, Type: in.Type, Content: in.Content, Difficulty: in.Difficulty, Points: in.Points}
	q.Options = toOptions(in.Options)
	successStatus(w, 201, q)
}
func (h *Handler) getQuestion(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.CurrentPrincipal(r)
	q, err := h.fetchQuestion(r, chi.URLParam(r, "id"), p)
	if err != nil {
		notfound(w, err)
		return
	}
	success(w, q)
}
func (h *Handler) replaceQuestion(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID soal tidak valid.")
		return
	}
	old, err := h.fetchQuestion(r, id, p)
	if err != nil {
		notfound(w, err)
		return
	}
	var in questionInput
	if !decode(w, r, &in) || !validQuestion(in) {
		fail(w, 400, "Data soal tidak valid.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	tag, err := tx.Exec(r.Context(), `UPDATE questions SET question_type=$2,content=$3::jsonb,difficulty=$4,points=$5,updated_at=now() WHERE id=$1::uuid`, id, in.Type, in.Content, in.Difficulty, in.Points)
	if err != nil {
		conflict(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Soal tidak ditemukan.")
		return
	}
	if _, err = tx.Exec(r.Context(), `DELETE FROM question_options WHERE question_id=$1::uuid`, id); err != nil {
		conflict(w, err)
		return
	}
	if err = insertOptions(r, tx, id, in.Options); err != nil {
		fail(w, 500, "Pilihan jawaban tidak dapat disimpan.")
		return
	}
	if err = auditTx(r, tx, p.ID, "question.updated", "question", id); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	q := question{ID: old.ID, BankID: old.BankID, Type: in.Type, Content: in.Content, Difficulty: in.Difficulty, Points: in.Points, Options: toOptions(in.Options)}
	success(w, q)
}
func (h *Handler) deleteQuestion(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !validUUID(id) {
		fail(w, 400, "ID soal tidak valid.")
		return
	}
	if _, err := h.fetchQuestion(r, id, p); err != nil {
		notfound(w, err)
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	tag, err := tx.Exec(r.Context(), `DELETE FROM questions WHERE id=$1::uuid`, id)
	if err != nil {
		fail(w, 409, "Soal telah digunakan dalam ujian.")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Soal tidak ditemukan.")
		return
	}
	if err = auditTx(r, tx, p.ID, "question.deleted", "question", id); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) fetchBank(r *http.Request, id string, p auth.Principal) (bank, error) {
	if !validUUID(id) {
		return bank{}, pgx.ErrNoRows
	}
	var b bank
	err := h.pool.QueryRow(r.Context(), `SELECT id::text,subject_id::text,owner_id::text,name,description FROM question_banks WHERE id=$1::uuid AND ($2 OR owner_id=$3::uuid)`, id, canManageAll(p), p.ID).Scan(&b.ID, &b.SubjectID, &b.OwnerID, &b.Name, &b.Description)
	return b, err
}
func (h *Handler) ownsBank(r *http.Request, id string, p auth.Principal) bool {
	_, err := h.fetchBank(r, id, p)
	return err == nil
}
func (h *Handler) fetchQuestion(r *http.Request, id string, p auth.Principal) (question, error) {
	if !validUUID(id) {
		return question{}, pgx.ErrNoRows
	}
	var q question
	err := h.pool.QueryRow(r.Context(), `SELECT q.id::text,q.bank_id::text,q.question_type,q.content,q.difficulty,q.points,q.created_at FROM questions q JOIN question_banks b ON b.id=q.bank_id WHERE q.id=$1::uuid AND ($2 OR b.owner_id=$3::uuid)`, id, canManageAll(p), p.ID).Scan(&q.ID, &q.BankID, &q.Type, &q.Content, &q.Difficulty, &q.Points, &q.CreatedAt)
	if err != nil {
		return q, err
	}
	rows, err := h.pool.Query(r.Context(), `SELECT id::text,content,is_correct,position FROM question_options WHERE question_id=$1::uuid ORDER BY position`, id)
	if err != nil {
		return q, err
	}
	defer rows.Close()
	for rows.Next() {
		var o option
		if rows.Scan(&o.ID, &o.Content, &o.Correct, &o.Position) != nil {
			return q, errors.New("read options")
		}
		q.Options = append(q.Options, o)
	}
	return q, rows.Err()
}
func canManageAll(p auth.Principal) bool {
	for _, r := range p.Roles {
		if r == "admin" || r == "super_admin" {
			return true
		}
	}
	return false
}
func validBank(b bank) bool {
	return validUUID(b.SubjectID) && strings.TrimSpace(b.Name) != "" && len(b.Name) <= 160 && len(b.Description) <= 2000
}
func validQuestion(q questionInput) bool {
	if !validContent(q.Content) || q.Points <= 0 || q.Points > 10000 {
		return false
	}
	switch q.Difficulty {
	case "easy", "medium", "hard":
	default:
		return false
	}
	switch q.Type {
	case "essay":
		return len(q.Options) == 0
	case "single_choice":
		if len(q.Options) < 2 || len(q.Options) > 12 {
			return false
		}
		correct := 0
		seen := map[int]bool{}
		for _, o := range q.Options {
			if !validContent(o.Content) || o.Position < 1 || o.Position > 12 || seen[o.Position] {
				return false
			}
			seen[o.Position] = true
			if o.Correct {
				correct++
			}
		}
		return correct == 1
	default:
		return false
	}
}
func validContent(b json.RawMessage) bool {
	if len(b) == 0 || len(b) > 64<<10 {
		return false
	}
	var obj map[string]any
	return json.Unmarshal(b, &obj) == nil && obj != nil
}
func insertOptions(r *http.Request, tx pgx.Tx, qid string, opts []optionInput) error {
	for i, o := range opts {
		position := o.Position
		if position == 0 {
			position = i + 1
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO question_options(question_id,content,is_correct,position) VALUES($1::uuid,$2::jsonb,$3,$4)`, qid, o.Content, o.Correct, position); err != nil {
			return err
		}
	}
	return nil
}
func toOptions(in []optionInput) []option {
	out := make([]option, 0, len(in))
	for i, o := range in {
		p := o.Position
		if p == 0 {
			p = i + 1
		}
		out = append(out, option{Content: o.Content, Correct: o.Correct, Position: p})
	}
	return out
}
func (h *Handler) audit(r *http.Request, actor, action, entity, id string) error {
	_, err := h.pool.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id) VALUES($1::uuid,$2,$3,$4::uuid)`, actor, action, entity, id)
	return err
}
func auditTx(r *http.Request, tx pgx.Tx, actor, action, entity, id string) error {
	_, err := tx.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id) VALUES($1::uuid,$2,$3,$4::uuid)`, actor, action, entity, id)
	return err
}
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
func validUUID(s string) bool { return uuidPattern.MatchString(s) }

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func trim(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}
func conflict(w http.ResponseWriter, err error) {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		fail(w, 409, "Data sudah digunakan.")
		return
	}
	if errors.As(err, &pe) && pe.Code == "55000" {
		fail(w, 409, "Soal ujian yang sudah dipublikasikan tidak dapat diubah.")
		return
	}
	fail(w, 500, "Terjadi kesalahan pada server.")
}
func notfound(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Data tidak ditemukan.")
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
