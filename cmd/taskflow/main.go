package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/api"
	"github.com/hendra/taskflow/internal/config"
	"github.com/hendra/taskflow/internal/database"
	"github.com/hendra/taskflow/internal/jobs"
	"github.com/hendra/taskflow/internal/observability"
	"github.com/hendra/taskflow/internal/scheduler"
	"github.com/hendra/taskflow/internal/store"
	"github.com/hendra/taskflow/internal/worker"
	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{Use: "taskflow", Short: "TaskFlow - distributed job queue and workflow orchestration engine"}
	root.AddCommand(versionCmd(), serveCmd(), migrateCmd(), workerCmd(), schedulerCmd(), doctorCmd(), configCmd(), initCmd(), jobCmd(), queueCmd(), workflowCmd(), scheduleCmd())
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func versionCmd() *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{Use: "version", Short: "Print version", RunE: func(cmd *cobra.Command, args []string) error {
		if jsonOut {
			return json.NewEncoder(os.Stdout).Encode(map[string]string{"version": config.Version, "commit": config.Commit, "date": config.Date})
		}
		fmt.Printf("taskflow %s (commit=%s date=%s)\n", config.Version, config.Commit, config.Date)
		return nil
	}}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "JSON output")
	return cmd
}

func loadConfig() (config.Config, error) { return config.Load() }

func newLogger(cfg config.Config) *slog.Logger {
	return observability.NewLogger(cfg.LogLevel, cfg.LogFormat)
}

func serveCmd() *cobra.Command {
	return &cobra.Command{Use: "serve", Short: "Run API server", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		logger := newLogger(cfg)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		db, err := database.Connect(ctx, cfg.Database.URL, cfg.Database.MaxConns, cfg.Database.MinConns)
		if err != nil {
			return err
		}
		defer db.Close()
		if err := db.Migrate(ctx, logger); err != nil {
			return err
		}
		st := store.New(db.Pool)
		metrics := observability.NewMetrics(nil)
		srv := api.New(cfg, st, logger, metrics)
		httpSrv := &http.Server{Addr: cfg.HTTPAddr, Handler: srv.Router(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second}
		go func() {
			<-ctx.Done()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = httpSrv.Shutdown(shutdownCtx)
		}()
		logger.Info("taskflow server starting", "addr", cfg.HTTPAddr, "version", config.Version)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	}}
}

func migrateCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "migrate", Short: "Database migrations"}
	cmd.AddCommand(&cobra.Command{Use: "up", Short: "Apply migrations", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		logger := newLogger(cfg)
		ctx := context.Background()
		db, err := database.Connect(ctx, cfg.Database.URL, cfg.Database.MaxConns, cfg.Database.MinConns)
		if err != nil {
			return err
		}
		defer db.Close()
		if err := db.Migrate(ctx, logger); err != nil {
			return err
		}
		fmt.Println("migrations applied")
		return nil
	}})
	cmd.AddCommand(&cobra.Command{Use: "status", Short: "Show migration status", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		ctx := context.Background()
		db, err := database.Connect(ctx, cfg.Database.URL, cfg.Database.MaxConns, cfg.Database.MinConns)
		if err != nil {
			return err
		}
		defer db.Close()
		versions, err := db.MigrationStatus(ctx)
		if err != nil {
			return err
		}
		for _, v := range versions {
			fmt.Println(v)
		}
		if len(versions) == 0 {
			fmt.Println("no migrations applied")
		}
		return nil
	}})
	return cmd
}

func schedulerCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "scheduler", Short: "Scheduler commands"}
	cmd.AddCommand(&cobra.Command{Use: "start", Short: "Start scheduler", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		logger := newLogger(cfg)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		db, err := database.Connect(ctx, cfg.Database.URL, cfg.Database.MaxConns, cfg.Database.MinConns)
		if err != nil {
			return err
		}
		defer db.Close()
		if err := db.Migrate(ctx, logger); err != nil {
			return err
		}
		st := store.New(db.Pool)
		svc := scheduler.New(st, logger, cfg.Scheduler.PollInterval)
		return svc.Run(ctx)
	}})
	return cmd
}

func workerCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "worker", Short: "Worker commands"}
	start := &cobra.Command{Use: "start", Short: "Start local worker (in-process, uses DB directly)", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		logger := newLogger(cfg)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		db, err := database.Connect(ctx, cfg.Database.URL, cfg.Database.MaxConns, cfg.Database.MinConns)
		if err != nil {
			return err
		}
		defer db.Close()
		if err := db.Migrate(ctx, logger); err != nil {
			return err
		}
		st := store.New(db.Pool)
		projectIDStr, _ := cmd.Flags().GetString("project-id")
		projectID, err := uuid.Parse(projectIDStr)
		if err != nil {
			return fmt.Errorf("valid --project-id is required for local worker")
		}
		queues, _ := cmd.Flags().GetStringSlice("queues")
		if len(queues) == 0 {
			queues = cfg.Worker.Queues
		}
		concurrency, _ := cmd.Flags().GetInt("concurrency")
		if concurrency <= 0 {
			concurrency = cfg.Worker.Concurrency
		}
		// register worker record
		wk, err := st.RegisterWorker(ctx, projectID, cfg.Worker.Name, hostname(), config.Version, queues, []string{"builtin"}, concurrency, json.RawMessage(`{"mode":"local"}`), nil)
		if err != nil {
			return err
		}
		r := worker.NewRunner(st, logger, projectID, wk.ID, queues, concurrency, cfg.Worker.PollInterval, cfg.Worker.LeaseDuration, cfg.Worker.HeartbeatInterval)
		registerBuiltinHandlers(r, logger)
		// heartbeat loop
		go func() {
			t := time.NewTicker(cfg.Worker.HeartbeatInterval)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					_ = st.MarkWorkerOffline(context.Background(), projectID, wk.ID)
					return
				case <-t.C:
					_, _ = st.HeartbeatWorker(ctx, projectID, wk.ID)
				}
			}
		}()
		logger.Info("worker started", "worker_id", wk.ID, "project_id", projectID, "queues", queues)
		return r.Run(ctx)
	}}
	start.Flags().String("project-id", "", "Project ID (required for local worker)")
	start.Flags().StringSlice("queues", nil, "Queues to consume")
	start.Flags().Int("concurrency", 0, "Concurrency")
	cmd.AddCommand(start)
	return cmd
}

func registerBuiltinHandlers(r *worker.Runner, logger *slog.Logger) {
	r.Register("echo", func(ctx context.Context, job jobs.Job) (json.RawMessage, error) {
		return job.Payload, nil
	})
	r.Register("sleep", func(ctx context.Context, job jobs.Job) (json.RawMessage, error) {
		var p struct {
			Ms int `json:"ms"`
		}
		_ = json.Unmarshal(job.Payload, &p)
		if p.Ms <= 0 {
			p.Ms = 1000
		}
		select {
		case <-time.After(time.Duration(p.Ms) * time.Millisecond):
			return json.RawMessage(`{"slept_ms":` + fmt.Sprint(p.Ms) + `}`), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	r.Register("fail", func(ctx context.Context, job jobs.Job) (json.RawMessage, error) {
		return nil, fmt.Errorf("intentional failure")
	})
	r.Register("email.send", func(ctx context.Context, job jobs.Job) (json.RawMessage, error) {
		logger.Info("simulated email send", "job_id", job.ID)
		return json.RawMessage(`{"status":"sent","provider":"simulated"}`), nil
	})
	r.Register("report.generate", func(ctx context.Context, job jobs.Job) (json.RawMessage, error) {
		return json.RawMessage(`{"status":"generated","url":"file:///tmp/report.pdf"}`), nil
	})
	r.Register("image.resize", func(ctx context.Context, job jobs.Job) (json.RawMessage, error) {
		return json.RawMessage(`{"status":"resized","width":800,"height":600}`), nil
	})
	r.Register("data.import", func(ctx context.Context, job jobs.Job) (json.RawMessage, error) {
		return json.RawMessage(`{"status":"imported","rows":100}`), nil
	})
	r.Register("webhook.deliver", func(ctx context.Context, job jobs.Job) (json.RawMessage, error) {
		return json.RawMessage(`{"status":"delivered","code":200}`), nil
	})
}

func doctorCmd() *cobra.Command {
	return &cobra.Command{Use: "doctor", Short: "Check local dependencies", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		db, err := database.Connect(ctx, cfg.Database.URL, cfg.Database.MaxConns, cfg.Database.MinConns)
		if err != nil {
			fmt.Println("postgres: ERROR -", err)
			return err
		}
		db.Close()
		fmt.Println("postgres: OK")
		fmt.Println("config: OK")
		return nil
	}}
}

func configCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "config", Short: "Configuration commands"}
	cmd.AddCommand(&cobra.Command{Use: "validate", Short: "Validate config", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		fmt.Println("config valid")
		fmt.Println("http_addr=" + cfg.HTTPAddr)
		return nil
	}})
	return cmd
}

func initCmd() *cobra.Command {
	return &cobra.Command{Use: "init", Short: "Create local .env from example if missing", RunE: func(cmd *cobra.Command, args []string) error {
		if _, err := os.Stat(".env"); err == nil {
			fmt.Println(".env already exists")
			return nil
		}
		b, err := os.ReadFile(".env.example")
		if err != nil {
			return err
		}
		if err := os.WriteFile(".env", b, 0600); err != nil {
			return err
		}
		fmt.Println("created .env from .env.example")
		return nil
	}}
}

func jobCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "job", Short: "Job commands (use API via curl in this minimal CLI)"}
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List jobs (placeholder - use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: GET /api/v1/projects/{projectID}/jobs")
	}})
	cmd.AddCommand(&cobra.Command{Use: "inspect", Short: "Inspect job (placeholder - use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: GET /api/v1/projects/{projectID}/jobs/{id}")
	}})
	cmd.AddCommand(&cobra.Command{Use: "submit", Short: "Submit job (placeholder - use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: POST /api/v1/projects/{projectID}/jobs")
	}})
	cmd.AddCommand(&cobra.Command{Use: "retry", Short: "Retry job (placeholder - use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: POST /api/v1/projects/{projectID}/jobs/{id}/retry")
	}})
	cmd.AddCommand(&cobra.Command{Use: "cancel", Short: "Cancel job (placeholder - use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: POST /api/v1/projects/{projectID}/jobs/{id}/cancel")
	}})
	return cmd
}

func queueCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "queue", Short: "Queue commands"}
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List queues (use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: GET /api/v1/projects/{projectID}/queues")
	}})
	cmd.AddCommand(&cobra.Command{Use: "pause", Short: "Pause queue (use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: POST /api/v1/projects/{projectID}/queues/{id}/pause")
	}})
	cmd.AddCommand(&cobra.Command{Use: "resume", Short: "Resume queue (use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: POST /api/v1/projects/{projectID}/queues/{id}/resume")
	}})
	return cmd
}

func workflowCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "workflow", Short: "Workflow commands"}
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List workflows (use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: GET /api/v1/projects/{projectID}/workflows")
	}})
	cmd.AddCommand(&cobra.Command{Use: "run", Short: "Run workflow (use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: POST /api/v1/projects/{projectID}/workflows/{id}/run")
	}})
	return cmd
}

func scheduleCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "schedule", Short: "Schedule commands"}
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List schedules (use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: GET /api/v1/projects/{projectID}/schedules")
	}})
	cmd.AddCommand(&cobra.Command{Use: "create", Short: "Create schedule (use API)", Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Use the API: POST /api/v1/projects/{projectID}/schedules")
	}})
	return cmd
}

func hostname() string {
	h, _ := os.Hostname()
	if h == "" {
		return "worker"
	}
	return h
}
