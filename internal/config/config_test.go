package config

import (
	"os"
	"strings"
	"testing"

	"github.com/pm6422/luix-go/account"
)

func TestResolveDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_HOST", "postgres")
	t.Setenv("POSTGRES_PORT", "5432")
	t.Setenv("POSTGRES_DB", "luix_scheduler")
	t.Setenv("POSTGRES_USER", "postgres")
	t.Setenv("POSTGRES_PASSWORD", "@p/w")
	if got, want := resolveDatabaseURL("prod"), "postgres://postgres:%40p%2Fw@postgres:5432/luix_scheduler"; got != want {
		t.Fatalf("resolveDatabaseURL() = %q, want %q", got, want)
	}

	t.Setenv("DATABASE_URL", "postgres://u:p@db:5432/app?sslmode=require")
	if got := resolveDatabaseURL("prod"); got != "postgres://u:p@db:5432/app?sslmode=require" {
		t.Fatalf("DATABASE_URL was not used as is: %q", got)
	}
}

func TestResolveDatabaseURLDevHostFallback(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_HOST", "postgres")
	t.Setenv("POSTGRES_PORT", "5432")
	t.Setenv("POSTGRES_DB", "luix_scheduler")
	t.Setenv("POSTGRES_USER", "postgres")
	t.Setenv("POSTGRES_PASSWORD", "pw")

	if _, err := os.Stat("/.dockerenv"); err == nil {
		t.Skip("running inside docker; skipping host fallback assertion")
	}

	gotDev := resolveDatabaseURL("dev")
	if !strings.Contains(gotDev, "@localhost:5432/luix_scheduler") {
		t.Fatalf("expected dev fallback to localhost, got %q", gotDev)
	}

	gotProd := resolveDatabaseURL("prod")
	if !strings.Contains(gotProd, "@postgres:5432/luix_scheduler") {
		t.Fatalf("expected prod to preserve postgres host, got %q", gotProd)
	}
}

func TestLoad(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env
	prod := map[string]string{
		"APP_ENV": "prod", "APP_URL": "https://sched.example.com/", "APP_SECRET_KEY": "key",
		"OIDC_ISSUER_URI": "https://passport.example.com/oidc", "OIDC_CLIENT_ID": "id",
	}
	load := func(t *testing.T, env map[string]string) (Config, error) {
		for _, key := range []string{"AUTH_MODE", "ADMIN_PASSWORD", "SHELL_ALLOWED_HOSTS", "SESSION_TIMEOUT_DAYS", "SHELL_MAX_TIMEOUT_SEC", "SERVER_PORT", "DEV_VITE_ENABLED", "OIDC_ACCESS"} {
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
		if err != nil || cfg.AppURL != "https://sched.example.com" || cfg.OIDCRedirectURI != "https://sched.example.com/login/oauth2/code/passport" ||
			cfg.ServerPort != 3005 || cfg.DevViteEnabled || cfg.IsLocalAuth() || cfg.SessionLifetime.Hours() != 30*24 || cfg.SSHTimeoutLimit() != 600 || len(cfg.ShellAllowedHosts) != 0 {
			t.Fatalf("cfg = %+v, %v", cfg, err)
		}
	})
	t.Run("overrides", func(t *testing.T) {
		cfg, err := load(t, map[string]string{"AUTH_MODE": " Local ", "ADMIN_PASSWORD": "pw", "OIDC_ISSUER_URI": "", "SHELL_ALLOWED_HOSTS": "a, ,b ",
			"SESSION_TIMEOUT_DAYS": "-1", "SHELL_MAX_TIMEOUT_SEC": "0", "SERVER_PORT": "not a number", "DEV_VITE_ENABLED": "true"})
		if err != nil || !cfg.IsLocalAuth() || strings.Join(cfg.ShellAllowedHosts, "|") != "a|b" || cfg.SessionLifetime.Hours() != 30*24 ||
			cfg.SSHTimeoutLimit() != 600 || cfg.ServerPort != 3005 || !cfg.DevViteEnabled {
			t.Fatalf("cfg = %+v, %v", cfg, err)
		}
	})
	for name, env := range map[string]map[string]string{
		"APP_SECRET_KEY":  {"APP_SECRET_KEY": " "}, // production has no built-in key
		"OIDC_ISSUER_URI": {"OIDC_ISSUER_URI": ""},
		"OIDC_CLIENT_ID":  {"OIDC_CLIENT_ID": ""},
		"ADMIN_PASSWORD":  {"AUTH_MODE": "local"},
		"OIDC_ACCESS":     {"OIDC_ACCESS": "everybody"},
	} {
		t.Run("missing "+name, func(t *testing.T) {
			if _, err := load(t, env); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestAccountProperties(t *testing.T) {
	byRoles := Config{AuthMode: "oidc", OIDCAccess: AccessByRoles}
	if got := strings.Join(byRoles.OIDCScopes(), " "); got != "openid profile email roles" {
		t.Fatalf("scopes = %q", got)
	}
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
		if props := cfg.AccountProperties(); props.Admit != nil || props.AutoEnableNewUsers || len(cfg.OIDCScopes()) != 3 {
			t.Errorf("%+v: %+v", cfg, props)
		}
	}
}
