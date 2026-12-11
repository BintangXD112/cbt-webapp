package admin

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"cbt-platform/apps/api/internal/modules/auth"
	"cbt-platform/apps/api/internal/platform/csvinput"
	"cbt-platform/apps/api/internal/platform/security"
	"github.com/jackc/pgx/v5"
)

var studentColumns = []string{"username", "full_name", "email", "password"}

func (h *Handler) importStudents(w http.ResponseWriter, r *http.Request) {
	source, status, err := csvinput.Read(w, r, studentColumns, 25)
	if err != nil {
		fail(w, status, err.Error())
		return
	}
	type student struct {
		line                                  int
		username, email, name, password, hash string
	}
	students := make([]student, 0, len(source))
	problems := make([]csvinput.RowError, 0)
	usernames, emails := map[string]bool{}, map[string]bool{}
	for _, row := range source {
		f := row.Fields
		input := student{line: row.Line, username: strings.TrimSpace(f[0]), name: strings.TrimSpace(f[1]), email: strings.TrimSpace(f[2]), password: f[3]}
		key := strings.ToLower(input.username)
		var message string
		switch {
		case !validUsername(input.username), input.name == "", len(input.name) > 160:
			message = "Nama pengguna atau nama lengkap tidak valid."
		case !validImportEmail(input.email):
			message = "Alamat email tidak valid."
		case len(input.password) < 12 || len(input.password) > 1024:
			message = "Kata sandi harus berukuran 12 hingga 1024 byte."
		case usernames[key] || (input.email != "" && emails[input.email]):
			message = "Nama pengguna atau email duplikat dalam CSV."
		default:
			var exists bool
			err := h.pool.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM users WHERE lower(username)=lower($1) OR email=NULLIF($2,''))`, input.username, input.email).Scan(&exists)
			if err != nil {
				fail(w, 500, "Data pengguna tidak dapat diperiksa.")
				return
			}
			if exists {
				message = "Nama pengguna atau email sudah digunakan."
			}
		}
		usernames[key] = true
		emails[input.email] = true
		if message != "" {
			problems = append(problems, csvinput.RowError{Line: row.Line, Message: message})
		}
		students = append(students, input)
	}
	if len(problems) > 0 {
		write(w, 422, map[string]any{"errors": problems})
		return
	}
	if r.URL.Query().Get("dry_run") == "true" {
		success(w, map[string]int{"validated": len(students)})
		return
	}
	for i := range students {
		if r.Context().Err() != nil {
			return
		}
		students[i].hash, err = security.HashPassword(students[i].password)
		if err != nil {
			fail(w, 500, "Kata sandi tidak dapat diamankan.")
			return
		}
		students[i].password = ""
	}

	p, _ := auth.CurrentPrincipal(r)
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Siswa tidak dapat diimpor.")
		return
	}
	defer tx.Rollback(r.Context())
	for _, s := range students {
		var id string
		err = tx.QueryRow(r.Context(), `INSERT INTO users(username,email,password_hash,full_name)
VALUES($1,NULLIF($2,''),$3,$4) ON CONFLICT DO NOTHING RETURNING id::text`, s.username, s.email, s.hash, s.name).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			write(w, 409, map[string]any{"errors": []csvinput.RowError{{Line: s.line, Message: "Nama pengguna atau email sudah digunakan."}}})
			return
		}
		if err == nil {
			_, err = tx.Exec(r.Context(), `INSERT INTO user_roles(user_id,role_id) SELECT $1::uuid,id FROM roles WHERE name='student'`, id)
		}
		if err == nil {
			err = audit(r.Context(), tx, p.ID, "user.imported", "user", id, nil)
		}
		if err != nil {
			fail(w, 500, "Siswa tidak dapat diimpor.")
			return
		}
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Siswa tidak dapat diimpor.")
		return
	}
	successStatus(w, 201, map[string]int{"imported": len(students)})
}

func validImportEmail(email string) bool {
	if email == "" {
		return true
	}
	address, err := mail.ParseAddress(email)
	return err == nil && len(email) <= 254 && address.Address == email
}
