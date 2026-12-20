package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

var (
	Version = "0.1.0-rc.1"
	Commit  = "dev"
	Date    = "unknown"
)

type Config struct {
	Env           string
	HTTPAddr      string
	PublicURL     string
	LogLevel      string
	LogFormat     string
	Dashboard     DashboardConfig
	Database      DatabaseConfig
	Redis         RedisConfig
	Auth          AuthConfig
	Worker        WorkerConfig
	Scheduler     SchedulerConfig
	Limits        LimitsConfig
	Observability ObservabilityConfig
}

type DashboardConfig struct {
	Enabled bool
	Dir     string
}

type DatabaseConfig struct {
	URL      string
	MaxConns int32
	MinConns int32
}

type RedisConfig struct {
	Enabled bool
	URL     string
}

type AuthConfig struct {
	SessionSecret      string
	SessionCookieName  string
	SessionTTL         time.Duration
	AllowSetup         bool
	CORSAllowedOrigins []string
}

type WorkerConfig struct {
	Name              string
	Queues            []string
	Concurrency       int
	PollInterval      time.Duration
	LeaseDuration     time.Duration
	HeartbeatInterval time.Duration
}

type SchedulerConfig struct {
	PollInterval  time.Duration
	LeaseDuration time.Duration
}

type LimitsConfig struct {
	MaxRequestBodyBytes int64
	MaxJobPayloadBytes  int
	DefaultJobTimeout   time.Duration
	DefaultMaxAttempts  int
}

type ObservabilityConfig struct {
	MetricsEnabled bool
	OTELEnabled    bool
	OTLPEndpoint   string
	ServiceName    string
}

func Load() (Config, error) {
	cfg := Config{
		Env:       getenv("TASKFLOW_ENV", "development"),
		HTTPAddr:  getenv("TASKFLOW_HTTP_ADDR", ":8080"),
		PublicURL: getenv("TASKFLOW_PUBLIC_URL", "http://localhost:8080"),
		LogLevel:  getenv("TASKFLOW_LOG_LEVEL", "info"),
		LogFormat: getenv("TASKFLOW_LOG_FORMAT", "json"),
		Dashboard: DashboardConfig{
			Enabled: getenvBool("TASKFLOW_DASHBOARD_ENABLED", true),
			Dir:     getenv("TASKFLOW_DASHBOARD_DIR", "./apps/dashboard/dist"),
		},
		Database: DatabaseConfig{
			URL:      getenv("TASKFLOW_DATABASE_URL", "postgres://taskflow:taskflow@localhost:5432/taskflow?sslmode=disable"),
			MaxConns: getenvInt32("TASKFLOW_DATABASE_MAX_CONNS", 25),
			MinConns: getenvInt32("TASKFLOW_DATABASE_MIN_CONNS", 2),
		},
		Redis: RedisConfig{
			Enabled: getenvBool("TASKFLOW_REDIS_ENABLED", true),
			URL:     getenv("TASKFLOW_REDIS_URL", "redis://localhost:6379/0"),
		},
		Auth: AuthConfig{
			SessionSecret:      getenv("TASKFLOW_SESSION_SECRET", "dev-only-change-me-to-a-random-32-byte-value"),
			SessionCookieName:  getenv("TASKFLOW_SESSION_COOKIE_NAME", "taskflow_session"),
			SessionTTL:         time.Duration(getenvInt("TASKFLOW_SESSION_TTL_HOURS", 24)) * time.Hour,
			AllowSetup:         getenvBool("TASKFLOW_ALLOW_SETUP", true),
			CORSAllowedOrigins: splitCSV(getenv("TASKFLOW_CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:8080")),
		},
		Worker: WorkerConfig{
			Name:              getenv("TASKFLOW_WORKER_NAME", hostnameOr("worker-1")),
			Queues:            splitCSV(getenv("TASKFLOW_WORKER_QUEUES", "default")),
			Concurrency:       getenvInt("TASKFLOW_WORKER_CONCURRENCY", 10),
			PollInterval:      time.Duration(getenvInt("TASKFLOW_WORKER_POLL_INTERVAL_MS", 500)) * time.Millisecond,
			LeaseDuration:     time.Duration(getenvInt("TASKFLOW_WORKER_LEASE_SECONDS", 30)) * time.Second,
			HeartbeatInterval: time.Duration(getenvInt("TASKFLOW_WORKER_HEARTBEAT_SECONDS", 10)) * time.Second,
		},
		Scheduler: SchedulerConfig{
			PollInterval:  time.Duration(getenvInt("TASKFLOW_SCHEDULER_POLL_INTERVAL_MS", 1000)) * time.Millisecond,
			LeaseDuration: time.Duration(getenvInt("TASKFLOW_SCHEDULER_LEASE_SECONDS", 30)) * time.Second,
		},
		Limits: LimitsConfig{
			MaxRequestBodyBytes: int64(getenvInt("TASKFLOW_MAX_REQUEST_BODY_BYTES", 1048576)),
			MaxJobPayloadBytes:  getenvInt("TASKFLOW_MAX_JOB_PAYLOAD_BYTES", 262144),
			DefaultJobTimeout:   time.Duration(getenvInt("TASKFLOW_DEFAULT_JOB_TIMEOUT_SECONDS", 300)) * time.Second,
			DefaultMaxAttempts:  getenvInt("TASKFLOW_DEFAULT_MAX_ATTEMPTS", 5),
		},
		Observability: ObservabilityConfig{
			MetricsEnabled: getenvBool("TASKFLOW_METRICS_ENABLED", true),
			OTELEnabled:    getenvBool("TASKFLOW_OTEL_ENABLED", false),
			OTLPEndpoint:   getenv("TASKFLOW_OTEL_EXPORTER_OTLP_ENDPOINT", ""),
			ServiceName:    getenv("TASKFLOW_OTEL_SERVICE_NAME", "taskflow"),
		},
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.HTTPAddr == "" {
		return fmt.Errorf("TASKFLOW_HTTP_ADDR is required")
	}
	if c.Database.URL == "" {
		return fmt.Errorf("TASKFLOW_DATABASE_URL is required")
	}
	if c.Auth.SessionSecret == "" || len(c.Auth.SessionSecret) < 16 {
		return fmt.Errorf("TASKFLOW_SESSION_SECRET must be at least 16 characters")
	}
	if c.Worker.Concurrency < 1 {
		return fmt.Errorf("TASKFLOW_WORKER_CONCURRENCY must be >= 1")
	}
	if c.Limits.MaxJobPayloadBytes < 1024 {
		return fmt.Errorf("TASKFLOW_MAX_JOB_PAYLOAD_BYTES must be >= 1024")
	}
	if c.Limits.DefaultMaxAttempts < 1 {
		return fmt.Errorf("TASKFLOW_DEFAULT_MAX_ATTEMPTS must be >= 1")
	}
	return nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil {
			return n
		}
	}
	return def
}

func getenvInt32(key string, def int32) int32 {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err == nil {
			return int32(n)
		}
	}
	return def
}

func getenvBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		b, err := strconv.ParseBool(v)
		if err == nil {
			return b
		}
	}
	return def
}

func splitCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func hostnameOr(def string) string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return def
	}
	return h
}
