package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName, Environment, HTTPAddr             string
	DBHost, DBPort, DBName, DBUser, DBPassword string
	CookieName                                 string
	CookieSecure                               bool
	SessionTTL                                 time.Duration
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("membaca .env: %w", err)
	}
	cfg := Config{
		AppName: env("APP_NAME", "MK Parkir"), Environment: env("APP_ENV", "development"), HTTPAddr: env("HTTP_ADDR", ":8080"),
		DBHost: env("DB_HOST", "127.0.0.1"), DBPort: env("DB_PORT", "3306"), DBName: os.Getenv("DB_NAME"), DBUser: os.Getenv("DB_USER"), DBPassword: os.Getenv("DB_PASSWORD"),
		CookieName: env("SESSION_COOKIE_NAME", "mk_parkir_session"),
	}
	if cfg.DBName == "" || cfg.DBUser == "" {
		return cfg, errors.New("DB_NAME dan DB_USER wajib diisi")
	}
	port, err := strconv.Atoi(cfg.DBPort)
	if err != nil || port < 1 || port > 65535 {
		return cfg, errors.New("DB_PORT tidak valid")
	}
	cfg.CookieSecure, err = strconv.ParseBool(env("SESSION_SECURE", "false"))
	if err != nil {
		return cfg, errors.New("SESSION_SECURE harus true/false")
	}
	if cfg.Environment == "production" && !cfg.CookieSecure {
		return cfg, errors.New("SESSION_SECURE harus true pada production (HTTPS)")
	}
	hours, err := strconv.Atoi(env("SESSION_TTL_HOURS", "8"))
	if err != nil || hours < 1 || hours > 168 {
		return cfg, errors.New("SESSION_TTL_HOURS harus 1 sampai 168")
	}
	cfg.SessionTTL = time.Duration(hours) * time.Hour
	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
