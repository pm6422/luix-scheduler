package config

import (
	"strings"
	"testing"

	"github.com/pm6422/luix-go/account"
)

func TestLoad(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env
	prod := map[string]string{
		"APP_ENV": "prod", "APP_URL": "https://sched.example.com/", "APP_SECRET_KEY": "key",
		"OIDC_ISSUER_URI": "https://passport.example.com/oidc", "OIDC_CLIENT_ID": "id",
		"OIDC_CLIENT_SECRET": "secret", "POSTGRES_PASSWORD": "@p/w",
	}
	load := func(t *testing.T, env map[string]string) (Config, error) {
		for _, key := range []string{"AUTH_MODE", "ADMIN_PASSWORD", "SHELL_ALLOWED_HOSTS", "SESSION_TIMEOUT_DAYS", "SHELL_MAX_TIMEOUT_SEC", "SERVER_PORT", "OIDC_ACCESS", "OIDC_SCOPES", "DATABASE_URL", "POSTGRES_HOST", "POSTGRES_PORT", "POSTGRES_DB", "POSTGRES_USER", "POSTGRES_SSLMODE"} {
			t.Setenv(key, "")
		}
		for key, value := range prod {
			t.Setenv(key, value)
		}
		for key, value := range env {
			t.Setenv(key, value)
		}
		return Load()
	}

	t.Run("production defaults", func(t *testing.T) {
		cfg, err := load(t, nil)
		if err != nil || cfg.AppURL != "https://sched.example.com" || cfg.OIDC.AppURL != cfg.AppURL || cfg.OIDC.RedirectURI != "" || // the default, below AppURL
			strings.Join(cfg.OIDC.Scopes, " ") != "openid profile email roles" ||
			cfg.ServerPort != 3020 || cfg.IsLocalAuth() || cfg.SessionLifetime.Hours() != 30*24 || cfg.SSHTimeoutLimit() != 600 || len(cfg.ShellAllowedHosts) != 0 ||
			cfg.DatabaseURL != "postgres://postgres:%40p%2Fw@postgres:5432/luix_scheduler" {
			t.Fatalf("cfg = %+v, %v", cfg, err)
		}
	})
	t.Run("overrides", func(t *testing.T) {
		cfg, err := load(t, map[string]string{"AUTH_MODE": " Local ", "ADMIN_PASSWORD": "pw", "OIDC_ISSUER_URI": "", "SHELL_ALLOWED_HOSTS": "a, ,b ",
			"SESSION_TIMEOUT_DAYS": "7", "SHELL_MAX_TIMEOUT_SEC": "900", "SERVER_PORT": "8080", "POSTGRES_SSLMODE": "require"})
		if err != nil || !cfg.IsLocalAuth() || strings.Join(cfg.ShellAllowedHosts, "|") != "a|b" || cfg.SessionLifetime.Hours() != 7*24 ||
			cfg.SSHTimeoutLimit() != 900 || cfg.ServerPort != 8080 || !strings.HasSuffix(cfg.DatabaseURL, "?sslmode=require") {
			t.Fatalf("cfg = %+v, %v", cfg, err)
		}
	})
	t.Run("approval", func(t *testing.T) {
		cfg, err := load(t, map[string]string{"OIDC_ACCESS": AccessByApproval})
		if err != nil || strings.Join(cfg.OIDC.Scopes, " ") != "openid profile email" {
			t.Fatalf("cfg = %+v, %v", cfg, err)
		}
	})
	t.Run("development", func(t *testing.T) {
		cfg, err := load(t, map[string]string{"APP_ENV": "", "APP_URL": "", "APP_SECRET_KEY": ""})
		if err != nil || cfg.AppURL != "http://localhost:3025" || cfg.OIDC.RedirectURI != "http://localhost:3020/api/auth/callback" || cfg.EncryptionKey == "" {
			t.Fatalf("cfg = %+v, %v", cfg, err)
		}
	})
	for name, env := range map[string]map[string]string{
		"APP_SECRET_KEY":        {"APP_SECRET_KEY": " "}, // production has no built-in key
		"OIDC_ISSUER_URI":       {"OIDC_ISSUER_URI": ""},
		"OIDC_CLIENT_ID":        {"OIDC_CLIENT_ID": ""},
		"OIDC_CLIENT_SECRET":    {"OIDC_CLIENT_SECRET": ""},
		"APP_URL":               {"APP_URL": ""},
		"POSTGRES_PASSWORD":     {"POSTGRES_PASSWORD": ""},
		"AUTH_MODE":             {"AUTH_MODE": "none"},
		"SERVER_PORT":           {"SERVER_PORT": "not a number"},
		"SESSION_TIMEOUT_DAYS":  {"SESSION_TIMEOUT_DAYS": "-1"},
		"SHELL_MAX_TIMEOUT_SEC": {"SHELL_MAX_TIMEOUT_SEC": "0"},
		"ADMIN_PASSWORD":        {"AUTH_MODE": "local"},
		"OIDC_ACCESS":           {"OIDC_ACCESS": "everybody"},
	} {
		t.Run("wrong "+name, func(t *testing.T) {
			if _, err := load(t, env); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestAccountProperties(t *testing.T) {
	byRoles := Config{AuthMode: "oidc", OIDCAccess: AccessByRoles}
	admit := byRoles.AccountProperties().Admit
	for role, want := range map[string]string{AdminRole: account.DefaultAdminRole, ViewerRole: account.DefaultViewerRole, "luix-video:admin": "", "admin": "", "ROLE_ADMIN": ""} {
		got := admit(account.OIDCClaims{Subject: "u", Roles: []string{role}})
		if got.Allowed != (want != "") || want != "" && !(&account.AppUser{Roles: got.Roles}).HasRole(want) {
			t.Errorf("%s: %+v, want %q", role, got, want)
		}
	}
	if viewer := admit(account.OIDCClaims{Roles: []string{ViewerRole}}); (&account.AppUser{Roles: viewer.Roles}).HasRole(account.DefaultAdminRole) {
		t.Error("a viewer became administrator")
	}
	// The local administrator has no provider roles, and approval keeps the rules of the application.
	for _, cfg := range []Config{{AuthMode: "local", OIDCAccess: AccessByRoles}, {AuthMode: "oidc", OIDCAccess: AccessByApproval}} {
		if props := cfg.AccountProperties(); props.Admit != nil || props.AutoEnableNewUsers {
			t.Errorf("%+v: %+v", cfg, props)
		}
	}
}
