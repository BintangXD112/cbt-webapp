package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"net/netip"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) consumeLogin(ctx context.Context, scope, key, window string, limit int) (bool, error) {
	digest := sha256.Sum256([]byte(key))
	var attempts int
	err := h.pool.QueryRow(ctx, `INSERT INTO login_rate_limits(scope,key_hash,expires_at,attempts)
VALUES ($1,$2,statement_timestamp()+($3::text)::interval,1)
ON CONFLICT(scope,key_hash) DO UPDATE SET
    attempts=CASE WHEN login_rate_limits.expires_at<=statement_timestamp() THEN 1 ELSE login_rate_limits.attempts+1 END,
    expires_at=CASE WHEN login_rate_limits.expires_at<=statement_timestamp() THEN EXCLUDED.expires_at ELSE login_rate_limits.expires_at END
WHERE login_rate_limits.expires_at<=statement_timestamp() OR login_rate_limits.attempts<$4
RETURNING attempts`, scope, digest[:], window, limit).Scan(&attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (h *Handler) clientNetwork(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if h.cfg.Vercel {
		if ip, err := netip.ParseAddr(r.Header.Get("X-Vercel-Forwarded-For")); err == nil {
			host = ip.String()
		}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if ip.Is6() {
			return netip.PrefixFrom(ip.WithZone(""), 64).Masked().String()
		}
		return ip.String()
	}
	return "unknown"
}
