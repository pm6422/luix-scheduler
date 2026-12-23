package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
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

// Load reads environment variables (plus optional local .env file) into Config.
func Load() (Config, error) {
	// Load optional .env without overriding already-exported env vars.
	_ = godotenv.Load(".env")

	profile := getEnv("APP_ENV", "dev")
	rawAppURL := strings.TrimSpace(os.Getenv("APP_URL"))
	defaultAppURL := "http://localhost:3005"
	if profile != "prod" {
		defaultAppURL = "http://localhost:3006"
	}
	appURL := strings.TrimRight(getEnv("APP_URL", defaultAppURL), "/")
	authMode := strings.ToLower(strings.TrimSpace(getEnv("AUTH_MODE", "oidc")))

	dsn := resolveDatabaseURL(profile)
	defaultEncKey := ""
	if profile != "prod" {
		defaultEncKey = "LuixSchedulerDevMasterKey2026!!"
	}
	encKey := getEnv("SCHEDULER_ENCRYPTION_KEY", defaultEncKey)
	if strings.TrimSpace(encKey) == "" {
		return Config{}, fmt.Errorf("SCHEDULER_ENCRYPTION_KEY is required")
	}

	redirectURI := strings.TrimSpace(getEnv("PASSPORT_REDIRECT_URI", ""))
	if redirectURI == "" {
		if rawAppURL == "" && profile != "prod" {
			redirectURI = "http://localhost:3005/login/oauth2/code/passport"
		} else {
			redirectURI = appURL + "/login/oauth2/code/passport"
		}
	}

	allowedRaw := strings.TrimSpace(getEnv("SHELL_ALLOWED_HOSTS", ""))
	allowedHosts := make([]string, 0)
	if allowedRaw != "" {
		for _, part := range strings.Split(allowedRaw, ",") {
			if h := strings.TrimSpace(part); h != "" {
				allowedHosts = append(allowedHosts, h)
			}
		}
	}

	sessionSecure := getOptionalBoolEnv("SESSION_COOKIE_SECURE")
	sessionDays := getIntEnv("SESSION_TIMEOUT_DAYS", 30)
	if sessionDays <= 0 {
		sessionDays = 30
	}

	cfg := Config{
		ServerPort:             getIntEnv("SERVER_PORT", 3005),
		Profile:                profile,
		LogLevel:               getEnv("LOG_LEVEL", "info"),
		StaticDir:              getEnv("STATIC_DIR", "./static"),
		DatabaseURL:            dsn,
		AppURL:                 appURL,
		EncryptionKey:          encKey,
		AuthMode:               authMode,
		AdminUsername:          getEnv("ADMIN_USERNAME", "admin"),
		AdminPassword:          getEnv("ADMIN_PASSWORD", ""),
		OIDCIssuerURI:          strings.TrimSpace(getEnv("PASSPORT_ISSUER_URI", "")),
		OIDCClientID:           strings.TrimSpace(getEnv("PASSPORT_CLIENT_ID", "")),
		OIDCClientSecret:       strings.TrimSpace(getEnv("PASSPORT_CLIENT_SECRET", "")),
		OIDCRedirectURI:        redirectURI,
		SessionCookieName:      getEnv("SESSION_COOKIE_NAME", "LUIX_SCHEDULER_SESSION"),
		SessionLifetime:        time.Duration(sessionDays) * 24 * time.Hour,
		SessionSecure:          sessionSecure,
		DefaultTimeoutSec:      getIntEnv("ENGINE_DEFAULT_TIMEOUT_SEC", 30),
		ExecutionRetentionDays: getIntEnv("EXECUTION_RETENTION_DAYS", 30),
		ShellAllowedHosts:      allowedHosts,
		ShellMaxTimeoutSec:     getIntEnv("SHELL_MAX_TIMEOUT_SEC", 600),
		ShellMaxOutputByte:     getIntEnv("SHELL_MAX_OUTPUT_BYTES", 16384),
		DevViteEnabled:         getBoolEnv("DEV_VITE_ENABLED", profile != "prod"),
		DevViteDir:             getEnv("DEV_VITE_DIR", "luix-scheduler-ui"),
		DevVitePort:            getIntEnv("DEV_VITE_PORT", 3006),
	}

	if cfg.IsLocalAuth() {
		if strings.TrimSpace(cfg.AdminPassword) == "" {
			return Config{}, fmt.Errorf("ADMIN_PASSWORD must be configured when AUTH_MODE=local")
		}
	} else {
		if cfg.OIDCIssuerURI == "" {
			return Config{}, fmt.Errorf("PASSPORT_ISSUER_URI must be configured when AUTH_MODE=oidc (or set AUTH_MODE=local for standalone mode)")
		}
		if cfg.OIDCClientID == "" {
			return Config{}, fmt.Errorf("PASSPORT_CLIENT_ID must be configured when AUTH_MODE=oidc (or set AUTH_MODE=local for standalone mode)")
		}
	}

	return cfg, nil
}

// resolveDatabaseURL uses DATABASE_URL when set, or else the POSTGRES_* variables.
func resolveDatabaseURL(profile string) string {
	if raw := strings.TrimSpace(os.Getenv("DATABASE_URL")); raw != "" {
		return raw
	}
	if legacy := legacyDatabaseURL(); legacy != "" {
		return legacy
	}
	user := getEnv("POSTGRES_USER", "postgres")
	pass := getEnv("POSTGRES_PASSWORD", "postgres")
	dbHost := getEnv("POSTGRES_HOST", "localhost")
	if profile != "prod" && dbHost == "postgres" && !inDocker() {
		dbHost = "localhost"
	}
	dbPort := getEnv("POSTGRES_PORT", "5432")
	dbName := getEnv("POSTGRES_DB", "luix_scheduler")
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, pass),
		Host:   dbHost + ":" + dbPort,
		Path:   "/" + dbName,
	}
	return u.String()
}

func inDocker() bool {
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

// legacyDatabaseURL reads the SPRING_DATASOURCE_* variables set by Compose files from before
// APP_ENV and POSTGRES_* were used.
// TODO: remove once no deployment sets SPRING_DATASOURCE_URL.
func legacyDatabaseURL() string {
	raw := strings.TrimSpace(os.Getenv("SPRING_DATASOURCE_URL"))
	if raw == "" {
		return ""
	}
	slog.Warn("SPRING_DATASOURCE_* is deprecated; update docker-compose.yml to use POSTGRES_* or DATABASE_URL")
	u, err := url.Parse(strings.TrimPrefix(raw, "jdbc:"))
	if err != nil {
		return raw
	}
	if u.User == nil {
		u.User = url.UserPassword(
			getEnv("SPRING_DATASOURCE_USERNAME", getEnv("POSTGRES_USER", "postgres")),
			getEnv("SPRING_DATASOURCE_PASSWORD", getEnv("POSTGRES_PASSWORD", "postgres")),
		)
	}
	q := u.Query()
	q.Del("stringtype")
	u.RawQuery = q.Encode()
	return u.String()
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

func getBoolEnv(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return b
}

func getOptionalBoolEnv(key string) *bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return nil
	}
	return &b
}
