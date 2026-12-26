package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pm6422/luix-go/account"
	luixauth "github.com/pm6422/luix-go/auth"
	"github.com/pm6422/luix-go/banner"
	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-go/dev"
	"github.com/pm6422/luix-go/ntfy"
	"github.com/pm6422/luix-go/session"
	migrations "github.com/pm6422/luix-scheduler"
	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/api"
	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/config"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/engine"
	"github.com/pm6422/luix-scheduler/internal/executor"
	"github.com/pm6422/luix-scheduler/internal/service"
)

// Shutdown budget. Together with the runner's one-second flush this must stay below the ten
// seconds Docker allows before it kills the process.
const (
	httpGrace  = 2 * time.Second
	jobGrace   = 4 * time.Second
	alertGrace = 2 * time.Second
)

func oidcOrigin(issuerURI string) string {
	u, err := url.Parse(issuerURI)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Configuration error: %v\n", err)
		os.Exit(1)
	}
	banner.InitLogger(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		slog.Error("invalid database URL", "err", err)
		os.Exit(1)
	}
	poolCfg.MaxConns = 10
	poolCfg.MinConns = 1
	if cfg.Profile == "prod" {
		poolCfg.MaxConns = 5
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		slog.Error("failed to connect to PostgreSQL", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		slog.Error("PostgreSQL ping failed", "err", err)
		os.Exit(1)
	}

	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		slog.Error("database migration failed", "err", err)
		os.Exit(1)
	}

	queries := db.New(pool)
	aesCrypto := crypto.MustStandard(cfg.EncryptionKey)
	ntfyClient := ntfy.NewClient("", "")
	ntfyAlerter := alert.NewNtfyAlerter(ntfyClient)
	alertDispatcher := alert.NewDispatcher(alert.NewSQLChannelStore(queries), aesCrypto, ntfyAlerter, cfg.AppURL)

	oauth2Mgr := auth.NewOAuth2TokenManager()
	credResolver := auth.NewCredentialResolver(aesCrypto, oauth2Mgr)
	sshFactory := executor.NewSSHSessionFactory(cfg)
	httpExec := executor.NewHTTPExecutor(cfg.DefaultTimeoutSec)
	sshExec := executor.NewSSHExecutor(queries, credResolver, sshFactory, aesCrypto, cfg)

	lockMgr := engine.NewLockManager()
	runner := engine.NewRunner(queries, lockMgr, credResolver, alertDispatcher, cfg.AppURL, []executor.JobExecutor{httpExec, sshExec})
	registry := engine.NewRegistry(queries, runner, lockMgr)
	watchdog := engine.NewAsyncTimeoutWatchdog(queries, lockMgr, alertDispatcher, cfg.DefaultTimeoutSec)
	cleaner := engine.NewRetentionCleaner(queries, cfg.ExecutionRetentionDays)

	if err := runner.RecoverInterrupted(ctx); err != nil {
		slog.Error("failed to mark interrupted executions", "err", err)
	}
	if err := registry.Start(ctx); err != nil {
		slog.Error("failed to start scheduler registry", "err", err)
		os.Exit(1)
	}
	defer registry.Stop()

	watchdog.Start(ctx)
	cleaner.Start()
	defer cleaner.Stop()

	acctStore := account.NewPGXStore(pool)
	acctSvc := account.NewService(acctStore, cfg.AccountProperties())
	acctHandler := account.NewHandler(acctSvc, luixauth.UserFromRequest)

	forceSecure := cfg.SessionSecure != nil && *cfg.SessionSecure
	sessionMgr := session.NewPGXManager(pool, session.Config{
		CookieName:  cfg.SessionCookieName,
		Lifetime:    cfg.SessionLifetime,
		IdleTimeout: cfg.SessionLifetime,
		Secure:      forceSecure,
		SameSite:    http.SameSiteLaxMode,
	})

	var localAuthHandler *luixauth.LocalHandler
	var oidcHandler *luixauth.OIDCHandler
	if cfg.IsLocalAuth() {
		localAuthHandler, err = luixauth.NewLocalHandler(luixauth.LocalConfig{
			Username: cfg.AdminUsername,
			Password: cfg.AdminPassword,
		}, sessionMgr, acctSvc)
		if err != nil {
			slog.Error("failed to initialize local sign-in", "err", err)
			os.Exit(1)
		}
		slog.Info("authentication mode: LOCAL", "adminUser", cfg.AdminUsername)
	} else {
		oidcHandler, err = luixauth.NewOIDCHandler(ctx, luixauth.OIDCConfig{
			IssuerURI:    cfg.OIDCIssuerURI,
			ClientID:     cfg.OIDCClientID,
			ClientSecret: cfg.OIDCClientSecret,
			RedirectURI:  cfg.OIDCRedirectURI,
			AppURL:       cfg.AppURL,
			Scopes:       cfg.OIDCScopes(),
			// Scheduled jobs must run even while the identity provider is down.
			LazyDiscovery: true,
		}, sessionMgr, acctSvc)
		if err != nil {
			slog.Error("failed to initialize OIDC handler", "err", err)
			os.Exit(1)
		}
		slog.Info("authentication mode: OIDC", "issuer", cfg.OIDCIssuerURI, "access", cfg.OIDCAccess)
		go func() {
			if err := oidcHandler.Discover(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("OIDC provider unreachable; retrying at the next sign-in", "err", err)
			}
		}()
	}

	jobSvc := service.NewJobService(queries, registry, cfg.SSHTimeoutLimit())
	credSvc := service.NewCredentialService(queries, credResolver, oauth2Mgr, sshFactory)
	varSvc := service.NewVariableService(queries, aesCrypto)
	alertSvc := service.NewAlertChannelService(queries, aesCrypto, ntfyAlerter, cfg.AppURL)
	execSvc := service.NewExecutionService(queries, cfg.ExecutionRetentionDays)
	dashSvc := service.NewDashboardService(queries, registry)
	callbackSvc := service.NewAsyncCallbackService(queries, lockMgr, alertDispatcher)

	handler := api.NewRouter(api.RouterDeps{
		SessionManager:       sessionMgr,
		AdaptiveSecureCookie: cfg.SessionSecure == nil,
		AccountService:       acctSvc,
		AccountHandler:       acctHandler,
		LocalAuth:            localAuthHandler,
		OIDCHandler:          oidcHandler,
		OIDCOrigin:           oidcOrigin(cfg.OIDCIssuerURI),
		RolesManaged:         cfg.RolesManaged(),
		JobHandler:           api.NewJobHandler(jobSvc),
		CredHandler:          api.NewCredentialHandler(credSvc),
		VarHandler:           api.NewVariableHandler(varSvc),
		AlertHandler:         api.NewAlertHandler(alertSvc),
		LogHandler:           api.NewLogHandler(execSvc),
		DashHandler:          api.NewDashboardHandler(dashSvc),
		Callback:             api.NewCallbackHandler(callbackSvc),
		StaticDir:            cfg.StaticDir,
	})

	addr := fmt.Sprintf(":%d", cfg.ServerPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		slog.Error("failed to bind TCP listener", "addr", addr, "err", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server failed", "err", err)
			stop()
		}
	}()

	banner.LogStartup(banner.StartupInfo{
		AppName:  "luix-scheduler",
		Port:     cfg.ServerPort,
		Profiles: cfg.Profile,
		AuthMode: cfg.AuthMode,
		LogLevel: cfg.LogLevel,
	})

	if cfg.Profile != "prod" && cfg.DevViteEnabled {
		viteLauncher := dev.NewViteLauncher(dev.ViteConfig{
			Enabled: true,
			Dir:     cfg.DevViteDir,
			Port:    cfg.DevVitePort,
		})
		viteLauncher.Start()
		defer viteLauncher.Stop()
	}

	<-ctx.Done()
	slog.Info("shutting down Luix Scheduler...")
	registry.Stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), httpGrace)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	runner.Shutdown(jobGrace)
	alertDispatcher.Wait(alertGrace)
	slog.Info("shutdown complete.")
}
