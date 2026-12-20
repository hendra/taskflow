package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

func (s *Server) Router() http.Handler {
	loginLimiter := newRateLimiter(20, time.Minute)
	apiLimiter := newRateLimiter(300, time.Minute)
	r := chi.NewRouter()
	r.Use(chiMiddleware.RealIP)
	r.Use(chiMiddleware.Recoverer)
	r.Use(s.requestIDMiddleware)
	r.Use(s.bodyLimitMiddleware)
	r.Use(s.loggingMiddleware)
	r.Use(s.metricsMiddleware)
	r.Use(s.corsMiddleware)
	r.Use(s.securityHeadersMiddleware)

	r.Get("/healthz", s.handleHealthz)
	r.Get("/readyz", s.handleReadyz)
	if s.cfg.Observability.MetricsEnabled {
		r.Handle("/metrics", promhttp.Handler())
	}

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(s.rateLimitMiddleware(apiLimiter))
		r.Use(s.authenticateSession)
		r.Use(s.authenticateAPIKey)
		r.Use(s.csrfMiddleware)

		r.With(s.rateLimitMiddleware(loginLimiter)).Post("/auth/setup", s.handleSetup)
		r.With(s.rateLimitMiddleware(loginLimiter)).Post("/auth/login", s.handleLogin)
		r.Post("/auth/logout", s.handleLogout)
		r.With(s.requireUser).Get("/auth/me", s.handleMe)

		r.With(s.requireUser).Get("/projects", s.handleListProjects)
		r.With(s.requireUser).Post("/projects", s.handleCreateProject)

		r.Route("/projects/{projectID}", func(r chi.Router) {
			// Read access
			r.Group(func(r chi.Router) {
				r.Use(s.requireProjectAccessFromKeyOrSession("viewer"))
				r.Get("/", s.handleGetProject)
				r.Get("/analytics", s.handleAnalytics)
				r.Get("/jobs", s.handleListJobs)
				r.Get("/jobs/{jobID}", s.handleGetJob)
				r.Get("/jobs/{jobID}/attempts", s.handleListJobAttempts)
				r.Get("/queues", s.handleListQueues)
				r.Get("/workers", s.handleListWorkers)
				r.Get("/workflows", s.handleListWorkflows)
				r.Get("/workflow-runs", s.handleListWorkflowRuns)
				r.Get("/workflow-runs/{runID}", s.handleGetWorkflowRun)
				r.Get("/workflow-runs/{runID}/steps", s.handleListWorkflowSteps)
				r.Get("/schedules", s.handleListSchedules)
				r.Get("/schedules/{scheduleID}/occurrences", s.handleListScheduleOccurrences)
				r.Get("/dead-letter", s.handleListDeadLetters)
				r.Get("/audit-logs", s.handleListAuditLogs)
				r.Get("/events", s.handleEventsSSE)
			})
			// Operator access
			r.Group(func(r chi.Router) {
				r.Use(s.requireProjectAccessFromKeyOrSession("operator"))
				r.Post("/jobs", s.handleCreateJob)
				r.Post("/jobs/batch", s.handleCreateJobsBatch)
				r.Post("/jobs/{jobID}/retry", s.handleRetryJob)
				r.Post("/jobs/{jobID}/cancel", s.handleCancelJob)
				r.Post("/queues", s.handleCreateQueue)
				r.Post("/queues/{queueID}/pause", s.handlePauseQueue)
				r.Post("/queues/{queueID}/resume", s.handleResumeQueue)
				r.Post("/workflows", s.handleCreateWorkflow)
				r.Post("/workflows/{workflowID}/run", s.handleRunWorkflow)
				r.Post("/workflow-runs/{runID}/cancel", s.handleCancelWorkflowRun)
				r.Post("/schedules", s.handleCreateSchedule)
				r.Patch("/schedules/{scheduleID}", s.handlePatchSchedule)
				r.Delete("/schedules/{scheduleID}", s.handleDeleteSchedule)
				r.Post("/dead-letter/{deadLetterID}/replay", s.handleReplayDeadLetter)
			})
			// Admin access
			r.Group(func(r chi.Router) {
				r.Use(s.requireProjectAccessFromKeyOrSession("admin"))
				r.Get("/api-keys", s.handleListAPIKeys)
				r.Post("/api-keys", s.handleCreateAPIKey)
				r.Post("/api-keys/{keyID}/revoke", s.handleRevokeAPIKey)
				r.Get("/worker-credentials", s.handleListWorkerCredentials)
				r.Post("/worker-credentials", s.handleCreateWorkerCredential)
				r.Post("/worker-credentials/{credID}/revoke", s.handleRevokeWorkerCredential)
				r.Get("/members", s.handleListMembers)
				r.Post("/members", s.handleAddMember)
			})
		})

		// Worker-authenticated endpoints
		r.Route("/worker", func(r chi.Router) {
			r.Use(s.authenticateWorkerCredential)
			r.Post("/register", s.handleWorkerRegister)
			r.Post("/heartbeat", s.handleWorkerHeartbeat)
			r.Post("/jobs/claim", s.handleWorkerClaim)
			r.Post("/jobs/{jobID}/heartbeat", s.handleWorkerJobHeartbeat)
			r.Post("/jobs/{jobID}/complete", s.handleWorkerJobComplete)
			r.Post("/jobs/{jobID}/fail", s.handleWorkerJobFail)
		})
	})

	// Dashboard static files (SPA fallback)
	if s.cfg.Dashboard.Enabled {
		fs := http.FileServer(http.Dir(s.cfg.Dashboard.Dir))
		r.Handle("/assets/*", fs)
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			// serve index.html for SPA routes
			http.ServeFile(w, r, s.cfg.Dashboard.Dir+"/index.html")
		})
	}

	return otelhttp.NewHandler(r, "taskflow.http")
}

func (s *Server) requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid := r.Header.Get("X-Request-ID")
		if rid == "" {
			rid = time.Now().UTC().Format("20060102150405.000000000")
		}
		w.Header().Set("X-Request-ID", rid)
		next.ServeHTTP(w, r.WithContext(withRequestID(r.Context(), rid)))
	})
}

func withRequestID(ctx context.Context, rid string) context.Context {
	return context.WithValue(ctx, ctxRequestIDKey, rid)
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := chiMiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		s.logger.Info("http_request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", ww.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", requestIDFromCtx(r.Context()),
			"remote", r.RemoteAddr,
		)
	})
}

func (s *Server) metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.metrics == nil {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		ww := chiMiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		route := r.URL.Path
		status := http.StatusText(ww.Status())
		s.metrics.APILatency.WithLabelValues(r.Method, route, status).Observe(time.Since(start).Seconds())
		if ww.Status() >= 400 {
			s.metrics.APIErrors.WithLabelValues(r.Method, route, status).Inc()
		}
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range s.cfg.Auth.CORSAllowedOrigins {
		allowed[o] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID, X-CSRF-Token")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		// CSP relaxed enough for dashboard assets
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'")
		next.ServeHTTP(w, r)
	})
}
