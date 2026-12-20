package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/config"
	"github.com/hendra/taskflow/internal/security"
	"github.com/hendra/taskflow/internal/store"
)

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "taskflow", "version": config.Version})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "error": "database unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}

type setupRequest struct {
	Email       string `json:"email"`
	Name        string `json:"name"`
	Password    string `json:"password"`
	ProjectName string `json:"project_name"`
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Auth.AllowSetup {
		writeErr(w, r, http.StatusForbidden, "setup_disabled", "setup is disabled")
		return
	}
	count, err := s.store.CountUsers(r.Context())
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not check setup state")
		return
	}
	if count > 0 {
		writeErr(w, r, http.StatusConflict, "setup_already_complete", "setup already completed")
		return
	}

	var req setupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Name = strings.TrimSpace(req.Name)
	if req.Email == "" || req.Name == "" || len(req.Password) < 8 {
		writeErr(w, r, 400, "bad_request", "email, name and password (min 8 chars) are required")
		return
	}
	if req.ProjectName == "" {
		req.ProjectName = "Default Project"
	}
	pwHash, err := security.HashPassword(req.Password)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not hash password")
		return
	}
	user, err := s.store.CreateUser(r.Context(), req.Email, req.Name, pwHash)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	proj, err := s.store.CreateProject(r.Context(), req.ProjectName, slugify(req.ProjectName), "Default project", &user.ID)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	_ = s.store.AddProjectMember(r.Context(), proj.ID, user.ID, "owner")
	_, _ = s.store.EnsureDefaultQueue(r.Context(), proj.ID)
	s.audit(r, "setup.completed", "user", user.ID.String(), map[string]any{"project_id": proj.ID})
	// auto-login
	s.issueSession(w, r, user)
	writeJSON(w, http.StatusCreated, map[string]any{"user": sanitizeUser(user), "project": proj})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	user, err := s.store.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		writeErr(w, r, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}
	ok, err := security.VerifyPassword(req.Password, user.PasswordHash)
	if err != nil || !ok || !user.IsActive {
		writeErr(w, r, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}
	s.issueSession(w, r, user)
	s.audit(r, "auth.login", "user", user.ID.String(), nil)
	writeJSON(w, http.StatusOK, map[string]any{"user": sanitizeUser(user)})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(s.cfg.Auth.SessionCookieName)
	if err == nil && c.Value != "" {
		_ = s.store.DeleteSessionByTokenHash(r.Context(), security.HashToken(c.Value))
	}
	secure := strings.HasPrefix(s.cfg.PublicURL, "https://")
	http.SetCookie(w, &http.Cookie{Name: s.cfg.Auth.SessionCookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure}) // #nosec G124 -- Secure derived from configured public URL (true in HTTPS deployments)
	http.SetCookie(w, &http.Cookie{Name: "taskflow_csrf", Value: "", Path: "/", MaxAge: -1, HttpOnly: false, SameSite: http.SameSiteLaxMode, Secure: secure})             // #nosec G124 -- CSRF double-submit cookie must be readable by JS; Secure derived from configured public URL
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"user": sanitizeUser(u)})
}

func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, user *store.User) {
	token, err := security.RandomToken(32)
	if err != nil {
		return
	}
	csrf, _ := security.RandomToken(16)
	expires := time.Now().UTC().Add(s.cfg.Auth.SessionTTL)
	_, _ = s.store.CreateSession(r.Context(), user.ID, security.HashToken(token), csrf, expires, r.RemoteAddr, r.UserAgent())
	secure := strings.HasPrefix(s.cfg.PublicURL, "https://")
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure derived from configured public URL (true in HTTPS deployments)
		Name:     s.cfg.Auth.SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		Expires:  expires,
	})
	// also expose CSRF token in a non-httpOnly cookie for SPA
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- CSRF double-submit cookie must be readable by JS; Secure derived from configured public URL
		Name:     "taskflow_csrf",
		Value:    csrf,
		Path:     "/",
		HttpOnly: false,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		Expires:  expires,
	})
}

func sanitizeUser(u *store.User) map[string]any {
	if u == nil {
		return nil
	}
	return map[string]any{"id": u.ID, "email": u.Email, "name": u.Name, "is_active": u.IsActive, "created_at": u.CreatedAt}
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "project"
	}
	return out
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	projects, err := s.store.ListProjectsForUser(r.Context(), u.ID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list projects")
		return
	}
	writeJSON(w, 200, map[string]any{"data": projects})
}

type createProjectRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	var req createProjectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeErr(w, r, 400, "bad_request", "name is required")
		return
	}
	p, err := s.store.CreateProject(r.Context(), req.Name, slugify(req.Name)+"-"+uuid.New().String()[:8], req.Description, &u.ID)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	_ = s.store.AddProjectMember(r.Context(), p.ID, u.ID, "owner")
	_, _ = s.store.EnsureDefaultQueue(r.Context(), p.ID)
	s.audit(r, "project.created", "project", p.ID.String(), map[string]any{"name": p.Name})
	writeJSON(w, http.StatusCreated, map[string]any{"data": p})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	p, err := s.store.GetProject(r.Context(), projectID)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	writeJSON(w, 200, map[string]any{"data": p})
}

func (s *Server) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	a, err := s.store.GetAnalytics(r.Context(), projectID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not load analytics")
		return
	}
	writeJSON(w, 200, map[string]any{"data": a})
}
