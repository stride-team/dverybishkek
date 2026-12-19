package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type AdminUser struct {
	ID    int64
	Email string
}

func normEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func (s *Store) CreateAdmin(ctx context.Context, email, hash string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO admin_users (email, password_hash) VALUES ($1,$2)`, normEmail(email), hash)
	return MapErr(err)
}

func (s *Store) SetAdminPassword(ctx context.Context, email, hash string) error {
	ct, err := s.Pool.Exec(ctx, `UPDATE admin_users SET password_hash=$2, is_active=true, updated_at=now() WHERE email=$1`, normEmail(email), hash)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	// drop sessions of that user
	_, err = s.Pool.Exec(ctx, `DELETE FROM admin_sessions WHERE user_id=(SELECT id FROM admin_users WHERE email=$1)`, normEmail(email))
	return err
}

func (s *Store) AdminByEmail(ctx context.Context, email string) (*AdminUser, string, error) {
	var u AdminUser
	var hash string
	var active bool
	err := s.Pool.QueryRow(ctx, `SELECT id, email, password_hash, is_active FROM admin_users WHERE email=$1`, normEmail(email)).Scan(&u.ID, &u.Email, &hash, &active)
	if err == pgx.ErrNoRows || (err == nil && !active) {
		return nil, "", ErrNotFound
	}
	return &u, hash, err
}

func tokenHash(tok string) []byte {
	h := sha256.Sum256([]byte(tok))
	return h[:]
}

func randToken(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

const SessionTTL = 12 * time.Hour

// CreateSession returns the raw cookie token and the CSRF token. Only the hash of the token is stored.
func (s *Store) CreateSession(ctx context.Context, userID int64) (token, csrf string, exp time.Time, err error) {
	token, csrf = randToken(32), randToken(24)
	exp = time.Now().Add(SessionTTL)
	_, err = s.Pool.Exec(ctx, `INSERT INTO admin_sessions (user_id, token_hash, csrf, expires_at) VALUES ($1,$2,$3,$4)`, userID, tokenHash(token), csrf, exp)
	if err == nil {
		_, _ = s.Pool.Exec(ctx, `DELETE FROM admin_sessions WHERE expires_at < now()`)
		_, _ = s.Pool.Exec(ctx, `UPDATE admin_users SET last_login=now() WHERE id=$1`, userID)
	}
	return
}

func (s *Store) SessionByToken(ctx context.Context, token string) (*AdminUser, string, error) {
	var u AdminUser
	var csrf string
	err := s.Pool.QueryRow(ctx, `SELECT u.id, u.email, ss.csrf FROM admin_sessions ss JOIN admin_users u ON u.id=ss.user_id
 WHERE ss.token_hash=$1 AND ss.expires_at > now() AND u.is_active`, tokenHash(token)).Scan(&u.ID, &u.Email, &csrf)
	if err == pgx.ErrNoRows {
		return nil, "", ErrNotFound
	}
	return &u, csrf, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM admin_sessions WHERE token_hash=$1`, tokenHash(token))
	return err
}

func (s *Store) Audit(ctx context.Context, email, action, entity, entityID string) {
	_, _ = s.Pool.Exec(ctx, `INSERT INTO audit_log (user_email, action, entity, entity_id) VALUES ($1,$2,$3,$4)`, email, action, entity, entityID)
}

type AuditRow struct {
	Email, Action, Entity, EntityID string
	At                              time.Time
}

func (s *Store) RecentAudit(ctx context.Context, n int) ([]AuditRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT user_email, action, entity, entity_id, created_at FROM audit_log ORDER BY id DESC LIMIT $1`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditRow
	for rows.Next() {
		var a AuditRow
		if err := rows.Scan(&a.Email, &a.Action, &a.Entity, &a.EntityID, &a.At); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type EventTotal struct {
	Type  string
	Total int64
}

func (s *Store) EventTotals(ctx context.Context, days int) ([]EventTotal, error) {
	rows, err := s.Pool.Query(ctx, `SELECT type, sum(count) FROM events WHERE day > current_date - $1::int GROUP BY type ORDER BY type`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EventTotal
	for rows.Next() {
		var e EventTotal
		if err := rows.Scan(&e.Type, &e.Total); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
