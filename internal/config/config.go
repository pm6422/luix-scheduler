package config

import (
	"strings"
	"time"

	"github.com/pm6422/luix-go/account"
	"github.com/pm6422/luix-go/env"
	"github.com/pm6422/luix-go/postgres"
)

// AppName is shown in the startup summary.
const AppName = "Luix Scheduler"

// Roles at the identity provider that allow signing in when OIDC_ACCESS=roles.
const (
	AdminRole  = "luix-scheduler:admin"
	ViewerRole = "luix-scheduler:viewer"
)

// Values of OIDC_ACCESS.
const (
	AccessByRoles    = "roles"    // the identity provider decides, through AdminRole and ViewerRole
	AccessByApproval = "approval" // an administrator enables new users in the application
)

// Config holds all runtime settings, read from environment variables.
type Config struct {
	ServerPort int
	Profile    string
	LogLevel   string
	StaticDir  string

	DatabaseURL string

	AppURL        string
	EncryptionKey string

	AuthMode      string // "oidc" or "local"
	AdminUsername string
	AdminPassword string

	OIDCIssuerURI    string
	OIDCClientID     string
	OIDCClientSecret string
	OIDCRedirectURI  string
	OIDCAccess       string // AccessByRoles or AccessByApproval

	SessionCookieName string
	SessionLifetime   time.Duration
	SessionSecure     *bool // nil = auto per-request based on incoming HTTPS / proxy headers

	DefaultTimeoutSec      int
	ExecutionRetentionDays int

	ShellAllowedHosts  []string
	ShellMaxTimeoutSec int
	ShellMaxOutputByte int

	DevViteEnabled bool
	DevViteDir     string
	DevVitePort    int
}

// IsLocalAuth reports whether standalone local admin authentication is enabled.
func (c Config) IsLocalAuth() bool {
	return strings.EqualFold(strings.TrimSpace(c.AuthMode), "local")
}

// RolesManaged reports whether the identity provider assigns the roles.
func (c Config) RolesManaged() bool {
	return !c.IsLocalAuth() && c.OIDCAccess == AccessByRoles
}

// OIDCScopes returns the scopes requested at sign-in.
func (c Config) OIDCScopes() []string {
	scopes := []string{"openid", "profile", "email"}
	if c.RolesManaged() {
		scopes = append(scopes, "roles")
	}
	return scopes
}

// AccountProperties returns the rules for who may sign in and with which role.
func (c Config) AccountProperties() account.Properties {
	props := account.Properties{
		AdminRole:      account.DefaultAdminRole,
		DefaultRole:    account.DefaultViewerRole,
		AvailableRoles: []string{account.DefaultAdminRole, account.DefaultViewerRole},
		SingleRole:     true,
	}
	if c.RolesManaged() {
		props.Admit = account.AdmitRoles(map[string]string{
			AdminRole:  account.DefaultAdminRole,
			ViewerRole: account.DefaultViewerRole,
		})
	}
	return props
}

// SSHTimeoutLimit is the longest time an SSH job may take, in seconds.
func (c Config) SSHTimeoutLimit() int {
	if c.ShellMaxTimeoutSec <= 0 {
		return 600
	}
	return c.ShellMaxTimeoutSec
}

// Load reads environment variables (plus optional local .env file) into Config. It reports every
// problem at once.
func Load() (Config, error) {
	e := env.Load()
	const callbackPath = "/login/oauth2/code/passport"
	profile := e.String("APP_ENV", "dev")
	prod := profile == "prod"
	defaultAppURL, defaultKey := "http://localhost:3006", "LuixSchedulerDevMasterKey2026!!"
	if prod {
		defaultAppURL, defaultKey = "", "" // both are required
	}

	cfg := Config{
		ServerPort:             e.Int("SERVER_PORT", 3005, 1, 65535),
		Profile:                profile,
		LogLevel:               e.String("LOG_LEVEL", "info"),
		StaticDir:              e.String("STATIC_DIR", "./static"),
		DatabaseURL:            postgres.URL(e, "luix_scheduler"),
		AppURL:                 e.Origin("APP_URL", defaultAppURL),
		EncryptionKey:          e.Secret("APP_SECRET_KEY", defaultKey),
		AuthMode:               e.OneOf("AUTH_MODE", "oidc", "oidc", "local"),
		AdminUsername:          e.String("ADMIN_USERNAME", "admin"),
		AdminPassword:          e.Secret("ADMIN_PASSWORD", ""),
		OIDCIssuerURI:          e.String("OIDC_ISSUER_URI", ""),
		OIDCClientID:           e.String("OIDC_CLIENT_ID", ""),
		OIDCClientSecret:       e.String("OIDC_CLIENT_SECRET", ""),
		OIDCAccess:             e.OneOf("OIDC_ACCESS", AccessByRoles, AccessByRoles, AccessByApproval),
		SessionCookieName:      e.String("SESSION_COOKIE_NAME", "LUIX_SCHEDULER_SESSION"),
		SessionLifetime:        time.Duration(e.Int("SESSION_TIMEOUT_DAYS", 30, 1, 3650)) * 24 * time.Hour,
		DefaultTimeoutSec:      e.Int("ENGINE_DEFAULT_TIMEOUT_SEC", 30, 1, 24*60*60),
		ExecutionRetentionDays: e.Int("EXECUTION_RETENTION_DAYS", 30, 0, 3650), // 0 keeps everything
		ShellAllowedHosts:      e.List("SHELL_ALLOWED_HOSTS", ""),
		ShellMaxTimeoutSec:     e.Int("SHELL_MAX_TIMEOUT_SEC", 600, 1, 7*24*60*60),
		ShellMaxOutputByte:     e.Int("SHELL_MAX_OUTPUT_BYTES", 16384, 1024, 10<<20),
		DevViteEnabled:         e.Bool("DEV_VITE_ENABLED", !prod),
		DevViteDir:             e.String("DEV_VITE_DIR", "luix-scheduler-ui"),
		DevVitePort:            e.Int("DEV_VITE_PORT", 3006, 1, 65535),
	}
	cfg.OIDCRedirectURI = cfg.AppURL + callbackPath
	if !prod && e.String("APP_URL", "") == "" {
		cfg.OIDCRedirectURI = "http://localhost:3005" + callbackPath
	}
	if e.String("SESSION_COOKIE_SECURE", "") != "" {
		secure := e.Bool("SESSION_COOKIE_SECURE", false)
		cfg.SessionSecure = &secure
	}

	if cfg.EncryptionKey == "" {
		e.Problem("APP_SECRET_KEY is required")
	}
	if cfg.IsLocalAuth() {
		if cfg.AdminPassword == "" {
			e.Problem("ADMIN_PASSWORD is required when AUTH_MODE=local")
		}
	} else if cfg.OIDCIssuerURI == "" || cfg.OIDCClientID == "" || cfg.OIDCClientSecret == "" {
		e.Problem("OIDC_ISSUER_URI, OIDC_CLIENT_ID and OIDC_CLIENT_SECRET are required when AUTH_MODE=oidc")
	}
	return cfg, e.Err()
}
