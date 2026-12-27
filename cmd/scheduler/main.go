package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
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
	"github.com/pm6422/luix-go/web"
	scheduler "github.com/pm6422/luix-scheduler"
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
	requestGrace = 2 * time.Second
	jobGrace     = 4 * time.Second
	alertGrace   = 2 * time.Second
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Configuration error: %v\n", err)
		os.Exit(1)
	}
	banner.InitLogger(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		slog.Error("Failed to run the server.", "err", err)
		os.Exit(1)
	}
	slog.Info("Stopped the server.")
}

// run serves and schedules until ctx ends or the HTTP server fails.
func run(ctx context.Context, cfg config.Config) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("invalid database URL: %w", err)
	}
	poolCfg.MaxConns = 10
	poolCfg.MinConns = 1
	if cfg.Profile == "prod" {
		poolCfg.MaxConns = 5
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping PostgreSQL: %w", err)
	}

	if err := db.Migrate(ctx, pool, scheduler.Migrations); err != nil {
		return fmt.Errorf("migrate the database: %w", err)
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
		slog.Error("Failed to mark interrupted executions.", "err", err)
	}
	if err := registry.Start(ctx); err != nil {
		return fmt.Errorf("start the scheduler registry: %w", err)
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
			return fmt.Errorf("initialize local sign-in: %w", err)
		}
		slog.Info("Signing in with the local administrator.", "adminUser", cfg.AdminUsername)
	} else {
		oidcHandler, err = luixauth.NewOIDCHandler(ctx, luixauth.OIDCConfig{
			IssuerURI:        cfg.OIDCIssuerURI,
			ClientID:         cfg.OIDCClientID,
			ClientSecret:     cfg.OIDCClientSecret,
			RedirectURI:      cfg.OIDCRedirectURI,
			AppURL:           cfg.AppURL,
			Scopes:           cfg.OIDCScopes(),
			FailureErrorCode: "authentication_failed",
			// Scheduled jobs must run even while the identity provider is down.
			LazyDiscovery: true,
		}, sessionMgr, acctSvc)
		if err != nil {
			return fmt.Errorf("initialize OIDC sign-in: %w", err)
		}
		slog.Info("Signing in with OIDC.", "issuer", cfg.OIDCIssuerURI, "access", cfg.OIDCAccess)
		oidcHandler.DiscoverInBackground(ctx)
	}

	jobSvc := service.NewJobService(queries, registry, cfg.SSHTimeoutLimit())
	credSvc := service.NewCredentialService(queries, credResolver, oauth2Mgr, sshFactory)
	varSvc := service.NewVariableService(queries, aesCrypto)
	alertSvc := service.NewAlertChannelService(queries, aesCrypto, ntfyAlerter, cfg.AppURL)
	execSvc := service.NewExecutionService(queries, cfg.ExecutionRetentionDays)
	dashSvc := service.NewDashboardService(queries, registry)
	callbackSvc := service.NewAsyncCallbackService(queries, lockMgr, alertDispatcher)

	handler := api.NewRouter(api.Deps{
		SessionManager:       sessionMgr,
		AdaptiveSecureCookie: cfg.SessionSecure == nil,
		AccountService:       acctSvc,
		AccountHandler:       acctHandler,
		LocalAuth:            localAuthHandler,
		OIDCHandler:          oidcHandler,
		OIDCOrigin:           web.Origin(cfg.OIDCIssuerURI),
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

	err = serve(ctx, cfg, handler, func() {
		stop()
		registry.Stop() // no new runs while the last requests are answered
	})
	runner.Shutdown(jobGrace)
	alertDispatcher.Wait(alertGrace)
	return err
}

// serve answers requests until ctx ends. It calls beforeStop first, then waits for the open requests.
func serve(ctx context.Context, cfg config.Config, handler http.Handler, beforeStop func()) error {
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.ServerPort))
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()

	banner.LogStartup(banner.StartupInfo{
		AppName: config.AppName, Port: cfg.ServerPort, Profiles: cfg.Profile,
		AuthMode: strings.ToUpper(cfg.AuthMode), LogLevel: cfg.LogLevel,
	})

	if cfg.Profile != "prod" && cfg.DevViteEnabled {
		vite := dev.NewViteLauncher(dev.ViteConfig{Enabled: true, Dir: cfg.DevViteDir, Port: cfg.DevVitePort})
		vite.Start()
		defer vite.Stop()
	}

	var serveErr error
	select {
	case err := <-failed:
		serveErr = fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
	}
	slog.Info("Stopping the server...")
	beforeStop()
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), requestGrace)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return errors.Join(serveErr, err)
	}
	return serveErr
}
