package config

import (
	"errors"
	"os"
	"strconv"
)

type Config struct {
	Port             string
	DataDir          string
	MaxFileSizeBytes int64
	RetentionDays    int
	SessionSecret    string
	BootstrapAdmin   string
	VAPIDSubject     string
}

func Load() (Config, error) {
	cfg := Config{
		Port:             getEnv("PORT", "8080"),
		DataDir:          getEnv("DATA_DIR", "/data"),
		MaxFileSizeBytes: 300 * 1024 * 1024,
		RetentionDays:    30,
		BootstrapAdmin:   os.Getenv("BOOTSTRAP_ADMIN"),
		VAPIDSubject:     os.Getenv("VAPID_SUBJECT"),
	}

	cfg.SessionSecret = os.Getenv("SESSION_SECRET")
	if cfg.SessionSecret == "" {
		return Config{}, errors.New("SESSION_SECRET environment variable must be set")
	}

	if v := os.Getenv("MAX_FILE_SIZE_MB"); v != "" {
		mb, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return Config{}, errors.New("MAX_FILE_SIZE_MB must be an integer")
		}
		if mb <= 0 {
			return Config{}, errors.New("MAX_FILE_SIZE_MB must be a positive integer")
		}
		cfg.MaxFileSizeBytes = mb * 1024 * 1024
	}

	if v := os.Getenv("FILE_RETENTION_DAYS"); v != "" {
		days, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, errors.New("FILE_RETENTION_DAYS must be an integer")
		}
		if days <= 0 {
			return Config{}, errors.New("FILE_RETENTION_DAYS must be a positive integer")
		}
		cfg.RetentionDays = days
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
