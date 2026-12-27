package engine_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-go/ntfy"
	"github.com/pm6422/luix-go/postgres"
	scheduler "github.com/pm6422/luix-scheduler"
	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/config"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/engine"
	"github.com/pm6422/luix-scheduler/internal/executor"
	"github.com/pm6422/luix-scheduler/internal/model"
	"github.com/pm6422/luix-scheduler/internal/service"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"golang.org/x/crypto/ssh"
)

type funcExecutor func(executor.ExecutionContext) executor.ExecutionResult

func (funcExecutor) Type() string { return "HTTP" }
func (f funcExecutor) Execute(_ context.Context, e executor.ExecutionContext) executor.ExecutionResult {
	return f(e)
}

// startSSHServer runs commands named ok, fail (exit code 3) and hang; each prints "out".
// A command that evaluates its stdin prints that instead.
func startSSHServer(t *testing.T) int {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, nil }}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	serve := func(conn net.Conn) {
		_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(reqs)
		for newChan := range chans {
			ch, chReqs, err := newChan.Accept()
			if err != nil {
				return
			}
			for req := range chReqs {
				_ = req.Reply(req.Type == "exec", nil)
				command := string(req.Payload[4:])
				if strings.Contains(command, "eval") {
					script, _ := io.ReadAll(ch)
					_, _ = ch.Write(script)
				} else {
					_, _ = ch.Write([]byte("out"))
				}
				if command == "hang" {
					continue
				}
				code := byte(0)
				if command == "fail" {
					code = 3
				}
				_, _ = ch.SendRequest("exit-status", false, []byte{0, 0, 0, code})
				_ = ch.Close()
			}
		}
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestRunsAndSchedules(t *testing.T) {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("test"), tcpostgres.WithUsername("postgres"), tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies())
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool, scheduler.Migrations); err != nil {
		t.Fatal(err)
	}
	queries := db.New(pool)
	aes := crypto.MustStandard("LuixSchedulerDevMasterKey2026!!")
	resolver := auth.NewCredentialResolver(aes, auth.NewOAuth2TokenManager())
	dispatcher := alert.NewDispatcher(alert.NewSQLChannelStore(queries), aes, alert.NewNtfyAlerter(ntfy.NewClient("", "")), "")
	newRunner := func(locks *engine.LockManager, ex executor.JobExecutor) *engine.Runner {
		return engine.NewRunner(queries, locks, resolver, dispatcher, "", []executor.JobExecutor{ex})
	}
	createJob := func(t *testing.T, id string, change func(*db.CreateJobParams)) {
		t.Helper()
		now, interval := time.Now().UTC(), int32(3600)
		p := db.CreateJobParams{
			ID: id, ProjectGroup: "test", Name: id, Enabled: true,
			ScheduleType: "FIXED_RATE", IntervalSec: &interval, Timezone: "UTC",
			ExecutorType: "HTTP", TargetConfig: "{}", ExecutionMode: "SYNC", TimeoutSec: 1,
			RetryBackoffSec: 1, ConcurrencyPolicy: "FORBID", CreatedAt: now, UpdatedAt: now,
		}
		if change != nil {
			change(&p)
		}
		if _, err := queries.CreateJob(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	getJob := func(t *testing.T, id string) db.JobDefinition {
		t.Helper()
		job, err := queries.GetJobByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return job
	}
	getRun := func(t *testing.T, id string) db.JobExecution {
		t.Helper()
		exec, err := queries.GetExecutionByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return exec
	}

	// The callback may arrive before the request that started it returns, whatever that returns.
	for name, response := range map[string]executor.ExecutionResult{
		"accepted": executor.Accepted(202, "queued"),
		"timeout":  executor.Timeout("", "slow response"),
	} {
		t.Run("callback before response: "+name, func(t *testing.T) {
			createJob(t, "cb-"+name, func(p *db.CreateJobParams) { p.ExecutionMode = "ASYNC_CALLBACK"; p.MaxRetries = 2 })
			locks := engine.NewLockManager()
			callbacks := service.NewAsyncCallbackService(queries, locks, dispatcher)
			calls := 0
			newRunner(locks, funcExecutor(func(e executor.ExecutionContext) executor.ExecutionResult {
				calls++
				if _, err := callbacks.HandleCallback(ctx, e.RunID, e.CallbackToken, nil); err != nil {
					t.Error(err)
				}
				return response
			})).ExecuteSync(ctx, "cb-"+name, "run-"+name, "MANUAL")

			time.Sleep(1100 * time.Millisecond) // past the job's timeout
			if n, err := engine.NewAsyncTimeoutWatchdog(queries, locks, dispatcher, 30).ScanOnce(ctx); n != 0 || err != nil {
				t.Fatalf("watchdog timed out %d runs, err=%v", n, err)
			}
			exec := getRun(t, "run-"+name)
			if exec.Status != "SUCCEEDED" || calls != 1 || getJob(t, "cb-"+name).ConsecutiveFailures != 0 || locks.ActiveCount() != 0 {
				t.Fatalf("status=%s calls=%d locks=%d", exec.Status, calls, locks.ActiveCount())
			}
			if name == "accepted" && (exec.HttpStatus == nil || *exec.HttpStatus != 202) {
				t.Fatalf("HTTP status was lost: %v", exec.HttpStatus)
			}
		})
	}

	t.Run("callback after timeout is refused", func(t *testing.T) {
		createJob(t, "late", func(p *db.CreateJobParams) { p.ExecutionMode = "ASYNC_CALLBACK" })
		if _, err := queries.CreateExecution(ctx, db.CreateExecutionParams{ID: "run-late", JobID: "late", TriggerType: "MANUAL",
			Status: "RUNNING", Attempt: 1, CallbackTokenHash: model.PgText(engine.HashCallbackToken("tok")), StartedAt: time.Now().Add(-time.Minute)}); err != nil {
			t.Fatal(err)
		}
		locks := engine.NewLockManager()
		if n, err := engine.NewAsyncTimeoutWatchdog(queries, locks, dispatcher, 30).ScanOnce(ctx); n != 1 || err != nil {
			t.Fatalf("timed out %d runs, err=%v", n, err)
		}
		if _, err := service.NewAsyncCallbackService(queries, locks, dispatcher).HandleCallback(ctx, "run-late", "tok", nil); err == nil {
			t.Fatal("callback was accepted")
		}
		if getRun(t, "run-late").Status != "TIMEOUT" || getJob(t, "late").ConsecutiveFailures != 1 {
			t.Fatal("timeout was not recorded once")
		}
	})

	for name, body := range map[string]string{
		"chinese": strings.Repeat("中", 9000),
		"nul":     "a\x00b",
		"gbk":     "\xd6\xd0\xce\xc4",
	} {
		t.Run("saves any response body: "+name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()
			createJob(t, name, func(p *db.CreateJobParams) { p.TargetConfig = `{"url":"` + srv.URL + `"}`; p.TimeoutSec = 10 })
			newRunner(engine.NewLockManager(), executor.NewHTTPExecutor(30)).ExecuteSync(ctx, name, "run-"+name, "MANUAL")
			exec := getRun(t, "run-"+name)
			if exec.Status != "FAILED" || exec.ResponseSnippet == nil || getJob(t, name).ConsecutiveFailures != 1 {
				t.Fatalf("status=%s snippet=%v", exec.Status, exec.ResponseSnippet)
			}
			if name == "chinese" && *exec.ResponseSnippet != strings.Repeat("中", 4096)+"\n...[truncated]" {
				t.Fatalf("snippet was not cut at 4096 characters (%d bytes)", len(*exec.ResponseSnippet))
			}
		})
	}

	t.Run("HMAC signs what the server receives", func(t *testing.T) {
		encrypted, err := resolver.EncryptConfig(auth.CredentialConfig{Secret: "s3cret"})
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		if _, err := pool.Exec(ctx, `INSERT INTO auth_credential (id, name, auth_type, config_encrypted, created_at, updated_at)
			VALUES ('hmac', 'hmac', 'HMAC_SHA256', $1, $2, $2)`, encrypted, now); err != nil {
			t.Fatal(err)
		}
		for _, method := range []string{"POST", "GET"} {
			valid := false
			srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				body := make([]byte, 100)
				n, _ := r.Body.Read(body)
				payload := r.Header.Get(auth.HeaderTimestamp) + "." + r.Method + "." + r.RequestURI + "." + string(body[:n])
				valid = r.Header.Get(auth.HeaderSignature) == "sha256="+auth.ComputeHex("s3cret", payload)
			}))
			createJob(t, "hmac-"+method, func(p *db.CreateJobParams) {
				p.TargetConfig = `{"url":"` + srv.URL + `/a%20b?x=1&y=中","method":"` + method + `","body":"{}"}`
				p.CredentialID = pgtype.Text{String: "hmac", Valid: true}
			})
			newRunner(engine.NewLockManager(), executor.NewHTTPExecutor(30)).ExecuteSync(ctx, "hmac-"+method, "run-hmac-"+method, "MANUAL")
			srv.Close()
			if !valid {
				t.Errorf("%s: signature does not match the request", method)
			}
		}
	})

	t.Run("SSH commands", func(t *testing.T) {
		encrypted, err := resolver.EncryptConfig(auth.CredentialConfig{Username: "u", Password: "p"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO auth_credential (id, name, auth_type, config_encrypted, created_at, updated_at)
			VALUES ('ssh', 'ssh', 'SSH_PASSWORD', $1, $2, $2)`, encrypted, time.Now()); err != nil {
			t.Fatal(err)
		}
		port := startSSHServer(t)
		ex := executor.NewSSHExecutor(queries, resolver, executor.NewSSHSessionFactory(config.Config{}), aes, config.Config{})
		run := func(ctx context.Context, command string) executor.ExecutionResult {
			return ex.Execute(ctx, executor.ExecutionContext{Job: db.JobDefinition{
				TargetConfig: fmt.Sprintf(`{"host":"127.0.0.1","port":%d,"command":%q}`, port, command),
				CredentialID: pgtype.Text{String: "ssh", Valid: true}, TimeoutSec: 1,
			}})
		}
		cancelled, cancel := context.WithCancel(ctx)
		time.AfterFunc(200*time.Millisecond, cancel)
		for _, c := range []struct {
			ctx                    context.Context
			command, status, error string
			output                 bool
		}{
			{cancelled, "hang", "FAILED", "cancelled", true},
			{ctx, "ok", "SUCCEEDED", "", true},
			{ctx, "fail", "FAILED", "exited with code 3", true},
			{ctx, "hang", "TIMEOUT", "timed out after 1s", true},
		} {
			res := run(c.ctx, c.command)
			msg := model.StrVal(res.ErrorMessage)
			if res.Status != c.status || !strings.Contains(msg, c.error) || (model.StrVal(res.ResponseSnippet) == "out") != c.output {
				t.Errorf("%s: status=%s error=%q output=%q", c.command, res.Status, msg, model.StrVal(res.ResponseSnippet))
			}
		}
	})

	t.Run("SSH environment variables", func(t *testing.T) {
		save := func(id, value string, secret bool) {
			t.Helper()
			encrypted, err := aes.Encrypt(value)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := queries.UpsertVariable(ctx, db.UpsertVariableParams{ID: id, Name: id, IsSecret: secret, ValueEncrypted: encrypted, CreatedAt: time.Now(), UpdatedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}
		save("SECRET", "s3cret value", true)
		save("PLAIN", "visible", false)
		save("NUL", "a\x00b", false)
		port := startSSHServer(t)
		ex := executor.NewSSHExecutor(queries, resolver, executor.NewSSHSessionFactory(config.Config{}), aes, config.Config{})
		run := func(env string) executor.ExecutionResult {
			return ex.Execute(ctx, executor.ExecutionContext{Job: db.JobDefinition{
				TargetConfig: fmt.Sprintf(`{"host":"127.0.0.1","port":%d,"command":"echo $A","env":[%s]}`, port, env),
				CredentialID: pgtype.Text{String: "ssh", Valid: true}, TimeoutSec: 10,
			}})
		}
		res := run(`{"name":"A","source":"VARIABLE","variableId":"SECRET"},{"name":"B","source":"variable","variableId":"PLAIN"},{"name":"C","source":"INLINE","value":"x y"}`)
		// The server sends back the script it was given; the log must not show the secret.
		if out := model.StrVal(res.ResponseSnippet); res.Status != "SUCCEEDED" || strings.Contains(out, "s3cret") ||
			!strings.Contains(out, "export A='***'\nexport B='visible'\nexport C='x y'\necho $A\n") {
			t.Fatalf("status=%s error=%q output=%q", res.Status, model.StrVal(res.ErrorMessage), out)
		}
		for env, want := range map[string]string{
			`{"name":"A","source":"VARIABLE"}`:                     "missing variableId",
			`{"name":"A","source":"VARIABLE","variableId":"nope"}`: "variable not found: nope",
			`{"name":"A","source":"VARIABLE","variableId":"NUL"}`:  "NUL byte",
			`{"name":"A;rm","source":"INLINE","value":"x"}`:        "invalid environment variable name",
			`{"name":"A","source":"INLINE","value":"x\u0000"}`:     "NUL byte",
			`{"name":"A","source":"FILE"}`:                         "unsupported environment variable source",
		} {
			if res := run(env); res.Status != "FAILED" || !strings.Contains(model.StrVal(res.ErrorMessage), want) || res.ResponseSnippet != nil && *res.ResponseSnippet != "" {
				t.Errorf("%s: %s %q", env, res.Status, model.StrVal(res.ErrorMessage))
			}
		}
	})

	t.Run("startup schedules enabled jobs only", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `DELETE FROM job_definition`); err != nil {
			t.Fatal(err)
		}
		missed, broken := time.Now().Add(-time.Hour), pgtype.Text{String: "not a cron", Valid: true}
		createJob(t, "start-on", nil)
		createJob(t, "start-off", func(p *db.CreateJobParams) { p.Enabled = false })
		createJob(t, "start-missed", func(p *db.CreateJobParams) { p.ScheduleType = "ONCE"; p.NextRunAt = &missed })
		createJob(t, "a-broken", func(p *db.CreateJobParams) { p.ScheduleType = "CRON"; p.CronExpr = broken })
		locks, ran := engine.NewLockManager(), make(chan string, 1)
		runner := newRunner(locks, funcExecutor(func(e executor.ExecutionContext) executor.ExecutionResult {
			ran <- e.RunID
			return executor.Succeeded(nil, "")
		}))
		registry := engine.NewRegistry(queries, runner, locks)
		if err := registry.Start(ctx); err != nil {
			t.Fatal(err)
		}
		for id, want := range map[string]bool{"start-on": true, "start-off": false, "start-missed": false, "a-broken": false} {
			if registry.IsScheduled(id) != want {
				t.Errorf("%s: scheduled=%v", id, !want)
			}
		}
		if getJob(t, "start-missed").Enabled {
			t.Error("a missed ONCE job is still enabled")
		}
		runID := registry.TriggerNow("start-off") // running by hand works on a disabled job
		if got := <-ran; got != runID {
			t.Errorf("ran %s, want %s", got, runID)
		}
		runner.Shutdown(5 * time.Second)
		if getRun(t, runID).TriggerType != "MANUAL" || registry.RunningCount() != 0 {
			t.Error("the manual run was not recorded")
		}
		registry.Stop()
		if registry.IsScheduled("start-on") {
			t.Error("a timer survived Stop")
		}
	})

	t.Run("a run does not overwrite edits or revive deleted jobs", func(t *testing.T) {
		createJob(t, "edited", nil)
		newRunner(engine.NewLockManager(), funcExecutor(func(executor.ExecutionContext) executor.ExecutionResult {
			_, _ = pool.Exec(ctx, `UPDATE job_definition SET name = 'renamed' WHERE id = 'edited'`)
			return executor.Failed(nil, "", "boom", false)
		})).ExecuteSync(ctx, "edited", "run-edited", "MANUAL")
		if job := getJob(t, "edited"); job.Name != "renamed" || job.ConsecutiveFailures != 1 || job.LastRunAt == nil {
			t.Fatalf("job = %+v", job)
		}
		createJob(t, "deleted", nil)
		newRunner(engine.NewLockManager(), funcExecutor(func(executor.ExecutionContext) executor.ExecutionResult {
			_ = queries.DeleteJobByID(ctx, "deleted")
			return executor.Succeeded(nil, "")
		})).ExecuteSync(ctx, "deleted", "run-deleted", "MANUAL")
		if _, err := queries.GetJobByID(ctx, "deleted"); err == nil {
			t.Fatal("deleted job came back")
		}
	})

	t.Run("schedules", func(t *testing.T) {
		locks := engine.NewLockManager()
		slow := newRunner(locks, funcExecutor(func(executor.ExecutionContext) executor.ExecutionResult {
			time.Sleep(1500 * time.Millisecond)
			return executor.Succeeded(nil, "")
		}))
		registry := engine.NewRegistry(queries, slow, locks)
		defer registry.Stop()
		defer slow.Shutdown(5 * time.Second)
		jobs := service.NewJobService(queries, registry, 600)

		tomorrow := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Minute)
		createJob(t, "once", func(p *db.CreateJobParams) { p.ScheduleType = "ONCE"; p.NextRunAt = &tomorrow })
		for _, enabled := range []bool{false, true} {
			if _, err := jobs.ToggleEnabled(ctx, "once"); err != nil {
				t.Fatal(err)
			}
			if job := getJob(t, "once"); job.Enabled != enabled || job.NextRunAt == nil || !job.NextRunAt.Equal(tomorrow) || registry.IsScheduled("once") != enabled {
				t.Fatalf("enabled=%v nextRunAt=%v", job.Enabled, job.NextRunAt)
			}
		}

		soon := time.Now().Add(300 * time.Millisecond)
		createJob(t, "once-soon", func(p *db.CreateJobParams) { p.ScheduleType = "ONCE"; p.NextRunAt = &soon })
		two := int32(2)
		createJob(t, "rate", func(p *db.CreateJobParams) { p.IntervalSec = &two })
		for _, id := range []string{"once-soon", "rate"} {
			if err := registry.Reschedule(ctx, id); err != nil {
				t.Fatal(err)
			}
		}
		first := *getJob(t, "rate").NextRunAt
		time.Sleep(time.Until(first) + 300*time.Millisecond)
		// The slow run is still going; the next time counts from the trigger, not from its end.
		if next := *getJob(t, "rate").NextRunAt; next.Sub(first) < 1900*time.Millisecond || next.Sub(first) > 2200*time.Millisecond {
			t.Fatalf("next run is %s after the first", next.Sub(first))
		}
		if job := getJob(t, "once-soon"); job.Enabled || job.NextRunAt != nil || job.LastRunAt == nil || registry.IsScheduled("once-soon") {
			t.Fatalf("finished ONCE job: %+v", job)
		}
		if _, err := jobs.ToggleEnabled(ctx, "once-soon"); err == nil {
			t.Fatal("finished ONCE job was enabled again without a new time")
		}
		if err := jobs.Delete(ctx, "rate"); err != nil || registry.IsScheduled("rate") {
			t.Fatalf("deleted job is still scheduled, err=%v", err)
		}
	})
}
