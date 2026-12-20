package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/prometheus/client_golang/prometheus"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/api"
	"github.com/hendra/taskflow/internal/config"
	"github.com/hendra/taskflow/internal/observability"
	"github.com/hendra/taskflow/internal/security"
	"github.com/hendra/taskflow/internal/store"
)

func testServer(t *testing.T) (*store.Store, context.Context, *api.Server, uuid.UUID, uuid.UUID, string) {
	t.Helper()
	st, ctx, pid := testStore(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	cfg.Auth.AllowSetup = false
	logger := observability.NewLogger("error", "text")
	reg := prometheus.NewRegistry()
	srv := api.New(cfg, st, logger, observability.NewMetrics(reg))
	// create admin user
	ph, err := security.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	email := fmt.Sprintf("admin-%s@example.com", uuid.New().String()[:8])
	u, err := st.CreateUser(ctx, email, "Admin", ph)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	// session
	token := "session-" + uuid.New().String()
	sess, err := st.CreateSession(ctx, u.ID, security.HashToken(token), "csrf-token", time.Now().Add(time.Hour), "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	_ = sess
	// add member owner
	if err := st.AddProjectMember(ctx, pid, u.ID, "owner"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	// second project
	p2, err := st.CreateProject(ctx, "other", "other-"+uuid.New().String()[:8], "", nil)
	if err != nil {
		t.Fatalf("create p2: %v", err)
	}
	_, _ = st.EnsureDefaultQueue(ctx, p2.ID)
	return st, ctx, srv, pid, p2.ID, token
}

func doReq(srv *api.Server, method, path, token string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rr := httptest.NewRecorder()
	srv.Router().ServeHTTP(rr, req)
	return rr
}

func sessionCookieReq(srv *api.Server, method, path, cookie, csrf string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "taskflow_session", Value: cookie})
	}
	if csrf != "" {
		req.AddCookie(&http.Cookie{Name: "taskflow_csrf", Value: csrf})
		req.Header.Set("X-CSRF-Token", csrf)
	}
	rr := httptest.NewRecorder()
	srv.Router().ServeHTTP(rr, req)
	return rr
}

func TestNegativeAuthz_UnauthenticatedAndWrongProject(t *testing.T) {
	st, ctx, srv, pid, other, _ := testServer(t)
	_ = st
	_ = ctx

	// no auth
	rr := doReq(srv, http.MethodGet, "/api/v1/projects/"+pid.String()+"/jobs", "", nil)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rr.Code, rr.Body.String())
	}

	// create API key for other project
	raw, prefix, hash, err := security.NewAPIKey()
	if err != nil {
		t.Fatalf("new apikey: %v", err)
	}
	_, err = st.CreateAPIKey(ctx, other, "test", prefix, hash, "operator", []string{"*"}, nil, nil)
	if err != nil {
		t.Fatalf("create api key other: %v (%T)", err, err)
	}

	// key from other project cannot access pid
	rr = doReq(srv, http.MethodGet, "/api/v1/projects/"+pid.String()+"/jobs", raw, nil)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 wrong-project, got %d: %s", rr.Code, rr.Body.String())
	}

	// viewer key cannot mutate
	rawViewer, prefixV, hashV, err := security.NewAPIKey()
	if err != nil {
		t.Fatalf("new viewer key: %v", err)
	}
	_, err = st.CreateAPIKey(ctx, pid, "viewer", prefixV, hashV, "viewer", []string{"*"}, nil, nil)
	if err != nil {
		t.Fatalf("create viewer key: %v (%T)", err, err)
	}
	rr = doReq(srv, http.MethodPost, "/api/v1/projects/"+pid.String()+"/jobs", rawViewer, map[string]any{
		"type": "echo", "payload": map[string]any{},
	})
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 viewer-mutate, got %d: %s", rr.Code, rr.Body.String())
	}

	// operator key can submit
	rawOp, prefixO, hashO, err := security.NewAPIKey()
	if err != nil {
		t.Fatalf("new op key: %v", err)
	}
	_, err = st.CreateAPIKey(ctx, pid, "op", prefixO, hashO, "operator", []string{"*"}, nil, nil)
	if err != nil {
		t.Fatalf("create op key: %v (%T)", err, err)
	}
	rr = doReq(srv, http.MethodPost, "/api/v1/projects/"+pid.String()+"/jobs", rawOp, map[string]any{
		"type": "echo", "queue": "default", "payload": map[string]any{"ok": true}, "max_attempts": 1, "timeout_seconds": 30,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 operator submit, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestNegativeAuthz_SessionCSRF(t *testing.T) {
	_, _, srv, pid, _, sessionToken := testServer(t)
	// session without CSRF should fail mutating request
	rr := sessionCookieReq(srv, http.MethodPost, "/api/v1/projects/"+pid.String()+"/jobs", sessionToken, "", map[string]any{
		"type": "echo", "queue": "default", "payload": map[string]any{}, "max_attempts": 1, "timeout_seconds": 30,
	})
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 csrf, got %d: %s", rr.Code, rr.Body.String())
	}
	// with CSRF passes authz layer
	rr = sessionCookieReq(srv, http.MethodPost, "/api/v1/projects/"+pid.String()+"/jobs", sessionToken, "csrf-token", map[string]any{
		"type": "echo", "queue": "default", "payload": map[string]any{}, "max_attempts": 1, "timeout_seconds": 30,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 with valid session+csrf, got %d: %s", rr.Code, rr.Body.String())
	}
}
