package alert

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-go/ntfy"
	"github.com/pm6422/luix-scheduler/internal/db"
)

type fakeChannelStore struct {
	channels []db.AlertChannel
}

func (f *fakeChannelStore) ListEnabledByType(ctx context.Context, channelType string) ([]db.AlertChannel, error) {
	return f.channels, nil
}

func TestDispatcherThresholdEventsAndGroups(t *testing.T) {
	var received atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	aes := crypto.MustStandard("test-master-secret")
	enc := func(cfg NtfyConfig) string {
		b, _ := json.Marshal(cfg)
		s, err := aes.Encrypt(string(b))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	store := &fakeChannelStore{
		channels: []db.AlertChannel{
			{
				ID:            "1",
				Name:          "immediate",
				ChannelType:   "NTFY",
				Enabled:       true,
				FailThreshold: 1,
				ConfigEncrypted: enc(NtfyConfig{
					ServerURL:     srv.URL,
					Topic:         "ops",
					Priority:      4,
					NotifyEvents:  []string{EventFailed},
					ProjectGroups: []string{},
				}),
			},
			{
				ID:            "2",
				Name:          "strict-3",
				ChannelType:   "NTFY",
				Enabled:       true,
				FailThreshold: 3,
				ConfigEncrypted: enc(NtfyConfig{
					ServerURL:     srv.URL,
					Topic:         "ops-critical",
					Priority:      5,
					NotifyEvents:  []string{EventFailed, EventRecovered},
					ProjectGroups: []string{"billing"},
				}),
			},
		},
	}

	disp := NewDispatcher(store, aes, NewNtfyAlerter(ntfy.NewClient("", "")), "https://sched.example.com")
	job := db.JobDefinition{ID: "j1", Name: "sync", ProjectGroup: "billing"}
	failedExec := db.JobExecution{ID: "r1", JobID: "j1", Status: "FAILED"}

	if sent := disp.DispatchSync(context.Background(), job, failedExec, 2); sent != 1 {
		t.Fatalf("expected 1 alert at 2 failures, got %d", sent)
	}
	if sent := disp.DispatchSync(context.Background(), job, failedExec, 3); sent != 2 {
		t.Fatalf("expected 2 alerts at 3 failures, got %d", sent)
	}
	if sent := disp.DispatchSync(context.Background(), db.JobDefinition{ID: "j2", Name: "other", ProjectGroup: "analytics"}, failedExec, 3); sent != 1 {
		t.Fatalf("expected 1 alert for non-matching group, got %d", sent)
	}

	recovExec := db.JobExecution{ID: "r2", JobID: "j1", Status: "SUCCEEDED"}
	if sent := disp.DispatchRecoveredSync(context.Background(), job, recovExec, 3); sent != 1 {
		t.Fatalf("expected 1 recovery alert, got %d", sent)
	}
	if received.Load() != 5 {
		t.Fatalf("total HTTP calls = %d, want 5", received.Load())
	}
}

func TestAlertMessages(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		got = nil
		_ = json.NewDecoder(r.Body).Decode(&got)
	}))
	defer srv.Close()
	aes := crypto.MustStandard("test-master-secret")
	config, err := aes.Encrypt(`{"serverUrl":"` + srv.URL + `","topic":"ops","priority":5,"notifyEvents":["FAILED","TIMEOUT","RECOVERED"]}`)
	if err != nil {
		t.Fatal(err)
	}
	disp := NewDispatcher(&fakeChannelStore{channels: []db.AlertChannel{
		{Name: "unreadable", ConfigEncrypted: "broken"}, // must not keep the others from being used
		{Name: "ops", ConfigEncrypted: config},
	}}, aes, NewNtfyAlerter(nil), "https://sched.example.com/")

	job := db.JobDefinition{Name: "sync", ProjectGroup: "billing"}
	reason, code := strings.Repeat("x", 600), int32(502)
	for _, c := range []struct {
		send     func()
		title    string
		message  []string
		priority float64
	}{
		{func() {
			disp.NotifyFailureAsync(job, db.JobExecution{ID: "r1", Status: "FAILED", HttpStatus: &code, ErrorMessage: &reason}, 4)
		}, "[Luix Scheduler] Execution Failed: sync", []string{"Group: billing", "FAILED (HTTP 502)", "Consecutive failures: 4", "r1", strings.Repeat("x", 500) + "..."}, 5},
		{func() { disp.NotifyFailureAsync(job, db.JobExecution{ID: "r2", Status: "TIMEOUT"}, 1) },
			"[Luix Scheduler] Execution Timed Out: sync", []string{"Status: TIMEOUT"}, 5},
		{func() { disp.NotifyRecoveredAsync(job, db.JobExecution{ID: "r3", Status: "SUCCEEDED"}, 4) },
			"[Luix Scheduler] Recovered: sync", []string{"Recovered after 4 consecutive failure(s)"}, 3},
	} {
		c.send()
		disp.Wait(5 * time.Second) // shutdown waits for alerts on their way
		if got["title"] != c.title || got["priority"] != c.priority {
			t.Errorf("title %v, priority %v, want %q, %v", got["title"], got["priority"], c.title, c.priority)
		}
		for _, want := range c.message {
			if message, _ := got["message"].(string); !strings.Contains(message, want) {
				t.Errorf("%q is missing in %q", want, message)
			}
		}
		if raw, _ := json.Marshal(got["actions"]); !strings.Contains(string(raw), "https://sched.example.com/logs?open=r") {
			t.Errorf("no link to the log: %s", raw)
		}
	}

	got = nil
	disp.NotifyRecoveredAsync(job, db.JobExecution{Status: "SUCCEEDED"}, 0) // it had not failed
	disp.NotifyFailureAsync(job, db.JobExecution{Status: "SUCCEEDED"}, 1)
	disp.Wait(5 * time.Second)
	if got != nil {
		t.Errorf("needless alert: %v", got)
	}
}
