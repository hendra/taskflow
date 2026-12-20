package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("TASKFLOW_SESSION_SECRET", "test-secret-1234567890")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr == "" {
		t.Fatal("empty addr")
	}
	if cfg.Limits.DefaultMaxAttempts < 1 {
		t.Fatal("bad attempts")
	}
}

func TestValidateRejectsShortSecret(t *testing.T) {
	t.Setenv("TASKFLOW_SESSION_SECRET", "short")
	_, err := Load()
	if err == nil {
		t.Fatal("expected error")
	}
}
