package admin

import (
	"errors"
	"net/http"
	"strings"

	"cbt-platform/apps/api/internal/modules/auth"
	"cbt-platform/apps/api/internal/platform/security"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func canManageUser(w http.ResponseWriter, r *http.Request, tx pgx.Tx, actor auth.Principal, target string) bool {
	var privileged bool
	err := tx.QueryRow(r.Context(), `SELECT EXISTS (
    SELECT 1 FROM user_roles ur JOIN roles ro ON ro.id=ur.role_id
    WHERE ur.user_id=u.id AND ro.name IN ('admin','super_admin')
) FROM users u WHERE u.id=$1::uuid FOR UPDATE OF u`, target).Scan(&privileged)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		fail(w, 404, "Pengguna tidak ditemukan.")
	case err != nil:
		fail(w, 500, "Data pengguna tidak dapat diperiksa.")
	case privileged && !hasRole(actor, "super_admin") && actor.ID != target:
		fail(w, 403, "Akun administrator hanya dapat dikelola oleh super admin.")
	default:
		return true
	}
	return false
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(chi.URLParam(r, "id"))
	var input struct {
		Password string `json:"password"`
	}
	if !validUUID(id) || !decode(w, r, &input) || len(input.Password) < 12 || len(input.Password) > 1024 {
		fail(w, 400, "ID atau kata sandi tidak valid.")
		return
	}
	p, _ := auth.CurrentPrincipal(r)
	if p.ID == id {
		fail(w, 400, "Gunakan administrator lain untuk mengatur ulang kata sandi akun Anda.")
		return
	}
	hash, err := security.HashPassword(input.Password)
	if err != nil {
		fail(w, 500, "Kata sandi tidak dapat diperbarui.")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Kata sandi tidak dapat diperbarui.")
		return
	}
	defer tx.Rollback(r.Context())
	if !canManageUser(w, r, tx, p, id) {
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE users SET password_hash=$2,updated_at=now() WHERE id=$1::uuid`, id, hash)
	if err == nil {
		_, err = tx.Exec(r.Context(), `UPDATE sessions SET revoked_at=now() WHERE user_id=$1::uuid AND revoked_at IS NULL`, id)
	}
	if err == nil {
		err = audit(r.Context(), tx, p.ID, "user.password_reset", "user", id, nil)
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 500, "Kata sandi tidak dapat diperbarui.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
