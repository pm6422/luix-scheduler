package engine_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-go/ntfy"
	"github.com/pm6422/luix-go/postgres"
	scheduler "github.com/pm6422/luix-scheduler"
	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/engine"
	"github.com/pm6422/luix-scheduler/internal/executor"
	"github.com/pm6422/luix-scheduler/internal/model"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// fakeExecutor runs run() for every attempt and reports each start.
type fakeExecutor struct {
	started chan struct{}
	run     func(ctx context.Context) executor.ExecutionResult
}

func (f *fakeExecutor) Type() string { return "HTTP" }

func (f *fakeExecutor) Execute(ctx context.Context, _ executor.ExecutionContext) executor.ExecutionResult {
	f.started <- struct{}{}
	return f.run(ctx)
}

func untilCancelled(ctx context.Context) executor.ExecutionResult {
	<-ctx.Done()
	return executor.Failed(nil, "", "cancelled", true)
}

func TestShutdownAndRestart(t *testing.T) {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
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

	saveJob := func(t *testing.T, id, mode string) {
		t.Helper()
		now := time.Now().UTC()
		interval := int32(3600)
		if _, err := queries.CreateJob(ctx, db.CreateJobParams{
			ID: id, ProjectGroup: "test", Name: id, Enabled: true,
			ScheduleType: "FIXED_RATE", IntervalSec: &interval, Timezone: "UTC",
			ExecutorType: "HTTP", TargetConfig: "{}", ExecutionMode: mode, TimeoutSec: 60,
			MaxRetries: 3, RetryBackoffSec: 60, ConcurrencyPolicy: "FORBID",
			ConsecutiveFailures: 2, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	newRunner := func(run func(context.Context) executor.ExecutionResult) (*engine.Runner, *fakeExecutor) {
		fake := &fakeExecutor{started: make(chan struct{}, 10), run: run}
		dispatcher := alert.NewDispatcher(alert.NewSQLChannelStore(queries),
			crypto.MustStandard("LuixSchedulerDevMasterKey2026!!"), alert.NewNtfyAlerter(ntfy.NewClient("", "")), "")
		return engine.NewRunner(queries, engine.NewLockManager(), nil, dispatcher, "", []executor.JobExecutor{fake}), fake
	}
	check := func(t *testing.T, jobID, runID, status string, failures int32) db.JobExecution {
		t.Helper()
		exec, err := queries.GetExecutionByID(ctx, runID)
		if err != nil {
			t.Fatal(err)
		}
		if exec.Status != status || (status != "RUNNING") != (exec.FinishedAt != nil) {
			t.Fatalf("execution = %s (finished %v), want %s", exec.Status, exec.FinishedAt, status)
		}
		job, err := queries.GetJobByID(ctx, jobID)
		if err != nil {
			t.Fatal(err)
		}
		if job.ConsecutiveFailures != failures {
			t.Fatalf("consecutive failures = %d, want %d", job.ConsecutiveFailures, failures)
		}
		return exec
	}

	t.Run("waits for a job that finishes in time", func(t *testing.T) {
		saveJob(t, "quick", "SYNC")
		runner, fake := newRunner(func(context.Context) executor.ExecutionResult {
			time.Sleep(200 * time.Millisecond)
			return executor.Succeeded(nil, "")
		})
		runID := runner.TriggerAsync("quick", "MANUAL")
		<-fake.started
		runner.Shutdown(10 * time.Second)
		check(t, "quick", runID, "SUCCEEDED", 0)
	})

	t.Run("records a long sync job as interrupted without retrying", func(t *testing.T) {
		saveJob(t, "long", "SYNC")
		runner, fake := newRunner(untilCancelled)
		runID := runner.TriggerAsync("long", "MANUAL")
		<-fake.started
		runner.Shutdown(50 * time.Millisecond)
		exec := check(t, "long", runID, "FAILED", 2)
		if exec.ErrorMessage == nil || !strings.HasPrefix(*exec.ErrorMessage, "Interrupted by scheduler restart") {
			t.Fatalf("error message = %v", exec.ErrorMessage)
		}
		if len(fake.started) != 0 {
			t.Fatal("interrupted job was retried")
		}
	})

	t.Run("keeps an async job open for its callback", func(t *testing.T) {
		saveJob(t, "async", "ASYNC_CALLBACK")
		runner, fake := newRunner(untilCancelled)
		runID := runner.TriggerAsync("async", "MANUAL")
		<-fake.started
		runner.Shutdown(50 * time.Millisecond)
		if exec := check(t, "async", runID, "RUNNING", 2); !exec.CallbackTokenHash.Valid {
			t.Fatal("callback token was dropped")
		}
	})

	t.Run("ends a retry backoff at once and ignores later triggers", func(t *testing.T) {
		saveJob(t, "backoff", "SYNC")
		runner, fake := newRunner(func(context.Context) executor.ExecutionResult {
			return executor.Failed(nil, "", "boom", true)
		})
		runID := runner.TriggerAsync("backoff", "MANUAL")
		<-fake.started
		begin := time.Now()
		runner.Shutdown(10 * time.Second)
		if took := time.Since(begin); took > 5*time.Second {
			t.Fatalf("shutdown took %s", took)
		}
		exec := check(t, "backoff", runID, "FAILED", 3)
		if exec.ErrorMessage == nil || *exec.ErrorMessage != "boom" {
			t.Fatalf("error message = %v", exec.ErrorMessage)
		}
		late := runner.TriggerAsync("backoff", "MANUAL")
		time.Sleep(100 * time.Millisecond)
		if _, err := queries.GetExecutionByID(ctx, late); err == nil || len(fake.started) != 0 {
			t.Fatal("job ran after shutdown")
		}
	})

	t.Run("startup fails leftover sync runs only", func(t *testing.T) {
		saveJob(t, "killed", "SYNC")
		for id, token := range map[string]string{"left-sync": "", "left-async": "hash"} {
			if _, err := queries.CreateExecution(ctx, db.CreateExecutionParams{
				ID: id, JobID: "killed", TriggerType: "SCHEDULED", Status: "RUNNING", Attempt: 1,
				CallbackTokenHash: model.PgText(token), StartedAt: time.Now().UTC(),
			}); err != nil {
				t.Fatal(err)
			}
		}
		runner, _ := newRunner(untilCancelled)
		if err := runner.RecoverInterrupted(ctx); err != nil {
			t.Fatal(err)
		}
		check(t, "killed", "left-sync", "FAILED", 2)
		check(t, "killed", "left-async", "RUNNING", 2)
	})
}
