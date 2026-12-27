package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pm6422/luix-go/account"
	luixauth "github.com/pm6422/luix-go/auth"
	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-go/ntfy"
	"github.com/pm6422/luix-go/postgres"
	"github.com/pm6422/luix-go/session"
	scheduler "github.com/pm6422/luix-scheduler"
	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/api"
	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/config"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/engine"
	"github.com/pm6422/luix-scheduler/internal/executor"
	"github.com/pm6422/luix-scheduler/internal/model"
	"github.com/pm6422/luix-scheduler/internal/service"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// stack is the whole application on a real database, with a signed-in admin.
type stack struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	router  http.Handler
	do      func(method, target, body string) *httptest.ResponseRecorder
}

func newStack(t *testing.T) stack {
	t.Helper()
	ctx := context.Background()
	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("luix_scheduler_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		_ = pgContainer.Terminate(context.Background())
	})

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	// Run migrations twice to verify idempotency.
	if err := postgres.Migrate(ctx, pool, scheduler.Migrations); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := postgres.Migrate(ctx, pool, scheduler.Migrations); err != nil {
		t.Fatalf("second Migrate (idempotency): %v", err)
	}

	cfg := config.Config{
		AuthMode:               "local",
		AdminUsername:          "admin",
		AdminPassword:          "super-secret-pass",
		AppURL:                 "http://localhost:3005",
		EncryptionKey:          "LuixSchedulerDevMasterKey2026!!",
		SessionCookieName:      "LUIX_SCHEDULER_SESSION",
		SessionLifetime:        30 * 24 * time.Hour,
		DefaultTimeoutSec:      30,
		ExecutionRetentionDays: 30,
	}

	queries := db.New(pool)
	aesCrypto := crypto.MustStandard(cfg.EncryptionKey)
	alerter := alert.NewNtfyAlerter(ntfy.NewClient("", ""))
	dispatcher := alert.NewDispatcher(alert.NewSQLChannelStore(queries), aesCrypto, alerter, cfg.AppURL)
	oauth2Mgr := auth.NewOAuth2TokenManager()
	resolver := auth.NewCredentialResolver(aesCrypto, oauth2Mgr)
	sshFactory := executor.NewSSHSessionFactory(cfg)
	lockMgr := engine.NewLockManager()
	runner := engine.NewRunner(queries, lockMgr, resolver, dispatcher, cfg.AppURL, []executor.JobExecutor{
		executor.NewHTTPExecutor(30),
		executor.NewSSHExecutor(queries, resolver, sshFactory, aesCrypto, cfg),
	})
	registry := engine.NewRegistry(queries, runner, lockMgr)
	t.Cleanup(func() {
		registry.Stop()
		runner.Shutdown(10 * time.Second)
	})

	acctStore := account.NewPGXStore(pool)
	acctSvc := account.NewService(acctStore, account.Properties{
		AdminRole:      account.DefaultAdminRole,
		DefaultRole:    account.DefaultViewerRole,
		AvailableRoles: []string{account.DefaultAdminRole, account.DefaultViewerRole},
		SingleRole:     true,
	})
	sm := session.NewPGXManager(pool, session.Config{
		CookieName: cfg.SessionCookieName,
		Lifetime:   cfg.SessionLifetime,
	})

	router := api.NewRouter(api.Deps{
		SessionManager: sm,
		AccountService: acctSvc,
		AccountHandler: account.NewHandler(acctSvc, luixauth.UserFromRequest),
		LocalAuth:      newLocalAuth(t, cfg, sm, acctSvc),
		JobHandler:     api.NewJobHandler(service.NewJobService(queries, registry, cfg.SSHTimeoutLimit())),
		CredHandler:    api.NewCredentialHandler(service.NewCredentialService(queries, resolver, oauth2Mgr, sshFactory)),
		VarHandler:     api.NewVariableHandler(service.NewVariableService(queries, aesCrypto)),
		AlertHandler:   api.NewAlertHandler(service.NewAlertChannelService(queries, aesCrypto, alerter, cfg.AppURL)),
		LogHandler:     api.NewLogHandler(service.NewExecutionService(queries, 30)),
		DashHandler:    api.NewDashboardHandler(service.NewDashboardService(queries, registry)),
		Callback:       api.NewCallbackHandler(service.NewAsyncCallbackService(queries, lockMgr, dispatcher)),
		StaticDir:      t.TempDir(),
	})

	// Local login sets persistent LUIX_SCHEDULER_SESSION cookie in Postgres `sessions` table
	loginBody := `{"username":"admin","password":"super-secret-pass"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/open-api/auth/login", bytes.NewBufferString(loginBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("local login failed: %d %s", rec.Code, rec.Body.String())
	}
	var sessionCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "LUIX_SCHEDULER_SESSION" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatal("missing LUIX_SCHEDULER_SESSION cookie")
	}

	var sessionRows int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&sessionRows); err != nil || sessionRows != 1 {
		t.Fatalf("expected 1 persisted row in sessions table, got %d (err=%v)", sessionRows, err)
	}

	doAuth := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, bytes.NewBufferString(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		r.AddCookie(sessionCookie)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}

	return stack{pool, queries, router, doAuth}
}

func TestFullStackWithPostgres(t *testing.T) {
	ctx := context.Background()
	st := newStack(t)
	pool, queries, router, doAuth := st.pool, st.queries, st.router, st.do

	// 1. Unauthenticated /open-api/accounts/user -> isAuthenticated false, /api/jobs -> 401
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/open-api/accounts/user", nil))
	if rec.Code != http.StatusOK || string(bytes.TrimSpace(rec.Body.Bytes())) != `{"isAuthenticated":false}` {
		t.Fatalf("expected a guest as current user, got %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/jobs", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/jobs unauthenticated, got %d", rec.Code)
	}

	// 2. Empty lists serialize as [] (never null)
	if w := doAuth(http.MethodGet, "/api/jobs", ""); w.Code != 200 || string(bytes.TrimSpace(w.Body.Bytes())) != "[]" {
		t.Fatalf("expected [] from /api/jobs, got %d %s", w.Code, w.Body.String())
	}

	// 4. Create credential (encrypted with AES-256-GCM)
	credPayload := `{"name":"svc-key","authType":"API_KEY","headerName":"X-API-Key","apiKey":"sk_secret_12345"}`
	if w := doAuth(http.MethodPost, "/api/credentials", credPayload); w.Code != 200 {
		t.Fatalf("create credential failed: %d %s", w.Code, w.Body.String())
	}
	credsResp := doAuth(http.MethodGet, "/api/credentials", "")
	var creds []service.CredentialView
	if err := json.Unmarshal(credsResp.Body.Bytes(), &creds); err != nil || len(creds) != 1 {
		t.Fatalf("list credentials failed: %s (err=%v)", credsResp.Body.String(), err)
	}
	credID := creds[0].ID

	// 5. Create job & verify dashboard stats + cron preview + live trigger + delete
	jobPayload := `{"name":"billing-sync","projectGroup":"billing","enabled":true,"scheduleType":"CRON","cronExpr":"0 0 9 * * *","timezone":"UTC","executorType":"HTTP","httpUrl":"https://example.com/hook","httpMethod":"POST","credentialId":"` + credID + `","executionMode":"SYNC","timeoutSec":30,"maxRetries":0,"retryBackoffSec":5,"concurrencyPolicy":"FORBID"}`
	if w := doAuth(http.MethodPost, "/api/jobs", jobPayload); w.Code != 200 {
		t.Fatalf("create job failed: %d %s", w.Code, w.Body.String())
	}
	dashResp := doAuth(http.MethodGet, "/api/dashboard", "")
	var dash service.DashboardStats
	if err := json.Unmarshal(dashResp.Body.Bytes(), &dash); err != nil || dash.TotalJobs != 1 || dash.EnabledJobs != 1 {
		t.Fatalf("unexpected dashboard stats: %s (err=%v)", dashResp.Body.String(), err)
	}
	if w := doAuth(http.MethodPost, "/api/jobs/cron-preview", `{"cronExpr":"0 0/5 * * * *","timezone":"Asia/Shanghai"}`); w.Code != 200 {
		t.Fatalf("cron preview failed: %d %s", w.Code, w.Body.String())
	}

	// 5b. Jobs that could not run as configured are rejected
	sshCredResp := doAuth(http.MethodPost, "/api/credentials", `{"name":"ssh-pass","authType":"SSH_PASSWORD","username":"root","password":"pass"}`)
	if sshCredResp.Code != 200 {
		t.Fatalf("create SSH credential failed: %d %s", sshCredResp.Code, sshCredResp.Body.String())
	}
	var sshCredID string
	if err := pool.QueryRow(ctx, `SELECT id FROM auth_credential WHERE name = 'ssh-pass'`).Scan(&sshCredID); err != nil {
		t.Fatal(err)
	}
	const common = `"projectGroup":"billing","enabled":true,"scheduleType":"CRON","cronExpr":"0 0 9 * * *","timezone":"UTC"`
	httpJob := `{"name":"h",` + common + `,"executorType":"HTTP","httpUrl":"https://example.com","timeoutSec":3600,`
	sshJob := `{"name":"s",` + common + `,"executorType":"SSH_SHELL","sshHost":"h","sshCommand":"ls",`
	for _, c := range []struct{ body, want string }{
		{httpJob + `"credentialId":"` + sshCredID + `"}`, "HTTP jobs cannot use an SSH credential"},
		{httpJob + `"credentialId":"nope"}`, "Credential not found"},
		{httpJob + `"httpExpectedStatus":"2xx"}`, "invalid expected HTTP status '2xx'"},
		{sshJob + `"credentialId":"` + credID + `","timeoutSec":30}`, "SSH_SHELL requires"},
		{sshJob + `"credentialId":"` + sshCredID + `","timeoutSec":601}`, "at most 600 seconds"},
		{httpJob + `"httpExpectedStatus":"200-204, 404"}`, ""},
		{sshJob + `"credentialId":"` + sshCredID + `","timeoutSec":600}`, ""},
	} {
		w := doAuth(http.MethodPost, "/api/jobs", c.body)
		if c.want == "" && w.Code != 200 || c.want != "" && (w.Code != 400 || !strings.Contains(w.Body.String(), c.want)) {
			t.Errorf("%s: got %d %s, want %q", c.body, w.Code, w.Body.String(), c.want)
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM job_definition WHERE name IN ('h', 's')`); err != nil {
		t.Fatal(err)
	}

	// 6. Alert channel create + toggle + delete
	alertPayload := `{"name":"ops-ntfy","enabled":true,"failThreshold":2,"serverUrl":"https://ntfy.sh","topic":"luix-test","token":"tk_abc123456","priority":4,"notifyFailed":true,"notifyTimeout":true,"notifyRecovered":true,"projectGroupsText":"billing"}`
	if w := doAuth(http.MethodPost, "/api/alerts", alertPayload); w.Code != 200 {
		t.Fatalf("create alert failed: %d %s", w.Code, w.Body.String())
	}
	alertsResp := doAuth(http.MethodGet, "/api/alerts", "")
	var alerts []service.AlertChannelView
	if err := json.Unmarshal(alertsResp.Body.Bytes(), &alerts); err != nil || len(alerts) != 1 || alerts[0].MaskedToken == nil {
		t.Fatalf("list alerts unexpected: %s (err=%v)", alertsResp.Body.String(), err)
	}
	if w := doAuth(http.MethodPost, "/api/alerts/"+alerts[0].ID+"/toggle", ""); w.Code != 200 {
		t.Fatalf("toggle alert failed: %d %s", w.Code, w.Body.String())
	}

	// 7. Timezones catalog returns dictCode / dictName array
	if w := doAuth(http.MethodGet, "/api/accounts/all-supported-time-zones", ""); w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"dictCode"`)) {
		t.Fatalf("unexpected timezones response: %d %s", w.Code, w.Body.String())
	}

	// 8. Admin user list + self-delete guard
	usersResp := doAuth(http.MethodGet, "/api/users", "")
	var users []account.UserSummary
	if err := json.Unmarshal(usersResp.Body.Bytes(), &users); err != nil || len(users) != 1 {
		t.Fatalf("list users unexpected: %s (err=%v)", usersResp.Body.String(), err)
	}
	if w := doAuth(http.MethodDelete, "/api/users/"+users[0].ID, ""); w.Code != 400 || !bytes.Contains(w.Body.Bytes(), []byte("CANNOT_DELETE_SELF")) {
		t.Fatalf("expected CANNOT_DELETE_SELF, got %d %s", w.Code, w.Body.String())
	}

	// 9. Async callback endpoint end-to-end
	jobsResp := doAuth(http.MethodGet, "/api/jobs", "")
	var jobs []map[string]any
	_ = json.Unmarshal(jobsResp.Body.Bytes(), &jobs)
	jobID := jobs[0]["job"].(map[string]any)["id"].(string)

	rawTok := engine.GenerateCallbackToken()
	tokHash := engine.HashCallbackToken(rawTok)
	cbHash := model.PgText(tokHash)
	_, err := queries.CreateExecution(ctx, db.CreateExecutionParams{
		ID:                "run-cb-1",
		JobID:             jobID,
		TriggerType:       "MANUAL",
		Status:            "RUNNING",
		Attempt:           1,
		CallbackTokenHash: cbHash,
		StartedAt:         time.Now().UTC().Add(-2 * time.Second),
	})
	if err != nil {
		t.Fatalf("insert running execution: %v", err)
	}
	cbReq := httptest.NewRequest(http.MethodPost, "/api/callbacks/run-cb-1", bytes.NewBufferString(`{"status":"SUCCEEDED","message":"done"}`))
	cbReq.Header.Set("Content-Type", "application/json")
	cbReq.Header.Set("X-Job-Callback-Token", rawTok)
	cbRec := httptest.NewRecorder()
	router.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusOK || !bytes.Contains(cbRec.Body.Bytes(), []byte(`"SUCCEEDED"`)) {
		t.Fatalf("async callback failed: %d %s", cbRec.Code, cbRec.Body.String())
	}
}
