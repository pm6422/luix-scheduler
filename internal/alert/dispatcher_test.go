package alert

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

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
