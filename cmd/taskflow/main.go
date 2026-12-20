package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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
		tracing, err := observability.SetupTracing(ctx, cfg.Observability.ServiceName, cfg.Observability.OTLPEndpoint, cfg.Observability.OTELEnabled, logger)
		if err != nil {
			return err
		}
		defer func() { _ = tracing.Shutdown(context.Background()) }()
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
		logger.Info("taskflow server starting", "addr", cfg.HTTPAddr, "version", config.Version, "otel_enabled", cfg.Observability.OTELEnabled)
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
		tracing, err := observability.SetupTracing(ctx, cfg.Observability.ServiceName+"-scheduler", cfg.Observability.OTLPEndpoint, cfg.Observability.OTELEnabled, logger)
		if err != nil {
			return err
		}
		defer func() { _ = tracing.Shutdown(context.Background()) }()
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
		tracing, err := observability.SetupTracing(ctx, cfg.Observability.ServiceName+"-worker", cfg.Observability.OTLPEndpoint, cfg.Observability.OTELEnabled, logger)
		if err != nil {
			return err
		}
		defer func() { _ = tracing.Shutdown(context.Background()) }()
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
		const envPath = ".env"
		if err := os.WriteFile(envPath, b, 0600); err != nil { // #nosec G703 -- hardcoded local path, no user-controlled input
			return err
		}
		fmt.Println("created .env from .env.example")
		return nil
	}}
}

func apiBase(cmd *cobra.Command) (string, string, string, bool, error) {
	server, _ := cmd.Flags().GetString("server")
	if server == "" {
		server = os.Getenv("TASKFLOW_API_URL")
	}
	if server == "" {
		server = "http://localhost:8080"
	}
	key, _ := cmd.Flags().GetString("api-key")
	if key == "" {
		key = os.Getenv("TASKFLOW_API_KEY")
	}
	project, _ := cmd.Flags().GetString("project")
	if project == "" {
		project = os.Getenv("TASKFLOW_PROJECT_ID")
	}
	jsonOut, _ := cmd.Flags().GetBool("json")
	if project == "" {
		return "", "", "", false, fmt.Errorf("--project or TASKFLOW_PROJECT_ID is required")
	}
	return server, key, project, jsonOut, nil
}

func apiRequest(method, url, key string, body any) (map[string]any, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var out map[string]any
	if len(b) > 0 {
		_ = json.Unmarshal(b, &out)
	}
	if res.StatusCode >= 300 {
		if out != nil {
			if e, ok := out["error"].(map[string]any); ok {
				return nil, fmt.Errorf("%v", e["message"])
			}
		}
		return nil, fmt.Errorf("http %d: %s", res.StatusCode, string(b))
	}
	if out == nil {
		out = map[string]any{"raw": string(b)}
	}
	return out, nil
}

func printResult(out map[string]any, jsonOut bool) error {
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
	return nil
}

func addAPIFlags(cmd *cobra.Command) {
	cmd.Flags().String("server", "", "TaskFlow API URL (or TASKFLOW_API_URL)")
	cmd.Flags().String("api-key", "", "API key (or TASKFLOW_API_KEY)")
	cmd.Flags().String("project", "", "Project ID (or TASKFLOW_PROJECT_ID)")
	cmd.Flags().Bool("json", false, "JSON output")
}

func jobCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "job", Short: "Job commands"}
	list := &cobra.Command{Use: "list", Short: "List jobs", RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("GET", server+"/api/v1/projects/"+project+"/jobs", key, nil)
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(list)
	cmd.AddCommand(list)

	inspect := &cobra.Command{Use: "inspect <job-id>", Short: "Inspect a job", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("GET", server+"/api/v1/projects/"+project+"/jobs/"+args[0], key, nil)
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(inspect)
	cmd.AddCommand(inspect)

	submit := &cobra.Command{Use: "submit", Short: "Submit a job", RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		typ, _ := cmd.Flags().GetString("type")
		queue, _ := cmd.Flags().GetString("queue")
		payload, _ := cmd.Flags().GetString("payload")
		if typ == "" {
			return fmt.Errorf("--type is required")
		}
		body := map[string]any{"type": typ, "queue": queue, "payload": json.RawMessage(payload)}
		out, err := apiRequest("POST", server+"/api/v1/projects/"+project+"/jobs", key, body)
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(submit)
	submit.Flags().String("type", "", "Job type")
	submit.Flags().String("queue", "default", "Queue name")
	submit.Flags().String("payload", "{}", "JSON payload")
	cmd.AddCommand(submit)

	retry := &cobra.Command{Use: "retry <job-id>", Short: "Retry a job", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("POST", server+"/api/v1/projects/"+project+"/jobs/"+args[0]+"/retry", key, map[string]any{})
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(retry)
	cmd.AddCommand(retry)

	cancel := &cobra.Command{Use: "cancel <job-id>", Short: "Cancel a job", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("POST", server+"/api/v1/projects/"+project+"/jobs/"+args[0]+"/cancel", key, map[string]any{})
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(cancel)
	cmd.AddCommand(cancel)
	return cmd
}

func queueCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "queue", Short: "Queue commands"}
	list := &cobra.Command{Use: "list", Short: "List queues", RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("GET", server+"/api/v1/projects/"+project+"/queues", key, nil)
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(list)
	cmd.AddCommand(list)
	pause := &cobra.Command{Use: "pause <queue-id>", Short: "Pause queue", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("POST", server+"/api/v1/projects/"+project+"/queues/"+args[0]+"/pause", key, map[string]any{})
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(pause)
	cmd.AddCommand(pause)
	resume := &cobra.Command{Use: "resume <queue-id>", Short: "Resume queue", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("POST", server+"/api/v1/projects/"+project+"/queues/"+args[0]+"/resume", key, map[string]any{})
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(resume)
	cmd.AddCommand(resume)
	return cmd
}

func workflowCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "workflow", Short: "Workflow commands"}
	list := &cobra.Command{Use: "list", Short: "List workflows", RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("GET", server+"/api/v1/projects/"+project+"/workflows", key, nil)
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(list)
	cmd.AddCommand(list)
	run := &cobra.Command{Use: "run <workflow-id>", Short: "Run workflow", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("POST", server+"/api/v1/projects/"+project+"/workflows/"+args[0]+"/run", key, map[string]any{"input": map[string]any{}})
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(run)
	cmd.AddCommand(run)
	return cmd
}

func scheduleCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "schedule", Short: "Schedule commands"}
	list := &cobra.Command{Use: "list", Short: "List schedules", RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		out, err := apiRequest("GET", server+"/api/v1/projects/"+project+"/schedules", key, nil)
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(list)
	cmd.AddCommand(list)
	create := &cobra.Command{Use: "create", Short: "Create schedule", RunE: func(cmd *cobra.Command, args []string) error {
		server, key, project, jsonOut, err := apiBase(cmd)
		if err != nil {
			return err
		}
		name, _ := cmd.Flags().GetString("name")
		typ, _ := cmd.Flags().GetString("type")
		cron, _ := cmd.Flags().GetString("cron")
		tz, _ := cmd.Flags().GetString("timezone")
		queue, _ := cmd.Flags().GetString("queue")
		payload, _ := cmd.Flags().GetString("payload")
		if name == "" || typ == "" || cron == "" {
			return fmt.Errorf("--name, --type, --cron are required")
		}
		body := map[string]any{"name": name, "job_type": typ, "cron_expr": cron, "timezone": tz, "queue_name": queue, "payload": json.RawMessage(payload)}
		out, err := apiRequest("POST", server+"/api/v1/projects/"+project+"/schedules", key, body)
		if err != nil {
			return err
		}
		return printResult(out, jsonOut)
	}}
	addAPIFlags(create)
	create.Flags().String("name", "", "Name")
	create.Flags().String("type", "", "Job type")
	create.Flags().String("cron", "", "Cron expr")
	create.Flags().String("timezone", "UTC", "Timezone")
	create.Flags().String("queue", "default", "Queue")
	create.Flags().String("payload", "{}", "JSON payload")
	cmd.AddCommand(create)
	return cmd
}

func hostname() string {
	h, _ := os.Hostname()
	if h == "" {
		return "worker"
	}
	return h
}
