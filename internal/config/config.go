// Package config loads runtime configuration from environment variables.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config is the full application configuration.
type Config struct {
	AppEnv     string
	ListenAddr string
	SiteURL    string

	DBPath     string
	StaticRoot string // directory containing "releases/" and the "current" symlink
	BackupDir  string

	AdminUser     string
	AdminPass     string
	SessionSecret string

	MagisteriumKey    string
	MagisteriumURL    string
	MagisteriumModel  string
	MagisteriumStream bool
	Temperature       float64
	TopP              float64

	AIDailyMax        int
	AIPerIPHour       int
	AIForcePerIP10Min int
	AIMaxConcurrency  int
}

// Load reads configuration from the process environment. If SIGAO_ENV_FILE
// is set, or /etc/sigao/sigao.env exists, that file is loaded first without
// overriding variables that are already present in the environment.
func Load() (*Config, error) {
	explicitEnvFile := os.Getenv("SIGAO_ENV_FILE")
	envFile := explicitEnvFile
	if envFile == "" {
		if _, err := os.Stat("/etc/sigao/sigao.env"); err == nil {
			envFile = "/etc/sigao/sigao.env"
		} else if _, err := os.Stat(".env"); err == nil {
			envFile = ".env"
		}
	}
	if envFile != "" {
		if err := loadEnvFile(envFile); err != nil {
			// systemd may inject all required variables via EnvironmentFile while
			// the file itself is root-only (0600). Only fail if we cannot proceed.
			if explicitEnvFile != "" || os.Getenv("ADMIN_PASS") == "" {
				return nil, fmt.Errorf("load env file %s: %w", envFile, err)
			}
		}
	}

	rawEnv := strings.ToLower(env("APP_ENV", "production"))
	appEnv := "production"
	switch rawEnv {
	case "development", "dev":
		appEnv = rawEnv
	}
	cfg := &Config{
		AppEnv:            appEnv,
		ListenAddr:        env("LISTEN_ADDR", "127.0.0.1:3210"),
		SiteURL:           strings.TrimRight(env("SITE_URL", "https://sigao.app"), "/"),
		DBPath:            env("DB_PATH", "/opt/sigao/data/sigao.db"),
		StaticRoot:        env("STATIC_ROOT", "/var/www/sigao"),
		BackupDir:         env("BACKUP_DIR", "/opt/sigao/backups"),
		AdminUser:         env("ADMIN_USERNAME", "admin"),
		AdminPass:         env("ADMIN_PASS", ""),
		SessionSecret:     env("SESSION_SECRET", ""),
		MagisteriumKey:    env("MAGISTERIUM_API_KEY", ""),
		MagisteriumURL:    env("MAGISTERIUM_API_URL", "https://www.magisterium.com/api/v1/chat/completions"),
		MagisteriumModel:  env("MAGISTERIUM_MODEL", "magisterium-1"),
		MagisteriumStream: envBool("MAGISTERIUM_STREAM", true),
		Temperature:       envFloat("MAGISTERIUM_TEMPERATURE", 1.2),
		TopP:              envFloat("MAGISTERIUM_TOP_P", 0.95),
		AIDailyMax:        envInt("AI_DAILY_MAX", 500),
		AIPerIPHour:       envInt("AI_PER_IP_HOUR", 60),
		AIForcePerIP10Min: envInt("AI_FORCE_PER_IP_10MIN", 5),
		AIMaxConcurrency:  envInt("AI_MAX_CONCURRENCY", 3),
	}

	if cfg.AdminPass == "" {
		return nil, errors.New("ADMIN_PASS is required")
	}
	if cfg.AppEnv == "production" {
		if isPlaceholder(cfg.AdminPass) || len(cfg.AdminPass) < 12 || allSameRune(cfg.AdminPass) || charClasses(cfg.AdminPass) < 2 {
			return nil, errors.New("ADMIN_PASS is missing, a placeholder, or too weak for production; set a strong password")
		}
		if cfg.SessionSecret == "" || len(cfg.SessionSecret) < 32 || isPlaceholder(cfg.SessionSecret) || allSameRune(cfg.SessionSecret) {
			return nil, errors.New("SESSION_SECRET must be a random value of at least 32 characters")
		}
	} else if cfg.SessionSecret == "" {
		cfg.SessionSecret = "dev-only-session-secret-change-me-32bytes"
	}
	if cfg.AIMaxConcurrency < 1 {
		cfg.AIMaxConcurrency = 1
	}
	return cfg, nil
}

func isPlaceholder(v string) bool {
	l := strings.ToLower(strings.TrimSpace(v))
	if l == "" {
		return true
	}
	if strings.ContainsAny(l, "<>") || strings.Contains(l, "随机") || strings.Contains(l, "占位") {
		return true
	}
	for _, bad := range []string{
		"change_this", "change_me", "changeme", "your_", "your-", "example",
		"placeholder", "password", "dev-only", "secret_here", "xxxx", "000000",
	} {
		if strings.Contains(l, bad) {
			return true
		}
	}
	switch l {
	case "admin", "test", "dev", "secret", "session-secret":
		return true
	}
	return false
}

func charClasses(s string) int {
	var lower, upper, digit, symbol bool
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		default:
			symbol = true
		}
	}
	n := 0
	for _, ok := range []bool{lower, upper, digit, symbol} {
		if ok {
			n++
		}
	}
	return n
}

func allSameRune(s string) bool {
	if s == "" {
		return true
	}
	r0 := rune(0)
	for i, r := range s {
		if i == 0 {
			r0 = r
			continue
		}
		if r != r0 {
			return false
		}
	}
	return true
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envFloat(key string, fallback float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

func loadEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		} else if i := strings.Index(val, " #"); i >= 0 {
			val = strings.TrimSpace(val[:i])
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
	return sc.Err()
}
