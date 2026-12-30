package alert

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-scheduler/internal/db"
)

// ChannelStore abstracts reading enabled alert channels (facilitates unit testing).
type ChannelStore interface {
	ListEnabledByType(ctx context.Context, channelType string) ([]db.AlertChannel, error)
}

type sqlChannelStore struct {
	queries *db.Queries
}

func NewSQLChannelStore(q *db.Queries) ChannelStore {
	return &sqlChannelStore{queries: q}
}

func (s *sqlChannelStore) ListEnabledByType(ctx context.Context, channelType string) ([]db.AlertChannel, error) {
	return db.Retry(ctx, func() ([]db.AlertChannel, error) {
		return s.queries.ListEnabledAlertChannelsByType(ctx, channelType)
	})
}

// Dispatcher fans out failure, timeout, and recovery notifications to matching NTFY channels.
type Dispatcher struct {
	store   ChannelStore
	crypto  *crypto.AesGcmCrypto
	alerter *NtfyAlerter
	appURL  string
	sending sync.WaitGroup
}

func NewDispatcher(store ChannelStore, c *crypto.AesGcmCrypto, alerter *NtfyAlerter, appURL string) *Dispatcher {
	return &Dispatcher{
		store:   store,
		crypto:  c,
		alerter: alerter,
		appURL:  strings.TrimRight(strings.TrimSpace(appURL), "/"),
	}
}

func (d *Dispatcher) NotifyFailureAsync(job db.JobDefinition, exec db.JobExecution, consecutiveFailures int) {
	if exec.Status != "FAILED" && exec.Status != "TIMEOUT" {
		return
	}
	d.sending.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = d.DispatchSync(ctx, job, exec, consecutiveFailures)
	})
}

func (d *Dispatcher) NotifyRecoveredAsync(job db.JobDefinition, exec db.JobExecution, previousFailures int) {
	if previousFailures <= 0 {
		return
	}
	d.sending.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = d.DispatchRecoveredSync(ctx, job, exec, previousFailures)
	})
}

// Wait blocks until alerts already being sent are finished, up to timeout.
func (d *Dispatcher) Wait(timeout time.Duration) {
	done := make(chan struct{})
	go func() {
		d.sending.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		slog.Warn("Stopped before all alerts were sent.")
	}
}

func (d *Dispatcher) DispatchSync(ctx context.Context, job db.JobDefinition, exec db.JobExecution, consecutiveFailures int) int {
	channels, err := d.store.ListEnabledByType(ctx, "NTFY")
	if err != nil {
		slog.Error("Failed to load alert channels; alert not sent.", "job", job.Name, "runId", exec.ID, "err", err)
		return 0
	}
	payload := Payload{
		Job:                 job,
		Execution:           exec,
		ConsecutiveFailures: consecutiveFailures,
		DetailURL:           d.buildDetailURL(exec.ID),
	}
	sent := 0
	for _, ch := range channels {
		threshold := int(ch.FailThreshold)
		if threshold < 1 {
			threshold = 1
		}
		if consecutiveFailures < threshold {
			continue
		}
		cfg, err := d.decryptConfig(ch)
		if err != nil {
			slog.Error("Failed to decrypt alert channel.", "channel", ch.Name, "err", err)
			continue
		}
		if !cfg.SupportsEvent(exec.Status) || !cfg.MatchesProjectGroup(job.ProjectGroup) {
			continue
		}
		if err := d.alerter.SendAlert(ctx, cfg, payload); err != nil {
			slog.Error("Failed to dispatch NTFY alert.", "channel", ch.Name, "job", job.Name, "err", err)
			continue
		}
		sent++
		slog.Info("Dispatched NTFY alert.", "event", exec.Status, "channel", ch.Name, "job", job.Name, "runId", exec.ID, "consecutiveFailures", consecutiveFailures)
	}
	return sent
}

func (d *Dispatcher) DispatchRecoveredSync(ctx context.Context, job db.JobDefinition, exec db.JobExecution, previousFailures int) int {
	channels, err := d.store.ListEnabledByType(ctx, "NTFY")
	if err != nil {
		slog.Error("Failed to load alert channels; alert not sent.", "job", job.Name, "runId", exec.ID, "err", err)
		return 0
	}
	payload := Payload{
		Job:                 job,
		Execution:           exec,
		ConsecutiveFailures: previousFailures,
		DetailURL:           d.buildDetailURL(exec.ID),
	}
	sent := 0
	for _, ch := range channels {
		threshold := int(ch.FailThreshold)
		if threshold < 1 {
			threshold = 1
		}
		if previousFailures < threshold {
			continue
		}
		cfg, err := d.decryptConfig(ch)
		if err != nil {
			slog.Error("Failed to decrypt alert channel.", "channel", ch.Name, "err", err)
			continue
		}
		if !cfg.SupportsEvent(EventRecovered) || !cfg.MatchesProjectGroup(job.ProjectGroup) {
			continue
		}
		if err := d.alerter.SendRecovered(ctx, cfg, payload); err != nil {
			slog.Error("Failed to dispatch NTFY recovery alert.", "channel", ch.Name, "job", job.Name, "err", err)
			continue
		}
		sent++
		slog.Info("Dispatched NTFY RECOVERED alert.", "channel", ch.Name, "job", job.Name, "runId", exec.ID, "previousFailures", previousFailures)
	}
	return sent
}

func (d *Dispatcher) decryptConfig(ch db.AlertChannel) (NtfyConfig, error) {
	plain, err := d.crypto.Decrypt(ch.ConfigEncrypted)
	if err != nil {
		return NtfyConfig{}, err
	}
	var cfg NtfyConfig
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return NtfyConfig{}, err
	}
	return cfg, nil
}

func (d *Dispatcher) buildDetailURL(runID string) string {
	base := d.appURL
	if base == "" {
		base = "http://localhost:3020"
	}
	return base + "/logs?open=" + runID
}
