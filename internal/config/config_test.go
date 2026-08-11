package config

import (
	"os"
	"testing"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"PORT", "DATA_DIR", "SESSION_SECRET", "BOOTSTRAP_ADMIN", "MAX_FILE_SIZE_MB", "FILE_RETENTION_DAYS"} {
		os.Unsetenv(k)
	}
}

func TestLoad_MissingSessionSecret(t *testing.T) {
	clearEnv(t)
	if _, err := Load(); err == nil {
		t.Fatal("expected error when SESSION_SECRET is not set")
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearEnv(t)
	os.Setenv("SESSION_SECRET", "test-secret")
	defer clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("expected default port 8080, got %s", cfg.Port)
	}
	if cfg.DataDir != "/data" {
		t.Errorf("expected default data dir /data, got %s", cfg.DataDir)
	}
	if cfg.SessionSecret != "test-secret" {
		t.Errorf("unexpected session secret: %s", cfg.SessionSecret)
	}
	if cfg.BootstrapAdmin != "" {
		t.Errorf("expected empty bootstrap admin, got %q", cfg.BootstrapAdmin)
	}
	if cfg.MaxFileSizeBytes != 300*1024*1024 {
		t.Errorf("unexpected default max file size: %d", cfg.MaxFileSizeBytes)
	}
	if cfg.RetentionDays != 30 {
		t.Errorf("unexpected default retention days: %d", cfg.RetentionDays)
	}
}

func TestLoad_CustomValues(t *testing.T) {
	clearEnv(t)
	os.Setenv("SESSION_SECRET", "custom-secret")
	os.Setenv("BOOTSTRAP_ADMIN", "admin:pass")
	os.Setenv("PORT", "9090")
	os.Setenv("DATA_DIR", "/tmp/data")
	os.Setenv("MAX_FILE_SIZE_MB", "100")
	os.Setenv("FILE_RETENTION_DAYS", "7")
	defer clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "9090" || cfg.DataDir != "/tmp/data" {
		t.Errorf("unexpected overrides: %+v", cfg)
	}
	if cfg.SessionSecret != "custom-secret" {
		t.Errorf("unexpected session secret: %s", cfg.SessionSecret)
	}
	if cfg.BootstrapAdmin != "admin:pass" {
		t.Errorf("unexpected bootstrap admin: %s", cfg.BootstrapAdmin)
	}
	if cfg.MaxFileSizeBytes != 100*1024*1024 {
		t.Errorf("unexpected max file size: %d", cfg.MaxFileSizeBytes)
	}
	if cfg.RetentionDays != 7 {
		t.Errorf("unexpected retention days: %d", cfg.RetentionDays)
	}
}

func TestLoad_NegativeMaxFileSize(t *testing.T) {
	clearEnv(t)
	os.Setenv("SESSION_SECRET", "test-secret")
	os.Setenv("MAX_FILE_SIZE_MB", "-5")
	defer clearEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("expected error when MAX_FILE_SIZE_MB is negative")
	}
}

func TestLoad_ZeroMaxFileSize(t *testing.T) {
	clearEnv(t)
	os.Setenv("SESSION_SECRET", "test-secret")
	os.Setenv("MAX_FILE_SIZE_MB", "0")
	defer clearEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("expected error when MAX_FILE_SIZE_MB is zero")
	}
}

func TestLoad_NegativeRetentionDays(t *testing.T) {
	clearEnv(t)
	os.Setenv("SESSION_SECRET", "test-secret")
	os.Setenv("FILE_RETENTION_DAYS", "-10")
	defer clearEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("expected error when FILE_RETENTION_DAYS is negative")
	}
}

func TestLoad_ZeroRetentionDays(t *testing.T) {
	clearEnv(t)
	os.Setenv("SESSION_SECRET", "test-secret")
	os.Setenv("FILE_RETENTION_DAYS", "0")
	defer clearEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("expected error when FILE_RETENTION_DAYS is zero")
	}
}
