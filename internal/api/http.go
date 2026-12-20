package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/config"
	"github.com/hendra/taskflow/internal/observability"
	"github.com/hendra/taskflow/internal/security"
	"github.com/hendra/taskflow/internal/store"
)

type Server struct {
	cfg     config.Config
	store   *store.Store
	logger  *slog.Logger
	metrics *observability.Metrics
}

func New(cfg config.Config, st *store.Store, logger *slog.Logger, metrics *observability.Metrics) *Server {
	return &Server{cfg: cfg, store: st, logger: logger, metrics: metrics}
}

type ctxKey string

const (
	ctxUserKey       ctxKey = "user"
	ctxProjectKey    ctxKey = "project_id"
	ctxRoleKey       ctxKey = "role"
	ctxRequestIDKey  ctxKey = "request_id"
	ctxWorkerCredKey ctxKey = "worker_cred"
)

type APIError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	RequestID string `json:"request_id,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	var e APIError
	e.Error.Code = code
	e.Error.Message = msg
	e.RequestID = requestIDFromCtx(r.Context())
	writeJSON(w, status, e)
}

func requestIDFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(ctxRequestIDKey).(string)
	return v
}

func userFromCtx(ctx context.Context) *store.User {
	v, _ := ctx.Value(ctxUserKey).(*store.User)
	return v
}

func projectIDFromCtx(ctx context.Context) (uuid.UUID, bool) {
	v, ok := ctx.Value(ctxProjectKey).(uuid.UUID)
	return v, ok
}

func roleFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(ctxRoleKey).(string)
	return v
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func parseUUIDParam(r *http.Request, name string) (uuid.UUID, error) {
	return uuid.Parse(chi.URLParam(r, name))
}

func parseIntDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func (s *Server) audit(r *http.Request, action, resourceType, resourceID string, meta map[string]any) {
	projectID, _ := projectIDFromCtx(r.Context())
	var pid *uuid.UUID
	if projectID != uuid.Nil {
		pid = &projectID
	}
	actorType := "anonymous"
	actorID := ""
	if u := userFromCtx(r.Context()); u != nil {
		actorType = "user"
		actorID = u.ID.String()
	}
	if wc, _ := r.Context().Value(ctxWorkerCredKey).(*store.WorkerCredential); wc != nil {
		actorType = "worker"
		actorID = wc.ID.String()
	}
	b, _ := json.Marshal(meta)
	_ = s.store.InsertAuditLog(r.Context(), store.AuditLog{ProjectID: pid, ActorType: actorType, ActorID: actorID, Action: action, ResourceType: resourceType, ResourceID: resourceID, Metadata: b})
}

func mapStoreErr(err error) (int, string, string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound, "not_found", "resource not found"
	case errors.Is(err, store.ErrConflict):
		return http.StatusConflict, "conflict", "resource conflict"
	case errors.Is(err, store.ErrForbidden):
		return http.StatusForbidden, "forbidden", "forbidden"
	case errors.Is(err, store.ErrUnauthorized):
		return http.StatusUnauthorized, "unauthorized", "unauthorized"
	case errors.Is(err, store.ErrInvalidState):
		return http.StatusConflict, "invalid_state", err.Error()
	case errors.Is(err, store.ErrLeaseConflict):
		return http.StatusConflict, "lease_conflict", "worker lease is not valid for this job"
	default:
		return http.StatusInternalServerError, "internal_error", "internal server error"
	}
}

func (s *Server) authenticateSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(s.cfg.Auth.SessionCookieName)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		sess, err := s.store.GetSessionByTokenHash(r.Context(), security.HashToken(c.Value))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		user, err := s.store.GetUserByID(r.Context(), sess.UserID)
		if err != nil || !user.IsActive {
			next.ServeHTTP(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if userFromCtx(r.Context()) == nil {
			writeErr(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireProjectRole(minRole string) func(http.Handler) http.Handler {
	rank := map[string]int{"viewer": 1, "operator": 2, "admin": 3, "owner": 4}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := userFromCtx(r.Context())
			if u == nil {
				writeErr(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
				return
			}
			projectID, err := parseUUIDParam(r, "projectID")
			if err != nil {
				writeErr(w, r, http.StatusBadRequest, "bad_request", "invalid project id")
				return
			}
			role, err := s.store.GetProjectMemberRole(r.Context(), projectID, u.ID)
			if err != nil {
				writeErr(w, r, http.StatusForbidden, "forbidden", "no access to project")
				return
			}
			if rank[role] < rank[minRole] {
				writeErr(w, r, http.StatusForbidden, "forbidden", "insufficient role")
				return
			}
			ctx := context.WithValue(r.Context(), ctxProjectKey, projectID)
			ctx = context.WithValue(ctx, ctxRoleKey, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// API key auth for API clients (Bearer token). Also supports project role checks.
func (s *Server) authenticateAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if !strings.HasPrefix(h, "Bearer tfk_") {
			next.ServeHTTP(w, r)
			return
		}
		token := strings.TrimPrefix(h, "Bearer ")
		key, err := s.store.GetAPIKeyByHash(r.Context(), security.HashToken(token))
		if err != nil || key.RevokedAt != nil || (key.ExpiresAt != nil && key.ExpiresAt.Before(time.Now().UTC())) {
			writeErr(w, r, http.StatusUnauthorized, "unauthorized", "invalid api key")
			return
		}
		// inject a synthetic "user" context? Better use project/role context directly.
		ctx := context.WithValue(r.Context(), ctxProjectKey, key.ProjectID)
		ctx = context.WithValue(ctx, ctxRoleKey, key.Role)
		// also mark as api key actor via a pseudo-user nil; audit handles it
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requireProjectAccessFromKeyOrSession(minRole string) func(http.Handler) http.Handler {
	rank := map[string]int{"viewer": 1, "operator": 2, "admin": 3, "owner": 4, "worker": 2}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			projectID, err := parseUUIDParam(r, "projectID")
			if err != nil {
				writeErr(w, r, http.StatusBadRequest, "bad_request", "invalid project id")
				return
			}
			// API key path
			if role, ok := r.Context().Value(ctxRoleKey).(string); ok {
				pid, _ := projectIDFromCtx(r.Context())
				if pid != projectID {
					writeErr(w, r, http.StatusForbidden, "forbidden", "api key not scoped to project")
					return
				}
				if rank[role] < rank[minRole] {
					writeErr(w, r, http.StatusForbidden, "forbidden", "insufficient role")
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			// session path
			u := userFromCtx(r.Context())
			if u == nil {
				writeErr(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
				return
			}
			role, err := s.store.GetProjectMemberRole(r.Context(), projectID, u.ID)
			if err != nil {
				writeErr(w, r, http.StatusForbidden, "forbidden", "no access to project")
				return
			}
			if rank[role] < rank[minRole] {
				writeErr(w, r, http.StatusForbidden, "forbidden", "insufficient role")
				return
			}
			ctx := context.WithValue(r.Context(), ctxProjectKey, projectID)
			ctx = context.WithValue(ctx, ctxRoleKey, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (s *Server) authenticateWorkerCredential(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if !strings.HasPrefix(h, "Bearer tfw_") {
			writeErr(w, r, http.StatusUnauthorized, "unauthorized", "worker credential required")
			return
		}
		token := strings.TrimPrefix(h, "Bearer ")
		cred, err := s.store.GetWorkerCredentialByHash(r.Context(), security.HashToken(token))
		if err != nil || cred.RevokedAt != nil {
			writeErr(w, r, http.StatusUnauthorized, "unauthorized", "invalid worker credential")
			return
		}
		ctx := context.WithValue(r.Context(), ctxWorkerCredKey, cred)
		ctx = context.WithValue(ctx, ctxProjectKey, cred.ProjectID)
		ctx = context.WithValue(ctx, ctxRoleKey, "worker")
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
