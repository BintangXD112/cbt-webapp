package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"cbt-platform/apps/api/internal/modules/auth"
	"cbt-platform/apps/api/internal/platform/security"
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
		r.Route("/users", func(r chi.Router) {
			r.Use(auth.RequireRoles("super_admin", "admin"))
			r.Get("/", h.listUsers)
			r.Post("/", h.createUser)
			r.Post("/import.csv", h.importStudents)
			r.Get("/{id}", h.getUser)
			r.Patch("/{id}", h.updateUser)
			r.Post("/{id}/password", h.resetPassword)
			r.Delete("/{id}", h.deactivateUser)
		})
		r.Route("/classes", func(r chi.Router) {
			r.Use(auth.RequireRoles("super_admin", "admin"))
			r.Get("/", h.listClasses)
			r.Post("/", h.createClass)
			r.Patch("/{id}", h.updateClass)
			r.Delete("/{id}", h.deleteClass)
			r.Post("/{id}/students", h.enrollStudent)
			r.Delete("/{id}/students/{studentID}", h.removeStudent)
		})
		r.Route("/subjects", func(r chi.Router) {
			r.Use(auth.RequireRoles("super_admin", "admin", "teacher"))
			r.Get("/", h.listSubjects)
			r.Post("/", h.createSubject)
			r.Patch("/{id}", h.updateSubject)
			r.Delete("/{id}", h.deleteSubject)
		})
	})
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	limit, offset := pagination(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	rows, err := h.pool.Query(r.Context(), `SELECT u.id::text,u.username,coalesce(u.email,''),u.full_name,u.is_active,coalesce(array_agg(ro.name ORDER BY ro.name) FILTER (WHERE ro.name IS NOT NULL),'{}'),u.created_at FROM users u LEFT JOIN user_roles ur ON ur.user_id=u.id LEFT JOIN roles ro ON ro.id=ur.role_id WHERE ($1='' OR u.username ILIKE '%'||$1||'%' OR u.full_name ILIKE '%'||$1||'%' OR coalesce(u.email,'') ILIKE '%'||$1||'%') GROUP BY u.id ORDER BY u.full_name,u.username LIMIT $2 OFFSET $3`, q, limit, offset)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, username, email, name string
		var active bool
		var roles []string
		var created any
		if err := rows.Scan(&id, &username, &email, &name, &active, &roles, &created); err != nil {
			fail(w, 500, "Terjadi kesalahan pada server.")
			return
		}
		items = append(items, map[string]any{"id": id, "username": username, "email": email, "full_name": name, "is_active": active, "roles": roles, "created_at": created})
	}
	if rows.Err() != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	success(w, items)
}
func (h *Handler) getUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !validUUID(id) {
		fail(w, 400, "ID pengguna tidak valid.")
		return
	}
	var u userRow
	err := h.pool.QueryRow(r.Context(), `SELECT id::text,username,coalesce(email,''),full_name,is_active,created_at FROM users WHERE id=$1::uuid`, id).Scan(&u.ID, &u.Username, &u.Email, &u.Name, &u.Active, &u.Created)
	if err != nil {
		notFoundOrFail(w, err)
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT ro.name FROM user_roles ur JOIN roles ro ON ro.id=ur.role_id WHERE ur.user_id=$1::uuid ORDER BY ro.name`, id)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer rows.Close()
	u.Roles = []string{}
	for rows.Next() {
		var role string
		if rows.Scan(&role) != nil {
			fail(w, 500, "Terjadi kesalahan pada server.")
			return
		}
		u.Roles = append(u.Roles, role)
	}
	success(w, u)
}

type userRow struct {
	ID       string   `json:"id"`
	Username string   `json:"username"`
	Email    string   `json:"email"`
	Name     string   `json:"full_name"`
	Active   bool     `json:"is_active"`
	Roles    []string `json:"roles"`
	Created  any      `json:"created_at"`
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Name     string `json:"full_name"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !decode(w, r, &in) || !validUsername(in.Username) || strings.TrimSpace(in.Name) == "" || len(in.Name) > 160 || !validRole(in.Role) {
		fail(w, 400, "Data pengguna tidak valid.")
		return
	}
	if in.Email != "" && !strings.Contains(in.Email, "@") {
		fail(w, 400, "Alamat email tidak valid.")
		return
	}
	if len(in.Password) < 12 || len(in.Password) > 1024 {
		fail(w, 400, "Kata sandi harus terdiri dari minimal 12 karakter.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	if (in.Role == "super_admin" || in.Role == "admin") && !hasRole(p, "super_admin") {
		fail(w, 403, "Hanya super admin yang dapat membuat akun administrator.")
		return
	}
	hash, err := security.HashPassword(in.Password)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO users(username,email,password_hash,full_name) VALUES($1,NULLIF($2,''),$3,$4) RETURNING id::text`, strings.TrimSpace(in.Username), strings.TrimSpace(in.Email), hash, strings.TrimSpace(in.Name)).Scan(&id)
	if err != nil {
		conflictOrFail(w, err)
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO user_roles(user_id,role_id) SELECT $1::uuid,id FROM roles WHERE name=$2`, id, in.Role)
	if err != nil {
		fail(w, 500, "Peran tidak dapat diterapkan.")
		return
	}
	if err = audit(r.Context(), tx, p.ID, "user.created", "user", id, map[string]string{"role": in.Role}); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	successStatus(w, 201, map[string]string{"id": id})
}
func (h *Handler) updateUser(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(chi.URLParam(r, "id"))
	if !validUUID(id) {
		fail(w, 400, "ID pengguna tidak valid.")
		return
	}
	var in struct {
		Email  *string `json:"email"`
		Name   *string `json:"full_name"`
		Active *bool   `json:"is_active"`
	}
	if !decode(w, r, &in) || in.Email == nil && in.Name == nil && in.Active == nil {
		fail(w, 400, "Tidak ada perubahan yang valid.")
		return
	}
	if in.Email != nil && *in.Email != "" && !strings.Contains(*in.Email, "@") {
		fail(w, 400, "Alamat email tidak valid.")
		return
	}
	if in.Name != nil && (strings.TrimSpace(*in.Name) == "" || len(*in.Name) > 160) {
		fail(w, 400, "Nama lengkap tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	if p.ID == id && in.Active != nil && !*in.Active {
		fail(w, 400, "Anda tidak dapat menonaktifkan akun sendiri.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	if !canManageUser(w, r, tx, p, id) {
		return
	}
	tag, err := tx.Exec(r.Context(), `UPDATE users SET email=CASE WHEN $2 THEN NULLIF($3,'') ELSE email END,full_name=COALESCE($4,full_name),is_active=COALESCE($5,is_active),updated_at=now() WHERE id=$1::uuid`, id, in.Email != nil, value(in.Email), trimPtr(in.Name), in.Active)
	if err != nil {
		conflictOrFail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Pengguna tidak ditemukan.")
		return
	}
	if in.Active != nil && !*in.Active {
		_, err = tx.Exec(r.Context(), `UPDATE sessions SET revoked_at=now() WHERE user_id=$1::uuid AND revoked_at IS NULL`, id)
		if err != nil {
			fail(w, 500, "Terjadi kesalahan pada server.")
			return
		}
	}
	if err = audit(r.Context(), tx, p.ID, "user.updated", "user", id, nil); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	success(w, map[string]string{"status": "updated"})
}
func (h *Handler) deactivateUser(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	id := strings.ToLower(chi.URLParam(r, "id"))
	if !validUUID(id) {
		fail(w, 400, "ID pengguna tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	if p.ID == id {
		fail(w, 400, "Anda tidak dapat menonaktifkan akun sendiri.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	if !canManageUser(w, r, tx, p, id) {
		return
	}
	tag, err := tx.Exec(r.Context(), `UPDATE users SET is_active=false,updated_at=now() WHERE id=$1::uuid AND is_active`, id)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Pengguna tidak ditemukan atau sudah nonaktif.")
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE sessions SET revoked_at=now() WHERE user_id=$1::uuid AND revoked_at IS NULL`, id)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if err = audit(r.Context(), tx, p.ID, "user.deactivated", "user", id, nil); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) listClasses(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `SELECT c.id::text,c.name,c.grade_level,count(cs.student_id)::int FROM classes c LEFT JOIN class_students cs ON cs.class_id=c.id GROUP BY c.id ORDER BY c.grade_level,c.name`)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, grade string
		var count int
		if rows.Scan(&id, &name, &grade, &count) != nil {
			fail(w, 500, "Terjadi kesalahan pada server.")
			return
		}
		out = append(out, map[string]any{"id": id, "name": name, "grade_level": grade, "student_count": count})
	}
	success(w, out)
}
func (h *Handler) createClass(w http.ResponseWriter, r *http.Request) {
	var in classInput
	if !decode(w, r, &in) || !validClass(in.Name, in.Grade) {
		fail(w, 400, "Data kelas tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	var id string
	err := h.pool.QueryRow(r.Context(), `INSERT INTO classes(name,grade_level) VALUES($1,$2) RETURNING id::text`, strings.TrimSpace(in.Name), strings.TrimSpace(in.Grade)).Scan(&id)
	if err != nil {
		conflictOrFail(w, err)
		return
	}
	if auditDirect(r.Context(), h.pool, p.ID, "class.created", "class", id) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	successStatus(w, 201, map[string]string{"id": id})
}

type classInput struct {
	Name  string `json:"name"`
	Grade string `json:"grade_level"`
}

func (h *Handler) updateClass(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !validUUID(id) {
		fail(w, 400, "ID kelas tidak valid.")
		return
	}
	var in classInput
	if !decode(w, r, &in) || !validClass(in.Name, in.Grade) {
		fail(w, 400, "Data kelas tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	tag, err := h.pool.Exec(r.Context(), `UPDATE classes SET name=$2,grade_level=$3,updated_at=now() WHERE id=$1::uuid`, id, strings.TrimSpace(in.Name), strings.TrimSpace(in.Grade))
	if err != nil {
		conflictOrFail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Kelas tidak ditemukan.")
		return
	}
	if auditDirect(r.Context(), h.pool, p.ID, "class.updated", "class", id) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	success(w, map[string]string{"status": "updated"})
}
func (h *Handler) deleteClass(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !validUUID(id) {
		fail(w, 400, "ID kelas tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var count int
	if err = tx.QueryRow(r.Context(), `SELECT count(*) FROM class_students WHERE class_id=$1::uuid`, id).Scan(&count); err != nil {
		notFoundOrFail(w, err)
		return
	}
	if count > 0 {
		fail(w, 409, "Kelas masih memiliki siswa. Pindahkan siswa terlebih dahulu.")
		return
	}
	tag, err := tx.Exec(r.Context(), `DELETE FROM classes WHERE id=$1::uuid`, id)
	if err != nil {
		fail(w, 409, "Kelas masih digunakan.")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Kelas tidak ditemukan.")
		return
	}
	if err = audit(r.Context(), tx, p.ID, "class.deleted", "class", id, nil); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) enrollStudent(w http.ResponseWriter, r *http.Request) {
	id, sid := chi.URLParam(r, "id"), ""
	var in struct {
		StudentID string `json:"student_id"`
	}
	if !validUUID(id) || !decode(w, r, &in) || !validUUID(in.StudentID) {
		fail(w, 400, "Data pendaftaran tidak valid.")
		return
	}
	sid = in.StudentID
	p, _ := auth.CurrentPrincipal(r)
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	var ok bool
	err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN roles ro ON ro.id=ur.role_id WHERE u.id=$1::uuid AND u.is_active AND ro.name='student') AND EXISTS(SELECT 1 FROM classes WHERE id=$2::uuid)`, sid, id).Scan(&ok)
	if err != nil || !ok {
		fail(w, 400, "Siswa atau kelas tidak valid.")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO class_students(class_id,student_id) VALUES($1::uuid,$2::uuid) ON CONFLICT DO NOTHING`, id, sid)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if err = audit(r.Context(), tx, p.ID, "class.student_enrolled", "class", id, map[string]string{"student_id": sid}); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	successStatus(w, 201, map[string]string{"status": "enrolled"})
}
func (h *Handler) removeStudent(w http.ResponseWriter, r *http.Request) {
	id, sid := chi.URLParam(r, "id"), chi.URLParam(r, "studentID")
	if !validUUID(id) || !validUUID(sid) {
		fail(w, 400, "ID tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	tag, err := h.pool.Exec(r.Context(), `DELETE FROM class_students WHERE class_id=$1::uuid AND student_id=$2::uuid`, id, sid)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Pendaftaran tidak ditemukan.")
		return
	}
	if auditDirect(r.Context(), h.pool, p.ID, "class.student_removed", "class", id) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) listSubjects(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `SELECT id::text,name,created_at FROM subjects ORDER BY name`)
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name string
		var created any
		if rows.Scan(&id, &name, &created) != nil {
			fail(w, 500, "Terjadi kesalahan pada server.")
			return
		}
		out = append(out, map[string]any{"id": id, "name": name, "created_at": created})
	}
	success(w, out)
}
func (h *Handler) createSubject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) || !validSubject(in.Name) {
		fail(w, 400, "Nama mata pelajaran tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	var id string
	err := h.pool.QueryRow(r.Context(), `INSERT INTO subjects(name) VALUES($1) RETURNING id::text`, strings.TrimSpace(in.Name)).Scan(&id)
	if err != nil {
		conflictOrFail(w, err)
		return
	}
	if auditDirect(r.Context(), h.pool, p.ID, "subject.created", "subject", id) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	successStatus(w, 201, map[string]string{"id": id})
}
func (h *Handler) updateSubject(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !validUUID(id) {
		fail(w, 400, "ID mata pelajaran tidak valid.")
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) || !validSubject(in.Name) {
		fail(w, 400, "Nama mata pelajaran tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	tag, err := h.pool.Exec(r.Context(), `UPDATE subjects SET name=$2,updated_at=now() WHERE id=$1::uuid`, id, strings.TrimSpace(in.Name))
	if err != nil {
		conflictOrFail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Mata pelajaran tidak ditemukan.")
		return
	}
	if auditDirect(r.Context(), h.pool, p.ID, "subject.updated", "subject", id) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	success(w, map[string]string{"status": "updated"})
}
func (h *Handler) deleteSubject(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !validUUID(id) {
		fail(w, 400, "ID mata pelajaran tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	tag, err := tx.Exec(r.Context(), `DELETE FROM subjects WHERE id=$1::uuid`, id)
	if err != nil {
		fail(w, 409, "Mata pelajaran masih digunakan.")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Mata pelajaran tidak ditemukan.")
		return
	}
	if err = audit(r.Context(), tx, p.ID, "subject.deleted", "subject", id, nil); err != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(204)
}

func audit(ctx context.Context, tx pgx.Tx, actor, action, entity, id string, meta any) error {
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id,metadata) VALUES($1::uuid,$2,$3,$4::uuid,$5::jsonb)`, actor, action, entity, id, data)
	return err
}
func auditDirect(ctx context.Context, p *pgxpool.Pool, actor, action, entity, id string) error {
	_, err := p.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id) VALUES($1::uuid,$2,$3,$4::uuid)`, actor, action, entity, id)
	return err
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return false
	}
	var extra any
	return d.Decode(&extra) == io.EOF
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func validUUID(s string) bool { return uuidPattern.MatchString(s) }
func validUsername(s string) bool {
	return len(s) >= 3 && len(s) <= 80 && usernamePattern.MatchString(s)
}
func validRole(s string) bool {
	switch s {
	case "super_admin", "admin", "teacher", "supervisor", "student":
		return true
	}
	return false
}
func validClass(n, g string) bool {
	return strings.TrimSpace(n) != "" && len(n) <= 120 && strings.TrimSpace(g) != "" && len(g) <= 40
}
func validSubject(s string) bool { return strings.TrimSpace(s) != "" && len(s) <= 120 }
func hasRole(p auth.Principal, want string) bool {
	for _, r := range p.Roles {
		if r == want {
			return true
		}
	}
	return false
}
func pagination(r *http.Request) (int, int) {
	limit := 50
	offset := 0
	fmt.Sscanf(r.URL.Query().Get("limit"), "%d", &limit)
	fmt.Sscanf(r.URL.Query().Get("offset"), "%d", &offset)
	if limit < 1 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
func value(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := strings.TrimSpace(*p)
	return &s
}
func conflictOrFail(w http.ResponseWriter, err error) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		fail(w, 409, "Data sudah terdaftar.")
		return
	}
	fail(w, 500, "Terjadi kesalahan pada server.")
}
func notFoundOrFail(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Data tidak ditemukan.")
		return
	}
	fail(w, 500, "Terjadi kesalahan pada server.")
}
func fail(w http.ResponseWriter, status int, msg string) {
	write(w, status, map[string]any{"error": map[string]string{"code": "request_failed", "message": msg}})
}
func success(w http.ResponseWriter, data any) { successStatus(w, 200, data) }
func successStatus(w http.ResponseWriter, status int, data any) {
	write(w, status, map[string]any{"data": data})
}
func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
