package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Session struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	TokenHash string    `json:"-"`
	CSRFToken string    `json:"csrf_token"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type Project struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Slug        string     `json:"slug"`
	Description string     `json:"description"`
	CreatedBy   *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type ProjectMember struct {
	ProjectID uuid.UUID `json:"project_id"`
	UserID    uuid.UUID `json:"user_id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type APIKey struct {
	ID         uuid.UUID  `json:"id"`
	ProjectID  uuid.UUID  `json:"project_id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	KeyHash    string     `json:"-"`
	Role       string     `json:"role"`
	Scopes     []string   `json:"scopes"`
	CreatedBy  *uuid.UUID `json:"created_by,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type WorkerCredential struct {
	ID         uuid.UUID  `json:"id"`
	ProjectID  uuid.UUID  `json:"project_id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	KeyHash    string     `json:"-"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

type AuditLog struct {
	ID           uuid.UUID       `json:"id"`
	ProjectID    *uuid.UUID      `json:"project_id,omitempty"`
	ActorType    string          `json:"actor_type"`
	ActorID      string          `json:"actor_id"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	Metadata     json.RawMessage `json:"metadata"`
	CreatedAt    time.Time       `json:"created_at"`
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateUser(ctx context.Context, email, name, passwordHash string) (*User, error) {
	u := &User{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO users (email, name, password_hash) VALUES ($1,$2,$3)
		RETURNING id,email,name,password_hash,is_active,created_at,updated_at`, email, name, passwordHash).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return u, nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	u := &User{}
	err := s.Pool.QueryRow(ctx, `SELECT id,email,name,password_hash,is_active,created_at,updated_at FROM users WHERE email=$1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *Store) GetUserByID(ctx context.Context, id uuid.UUID) (*User, error) {
	u := &User{}
	err := s.Pool.QueryRow(ctx, `SELECT id,email,name,password_hash,is_active,created_at,updated_at FROM users WHERE id=$1`, id).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *Store) CreateSession(ctx context.Context, userID uuid.UUID, tokenHash, csrfToken string, expiresAt time.Time, ip, ua string) (*Session, error) {
	sess := &Session{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO sessions (user_id, token_hash, csrf_token, expires_at, ip_address, user_agent)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id,user_id,token_hash,csrf_token,expires_at,created_at`,
		userID, tokenHash, csrfToken, expiresAt, ip, ua).
		Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &sess.CSRFToken, &sess.ExpiresAt, &sess.CreatedAt)
	return sess, err
}

func (s *Store) GetSessionByTokenHash(ctx context.Context, tokenHash string) (*Session, error) {
	sess := &Session{}
	err := s.Pool.QueryRow(ctx, `SELECT id,user_id,token_hash,csrf_token,expires_at,created_at FROM sessions WHERE token_hash=$1 AND expires_at > now()`, tokenHash).
		Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &sess.CSRFToken, &sess.ExpiresAt, &sess.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_, _ = s.Pool.Exec(ctx, `UPDATE sessions SET last_seen_at=now() WHERE id=$1`, sess.ID)
	return sess, nil
}

func (s *Store) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, tokenHash)
	return err
}

func (s *Store) CreateProject(ctx context.Context, name, slug, description string, createdBy *uuid.UUID) (*Project, error) {
	p := &Project{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO projects (name, slug, description, created_by) VALUES ($1,$2,$3,$4)
		RETURNING id,name,slug,description,created_by,created_at,updated_at`, name, slug, description, createdBy).
		Scan(&p.ID, &p.Name, &p.Slug, &p.Description, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt)
	if isUniqueViolation(err) {
		return nil, ErrConflict
	}
	return p, err
}

func (s *Store) ListProjectsForUser(ctx context.Context, userID uuid.UUID) ([]Project, error) {
	rows, err := s.Pool.Query(ctx, `SELECT p.id,p.name,p.slug,p.description,p.created_by,p.created_at,p.updated_at
		FROM projects p JOIN project_members m ON m.project_id=p.id WHERE m.user_id=$1 ORDER BY p.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Slug, &p.Description, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetProject(ctx context.Context, projectID uuid.UUID) (*Project, error) {
	p := &Project{}
	err := s.Pool.QueryRow(ctx, `SELECT id,name,slug,description,created_by,created_at,updated_at FROM projects WHERE id=$1`, projectID).
		Scan(&p.ID, &p.Name, &p.Slug, &p.Description, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (s *Store) AddProjectMember(ctx context.Context, projectID, userID uuid.UUID, role string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO project_members (project_id,user_id,role) VALUES ($1,$2,$3)
		ON CONFLICT (project_id,user_id) DO UPDATE SET role=EXCLUDED.role`, projectID, userID, role)
	return err
}

func (s *Store) GetProjectMemberRole(ctx context.Context, projectID, userID uuid.UUID) (string, error) {
	var role string
	err := s.Pool.QueryRow(ctx, `SELECT role FROM project_members WHERE project_id=$1 AND user_id=$2`, projectID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return role, err
}

func (s *Store) ListProjectMembers(ctx context.Context, projectID uuid.UUID) ([]ProjectMember, error) {
	rows, err := s.Pool.Query(ctx, `SELECT project_id,user_id,role,created_at FROM project_members WHERE project_id=$1 ORDER BY created_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectMember
	for rows.Next() {
		var m ProjectMember
		if err := rows.Scan(&m.ProjectID, &m.UserID, &m.Role, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) CreateAPIKey(ctx context.Context, projectID uuid.UUID, name, prefix, hash, role string, scopes []string, createdBy *uuid.UUID, expiresAt *time.Time) (*APIKey, error) {
	k := &APIKey{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO api_keys (project_id,name,key_prefix,key_hash,role,scopes,created_by,expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id,project_id,name,key_prefix,key_hash,role,scopes,created_by,expires_at,revoked_at,last_used_at,created_at`,
		projectID, name, prefix, hash, role, scopes, createdBy, expiresAt).
		Scan(&k.ID, &k.ProjectID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.Role, &k.Scopes, &k.CreatedBy, &k.ExpiresAt, &k.RevokedAt, &k.LastUsedAt, &k.CreatedAt)
	return k, err
}

func (s *Store) GetAPIKeyByHash(ctx context.Context, hash string) (*APIKey, error) {
	k := &APIKey{}
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,key_prefix,key_hash,role,scopes,created_by,expires_at,revoked_at,last_used_at,created_at
		FROM api_keys WHERE key_hash=$1`, hash).
		Scan(&k.ID, &k.ProjectID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.Role, &k.Scopes, &k.CreatedBy, &k.ExpiresAt, &k.RevokedAt, &k.LastUsedAt, &k.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_, _ = s.Pool.Exec(ctx, `UPDATE api_keys SET last_used_at=now() WHERE id=$1`, k.ID)
	return k, nil
}

func (s *Store) ListAPIKeys(ctx context.Context, projectID uuid.UUID) ([]APIKey, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,key_prefix,key_hash,role,scopes,created_by,expires_at,revoked_at,last_used_at,created_at
		FROM api_keys WHERE project_id=$1 ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.ProjectID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.Role, &k.Scopes, &k.CreatedBy, &k.ExpiresAt, &k.RevokedAt, &k.LastUsedAt, &k.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) RevokeAPIKey(ctx context.Context, projectID, keyID uuid.UUID) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE api_keys SET revoked_at=now() WHERE id=$1 AND project_id=$2 AND revoked_at IS NULL`, keyID, projectID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CreateWorkerCredential(ctx context.Context, projectID uuid.UUID, name, prefix, hash string) (*WorkerCredential, error) {
	c := &WorkerCredential{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO worker_credentials (project_id,name,key_prefix,key_hash)
		VALUES ($1,$2,$3,$4) RETURNING id,project_id,name,key_prefix,key_hash,revoked_at,created_at,last_used_at`,
		projectID, name, prefix, hash).Scan(&c.ID, &c.ProjectID, &c.Name, &c.KeyPrefix, &c.KeyHash, &c.RevokedAt, &c.CreatedAt, &c.LastUsedAt)
	return c, err
}

func (s *Store) GetWorkerCredentialByHash(ctx context.Context, hash string) (*WorkerCredential, error) {
	c := &WorkerCredential{}
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,key_prefix,key_hash,revoked_at,created_at,last_used_at FROM worker_credentials WHERE key_hash=$1`, hash).
		Scan(&c.ID, &c.ProjectID, &c.Name, &c.KeyPrefix, &c.KeyHash, &c.RevokedAt, &c.CreatedAt, &c.LastUsedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_, _ = s.Pool.Exec(ctx, `UPDATE worker_credentials SET last_used_at=now() WHERE id=$1`, c.ID)
	return c, nil
}

func (s *Store) ListWorkerCredentials(ctx context.Context, projectID uuid.UUID) ([]WorkerCredential, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,key_prefix,key_hash,revoked_at,created_at,last_used_at FROM worker_credentials WHERE project_id=$1 ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkerCredential
	for rows.Next() {
		var c WorkerCredential
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Name, &c.KeyPrefix, &c.KeyHash, &c.RevokedAt, &c.CreatedAt, &c.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) RevokeWorkerCredential(ctx context.Context, projectID, credID uuid.UUID) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE worker_credentials SET revoked_at=now() WHERE id=$1 AND project_id=$2 AND revoked_at IS NULL`, credID, projectID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) InsertAuditLog(ctx context.Context, log AuditLog) error {
	if log.Metadata == nil {
		log.Metadata = json.RawMessage(`{}`)
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO audit_logs (project_id,actor_type,actor_id,action,resource_type,resource_id,metadata)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, log.ProjectID, log.ActorType, log.ActorID, log.Action, log.ResourceType, log.ResourceID, log.Metadata)
	return err
}

func (s *Store) ListAuditLogs(ctx context.Context, projectID uuid.UUID, limit int) ([]AuditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,actor_type,actor_id,action,resource_type,resource_id,metadata,created_at
		FROM audit_logs WHERE project_id=$1 ORDER BY created_at DESC LIMIT $2`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditLog
	for rows.Next() {
		var a AuditLog
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.ActorType, &a.ActorID, &a.Action, &a.ResourceType, &a.ResourceID, &a.Metadata, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
