package config

import (
	"os"
	"testing"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"PORT", "DATA_DIR", "NAMES", "MAX_FILE_SIZE_MB", "FILE_RETENTION_DAYS"} {
		os.Unsetenv(k)
	}
}

func TestLoad_MissingNames(t *testing.T) {
	clearEnv(t)
	if _, err := Load(); err == nil {
		t.Fatal("expected error when NAMES is not set")
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearEnv(t)
	os.Setenv("NAMES", "Yunus, Es")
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
	if len(cfg.Names) != 2 || cfg.Names[0] != "Yunus" || cfg.Names[1] != "Es" {
		t.Errorf("unexpected names: %v", cfg.Names)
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
	os.Setenv("NAMES", "A,B,C")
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
	if cfg.MaxFileSizeBytes != 100*1024*1024 {
		t.Errorf("unexpected max file size: %d", cfg.MaxFileSizeBytes)
	}
	if cfg.RetentionDays != 7 {
		t.Errorf("unexpected retention days: %d", cfg.RetentionDays)
	}
	if len(cfg.Names) != 3 {
		t.Errorf("unexpected names: %v", cfg.Names)
	}
}

func TestLoad_NegativeMaxFileSize(t *testing.T) {
	clearEnv(t)
	os.Setenv("NAMES", "Alice")
	os.Setenv("MAX_FILE_SIZE_MB", "-5")
	defer clearEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("expected error when MAX_FILE_SIZE_MB is negative")
	}
}

func TestLoad_ZeroMaxFileSize(t *testing.T) {
	clearEnv(t)
	os.Setenv("NAMES", "Alice")
	os.Setenv("MAX_FILE_SIZE_MB", "0")
	defer clearEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("expected error when MAX_FILE_SIZE_MB is zero")
	}
}

func TestLoad_NegativeRetentionDays(t *testing.T) {
	clearEnv(t)
	os.Setenv("NAMES", "Alice")
	os.Setenv("FILE_RETENTION_DAYS", "-10")
	defer clearEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("expected error when FILE_RETENTION_DAYS is negative")
	}
}

func TestLoad_ZeroRetentionDays(t *testing.T) {
	clearEnv(t)
	os.Setenv("NAMES", "Alice")
	os.Setenv("FILE_RETENTION_DAYS", "0")
	defer clearEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("expected error when FILE_RETENTION_DAYS is zero")
	}
}
