package config

import (
	"path/filepath"
	"testing"
)

const (
	testStrongAdminPass     = "Str0ng-Random-Admin-Pass-42"
	testStrongSessionSecret = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// setHermeticConfigEnv isolates Load from the host environment and any
// /etc/sigao/sigao.env or .env file on the machine running the tests.
func setHermeticConfigEnv(t *testing.T) {
	t.Helper()
	t.Setenv("SIGAO_ENV_FILE", "/dev/null")
	for _, key := range []string{
		"APP_ENV", "LISTEN_ADDR", "SITE_URL", "DB_PATH", "STATIC_ROOT", "BACKUP_DIR",
		"ADMIN_USERNAME", "ADMIN_PASS", "SESSION_SECRET",
		"MAGISTERIUM_API_KEY", "MAGISTERIUM_API_URL", "MAGISTERIUM_MODEL",
		"MAGISTERIUM_STREAM", "MAGISTERIUM_TEMPERATURE", "MAGISTERIUM_TOP_P",
		"AI_DAILY_MAX", "AI_PER_IP_HOUR", "AI_FORCE_PER_IP_10MIN", "AI_MAX_CONCURRENCY",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadRejectsEnvExamplePlaceholders(t *testing.T) {
	const (
		exampleAdminPass     = "change_this_to_a_long_random_password"
		exampleSessionSecret = "change_this_to_a_random_64_hex_string"
	)
	cases := []struct {
		name   string
		appEnv string
	}{
		{"unset", ""},
		{"production", "production"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setHermeticConfigEnv(t)
			t.Setenv("APP_ENV", tc.appEnv)
			t.Setenv("ADMIN_PASS", exampleAdminPass)
			t.Setenv("SESSION_SECRET", exampleSessionSecret)
			if cfg, err := Load(); err == nil {
				t.Fatalf("Load() = %+v, want error for .env.example placeholder credentials", cfg)
			}
		})
	}

	t.Run("placeholder admin pass with strong session secret", func(t *testing.T) {
		setHermeticConfigEnv(t)
		t.Setenv("APP_ENV", "production")
		t.Setenv("ADMIN_PASS", exampleAdminPass)
		t.Setenv("SESSION_SECRET", testStrongSessionSecret)
		if cfg, err := Load(); err == nil {
			t.Fatalf("Load() = %+v, want error for placeholder ADMIN_PASS", cfg)
		}
	})

	t.Run("placeholder session secret with strong admin pass", func(t *testing.T) {
		setHermeticConfigEnv(t)
		t.Setenv("APP_ENV", "production")
		t.Setenv("ADMIN_PASS", testStrongAdminPass)
		t.Setenv("SESSION_SECRET", exampleSessionSecret)
		if cfg, err := Load(); err == nil {
			t.Fatalf("Load() = %+v, want error for placeholder SESSION_SECRET", cfg)
		}
	})
}

func TestLoadUnknownAppEnvTreatedAsProduction(t *testing.T) {
	for _, appEnv := range []string{"Production", "prod", "production2"} {
		t.Run(appEnv, func(t *testing.T) {
			t.Run("empty session secret", func(t *testing.T) {
				setHermeticConfigEnv(t)
				t.Setenv("APP_ENV", appEnv)
				t.Setenv("ADMIN_USERNAME", "admin")
				t.Setenv("ADMIN_PASS", testStrongAdminPass)
				if cfg, err := Load(); err == nil {
					t.Fatalf("Load() = %+v, want error for empty SESSION_SECRET with APP_ENV=%q", cfg, appEnv)
				}
			})

			t.Run("placeholder admin pass", func(t *testing.T) {
				setHermeticConfigEnv(t)
				t.Setenv("APP_ENV", appEnv)
				t.Setenv("ADMIN_USERNAME", "admin")
				t.Setenv("ADMIN_PASS", "change_this_to_a_long_random_password")
				t.Setenv("SESSION_SECRET", testStrongSessionSecret)
				if cfg, err := Load(); err == nil {
					t.Fatalf("Load() = %+v, want error for placeholder ADMIN_PASS with APP_ENV=%q", cfg, appEnv)
				}
			})
		})
	}
}

func TestLoadValidProduction(t *testing.T) {
	setHermeticConfigEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("ADMIN_USERNAME", "admin")
	t.Setenv("ADMIN_PASS", testStrongAdminPass)
	t.Setenv("SESSION_SECRET", testStrongSessionSecret)
	backupDir := filepath.Join(t.TempDir(), "backups")
	t.Setenv("BACKUP_DIR", backupDir)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if cfg.AppEnv != "production" {
		t.Errorf("AppEnv = %q, want production", cfg.AppEnv)
	}
	if cfg.AdminUser != "admin" || cfg.AdminPass != testStrongAdminPass {
		t.Errorf("admin credentials = (%q, %q), want configured values", cfg.AdminUser, cfg.AdminPass)
	}
	if cfg.SessionSecret != testStrongSessionSecret {
		t.Errorf("SessionSecret = %q, want configured value", cfg.SessionSecret)
	}
	if cfg.BackupDir != backupDir {
		t.Errorf("BackupDir = %q, want %q", cfg.BackupDir, backupDir)
	}
}

func TestLoadProductionBackupDirDefault(t *testing.T) {
	setHermeticConfigEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("ADMIN_USERNAME", "admin")
	t.Setenv("ADMIN_PASS", testStrongAdminPass)
	t.Setenv("SESSION_SECRET", testStrongSessionSecret)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if cfg.BackupDir != "/opt/sigao/backups" {
		t.Errorf("BackupDir = %q, want /opt/sigao/backups", cfg.BackupDir)
	}
}

func TestLoadDevelopmentDefaultsSessionSecret(t *testing.T) {
	setHermeticConfigEnv(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("ADMIN_PASS", "dev-pass")
	t.Setenv("SESSION_SECRET", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if cfg.AppEnv != "development" {
		t.Errorf("AppEnv = %q, want development", cfg.AppEnv)
	}
	if cfg.SessionSecret == "" {
		t.Error("SessionSecret is empty in development mode, want generated dev secret")
	}
}

func TestLoadRequiresAdminPass(t *testing.T) {
	for _, appEnv := range []string{"development", "production"} {
		t.Run(appEnv, func(t *testing.T) {
			setHermeticConfigEnv(t)
			t.Setenv("APP_ENV", appEnv)
			t.Setenv("ADMIN_PASS", "")
			t.Setenv("SESSION_SECRET", testStrongSessionSecret)
			if cfg, err := Load(); err == nil {
				t.Fatalf("Load() = %+v, want error when ADMIN_PASS is missing", cfg)
			}
		})
	}
}

func TestLoadNonProductionEnvironments(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"development", "development"},
		{"dev", "dev"},
		{"DEVELOPMENT", "development"},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			setHermeticConfigEnv(t)
			t.Setenv("APP_ENV", tc.input)
			t.Setenv("ADMIN_PASS", "dev-pass")
			t.Setenv("SESSION_SECRET", "")

			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error = %v, want nil for APP_ENV=%q", err, tc.input)
			}
			if cfg.AppEnv != tc.want {
				t.Errorf("AppEnv = %q, want %q", cfg.AppEnv, tc.want)
			}
			if cfg.SessionSecret == "" {
				t.Error("SessionSecret is empty in non-production environment")
			}
		})
	}
}

func TestLoadTestEnvTreatedAsProduction(t *testing.T) {
	setHermeticConfigEnv(t)
	t.Setenv("APP_ENV", "test")
	t.Setenv("ADMIN_USERNAME", "admin")
	t.Setenv("ADMIN_PASS", "Str0ng-Random-Admin-Pass-42")
	t.Setenv("SESSION_SECRET", "")
	if cfg, err := Load(); err == nil {
		t.Fatalf("Load() = %+v, want error for APP_ENV=test with empty SESSION_SECRET", cfg)
	}
}

func TestLoadRejectsWeakProductionAdminPasswords(t *testing.T) {
	cases := []string{
		"<随机强密码，不能含示例占位符>",
		"<random-strong-password>",
		"123456789012",
		"aaaaaaaaaaaa",
		"aaaaaaaaaaab",
	}
	for _, pass := range cases {
		t.Run(pass, func(t *testing.T) {
			setHermeticConfigEnv(t)
			t.Setenv("APP_ENV", "production")
			t.Setenv("ADMIN_USERNAME", "admin")
			t.Setenv("ADMIN_PASS", pass)
			t.Setenv("SESSION_SECRET", testStrongSessionSecret)
			if cfg, err := Load(); err == nil {
				t.Fatalf("Load() = %+v, want error for weak production ADMIN_PASS %q", cfg, pass)
			}
		})
	}
}
