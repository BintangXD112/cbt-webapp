package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cbt-platform/apps/api/internal/config"
	"cbt-platform/apps/api/internal/platform/security"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type contextKey string

const userKey contextKey = "authenticated-user"
const csrfKey contextKey = "authenticated-csrf-hash"

var dummyPasswordHash = func() string {
	h, err := security.HashPassword("invalid-dummy-credential")
	if err != nil {
		panic("initialize authentication verifier")
	}
	return h
}()

type Principal struct {
	ID       string   `json:"id"`
	Username string   `json:"username"`
	FullName string   `json:"full_name"`
	Roles    []string `json:"roles"`
}

func CurrentPrincipal(r *http.Request) (Principal, bool) {
	p, ok := r.Context().Value(userKey).(Principal)
	return p, ok
}

type Handler struct {
	pool            *pgxpool.Pool
	cfg             config.Config
	passwordWorkers chan struct{}
}

func New(pool *pgxpool.Pool, cfg config.Config) *Handler {
	return &Handler{pool: pool, cfg: cfg, passwordWorkers: make(chan struct{}, 4)}
}

func (h *Handler) Register(r chi.Router) {
	r.Post("/auth/login", h.login)
	r.Group(func(r chi.Router) { r.Use(h.RequireSession); r.Get("/auth/me", h.me); r.Post("/auth/logout", h.logout) })
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Gunakan application/json.")
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var trailing any
	if err := decoder.Decode(&in); err != nil || decoder.Decode(&trailing) != io.EOF ||
		strings.TrimSpace(in.Username) == "" || len(in.Username) > 128 || len(in.Password) < 1 || len(in.Password) > 1024 {
		writeError(w, http.StatusBadRequest, "invalid_request", "Data masuk tidak valid.")
		return
	}
	username := strings.ToLower(strings.TrimSpace(in.Username))
	if !h.checkLoginLimit(w, r, "network", h.clientNetwork(r), "1 minute", 600, 60) ||
		!h.checkLoginLimit(w, r, "account", username, "15 minutes", 8, 900) {
		return
	}
	var p Principal
	var passwordHash string
	err = h.pool.QueryRow(r.Context(), `SELECT u.id::text,u.username,u.full_name,u.password_hash FROM users u WHERE lower(u.username)=lower($1) AND u.is_active`, username).Scan(&p.ID, &p.Username, &p.FullName, &passwordHash)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
		return
	}
	if !found {
		passwordHash = dummyPasswordHash
	}
	select {
	case h.passwordWorkers <- struct{}{}:
	case <-r.Context().Done():
		return
	}
	passwordOK := security.VerifyPassword(passwordHash, in.Password)
	<-h.passwordWorkers
	if !found || !passwordOK {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Nama pengguna atau kata sandi salah.")
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT r.name FROM user_roles ur JOIN roles r ON r.id=ur.role_id WHERE ur.user_id=$1::uuid ORDER BY r.name`, p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan pada server.")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
			return
		}
		p.Roles = append(p.Roles, role)
	}
	if rows.Err() != nil || len(p.Roles) == 0 {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Nama pengguna atau kata sandi salah.")
		return
	}
	token, err := randomToken()
	if err != nil {
		writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
		return
	}
	csrf, err := randomToken()
	if err != nil {
		writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
		return
	}
	expires := time.Now().UTC().Add(h.cfg.SessionTTL)
	tokenHash := sha256.Sum256([]byte(token))
	csrfHash := sha256.Sum256([]byte(csrf))
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
		return
	}
	defer tx.Rollback(r.Context())
	// Serialize with deactivation and password resets so a stale login cannot
	// insert a session after the administrator has revoked existing sessions.
	var verifiedID string
	err = tx.QueryRow(r.Context(), `SELECT id::text FROM users WHERE id=$1::uuid AND password_hash=$2 AND is_active FOR SHARE`, p.ID, passwordHash).Scan(&verifiedID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Nama pengguna atau kata sandi salah.")
		return
	}
	if err != nil {
		writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
		return
	}
	var sessionID string
	err = tx.QueryRow(r.Context(), `INSERT INTO sessions(user_id,token_hash,csrf_hash,expires_at) VALUES($1::uuid,$2,$3,$4) RETURNING id::text`, p.ID, tokenHash[:], csrfHash[:], expires).Scan(&sessionID)
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id,metadata) VALUES($1::uuid,'auth.login','session',$2::uuid,jsonb_build_object('session_id',$3::text))`, p.ID, sessionID, sessionID)
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
		return
	}
	h.setCookie(w, "cbt_session", token, expires)
	h.setCSRFTokenCookie(w, csrf, expires)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"user": p, "csrf_token": csrf, "expires_at": expires}})
}

func (h *Handler) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("cbt_session")
		if err != nil || cookie.Value == "" {
			writeError(w, 401, "unauthorized", "Silakan masuk kembali.")
			return
		}
		digest := sha256.Sum256([]byte(cookie.Value))
		var p Principal
		var csrfHash []byte
		var expires time.Time
		err = h.pool.QueryRow(r.Context(), `SELECT u.id::text,u.username,u.full_name,s.csrf_hash,s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now() AND u.is_active`, digest[:]).Scan(&p.ID, &p.Username, &p.FullName, &csrfHash, &expires)
		if errors.Is(err, pgx.ErrNoRows) {
			h.clearCookie(w)
			writeError(w, 401, "unauthorized", "Silakan masuk kembali.")
			return
		}
		if err != nil {
			writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
			return
		}
		rows, err := h.pool.Query(r.Context(), `SELECT r.name FROM user_roles ur JOIN roles r ON r.id=ur.role_id WHERE ur.user_id=$1::uuid`, p.ID)
		if err != nil {
			writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
			return
		}
		for rows.Next() {
			var role string
			if rows.Scan(&role) != nil {
				rows.Close()
				writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
				return
			}
			p.Roles = append(p.Roles, role)
		}
		rows.Close()
		if rows.Err() != nil {
			writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
			return
		}
		if len(p.Roles) == 0 {
			writeError(w, 401, "unauthorized", "Silakan masuk kembali.")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			provided := r.Header.Get("X-CSRF-Token")
			check := sha256.Sum256([]byte(provided))
			if provided == "" || len(csrfHash) != len(check) || subtle.ConstantTimeCompare(csrfHash, check[:]) != 1 {
				writeError(w, 403, "csrf_failed", "Permintaan tidak dapat diverifikasi.")
				return
			}
		}
		ctx := context.WithValue(r.Context(), userKey, p)
		ctx = context.WithValue(ctx, csrfKey, csrfHash)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func RequireRoles(allowed ...string) func(http.Handler) http.Handler {
	permitted := make(map[string]struct{}, len(allowed))
	for _, role := range allowed {
		permitted[role] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := r.Context().Value(userKey).(Principal)
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthorized", "Silakan masuk kembali.")
				return
			}
			for _, role := range p.Roles {
				if _, ok := permitted[role]; ok {
					next.ServeHTTP(w, r)
					return
				}
			}
			writeError(w, http.StatusForbidden, "forbidden", "Anda tidak memiliki akses untuk tindakan ini.")
		})
	}
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, _ := r.Context().Value(userKey).(Principal)
	csrf, _ := r.Cookie("cbt_csrf")
	stored, _ := r.Context().Value(csrfKey).([]byte)
	var digest [sha256.Size]byte
	if csrf != nil {
		digest = sha256.Sum256([]byte(csrf.Value))
	}
	if csrf == nil || len(stored) != sha256.Size || subtle.ConstantTimeCompare(stored, digest[:]) != 1 {
		writeError(w, 403, "csrf_failed", "Sesi tidak dapat diverifikasi.")
		return
	}
	writeJSON(w, 200, map[string]any{"data": map[string]any{"user": p, "csrf_token": csrf.Value}})
}
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Cookie("cbt_session")
	if c != nil {
		d := sha256.Sum256([]byte(c.Value))
		p, _ := CurrentPrincipal(r)
		tx, err := h.pool.Begin(r.Context())
		if err != nil {
			writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
			return
		}
		defer tx.Rollback(r.Context())
		_, err = tx.Exec(r.Context(), `UPDATE sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL`, d[:])
		if err == nil {
			_, err = tx.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,entity_type) VALUES($1::uuid,'auth.logout','session')`, p.ID)
		}
		if err != nil || tx.Commit(r.Context()) != nil {
			writeError(w, 500, "internal_error", "Terjadi kesalahan pada server.")
			return
		}
	}
	h.clearCookie(w)
	writeJSON(w, 200, map[string]string{"status": "ok"})
}
func (h *Handler) setCookie(w http.ResponseWriter, name, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Expires: expires, MaxAge: int(time.Until(expires).Seconds()), HttpOnly: true, Secure: h.cfg.Environment == "production", SameSite: http.SameSiteLaxMode})
}
func (h *Handler) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "cbt_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: h.cfg.Environment == "production", SameSite: http.SameSiteLaxMode})
	http.SetCookie(w, &http.Cookie{Name: "cbt_csrf", Value: "", Path: "/", MaxAge: -1, Secure: h.cfg.Environment == "production", SameSite: http.SameSiteLaxMode})
}

func (h *Handler) setCSRFTokenCookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: "cbt_csrf", Value: value, Path: "/", Expires: expires, MaxAge: int(time.Until(expires).Seconds()), Secure: h.cfg.Environment == "production", SameSite: http.SameSiteLaxMode})
}
func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func (h *Handler) checkLoginLimit(w http.ResponseWriter, r *http.Request, scope, key, window string, limit, retrySeconds int) bool {
	allowed, err := h.consumeLogin(r.Context(), scope, key, window, limit)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "login_unavailable", "Layanan masuk sementara tidak tersedia.")
		return false
	}
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(retrySeconds))
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "Terlalu banyak percobaan masuk. Coba lagi beberapa menit.")
	}
	return allowed
}
