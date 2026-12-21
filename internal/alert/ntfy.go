package alert

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pm6422/luix-go/ntfy"
	"github.com/pm6422/luix-scheduler/internal/db"
)

const (
	EventFailed    = "FAILED"
	EventTimeout   = "TIMEOUT"
	EventRecovered = "RECOVERED"
)

// NtfyConfig matches Java com.luixtech.scheduler.alert.NtfyConfig stored encrypted in alert_channel.
type NtfyConfig struct {
	ServerURL     string   `json:"serverUrl"`
	Topic         string   `json:"topic"`
	Token         string   `json:"token,omitempty"`
	Priority      int      `json:"priority"`
	NotifyEvents  []string `json:"notifyEvents"`
	ProjectGroups []string `json:"projectGroups"`
}

func (c NtfyConfig) EffectiveEvents() []string {
	if len(c.NotifyEvents) == 0 {
		return []string{EventFailed, EventTimeout}
	}
	return c.NotifyEvents
}

func (c NtfyConfig) SupportsEvent(event string) bool {
	target := strings.ToUpper(strings.TrimSpace(event))
	if target == "" {
		return false
	}
	for _, e := range c.EffectiveEvents() {
		if strings.EqualFold(strings.TrimSpace(e), target) {
			return true
		}
	}
	return false
}

func (c NtfyConfig) MatchesProjectGroup(projectGroup string) bool {
	if len(c.ProjectGroups) == 0 {
		return true
	}
	target := strings.TrimSpace(projectGroup)
	if target == "" {
		return false
	}
	for _, g := range c.ProjectGroups {
		if strings.EqualFold(strings.TrimSpace(g), target) {
			return true
		}
	}
	return false
}

// Payload carries job + execution context for alert rendering.
type Payload struct {
	Job                 db.JobDefinition
	Execution           db.JobExecution
	ConsecutiveFailures int
	DetailURL           string
}

// NtfyAlerter sends failure, timeout, recovery, and test notifications via ntfy JSON API.
type NtfyAlerter struct {
	client *ntfy.Client
}

func NewNtfyAlerter(client *ntfy.Client) *NtfyAlerter {
	if client == nil {
		client = ntfy.NewClient("", "")
	}
	return &NtfyAlerter{client: client}
}

func (a *NtfyAlerter) SendAlert(ctx context.Context, cfg NtfyConfig, payload Payload) error {
	job := payload.Job
	exec := payload.Execution
	statusLabel := "Execution Failed"
	tags := []string{"rotating_light"}
	if exec.Status == "TIMEOUT" {
		statusLabel = "Execution Timed Out"
		tags = []string{"hourglass", "warning"}
	}
	title := "[Luix Scheduler] " + statusLabel + ": " + job.Name

	var sb strings.Builder
	fmt.Fprintf(&sb, "Group: %s\n", job.ProjectGroup)
	fmt.Fprintf(&sb, "Status: %s", exec.Status)
	if exec.HttpStatus != nil {
		fmt.Fprintf(&sb, " (HTTP %d)", *exec.HttpStatus)
	}
	sb.WriteByte('\n')
	fmt.Fprintf(&sb, "Consecutive failures: %d\n", payload.ConsecutiveFailures)
	fmt.Fprintf(&sb, "Run ID: %s\n", exec.ID)
	if exec.ErrorMessage != nil && strings.TrimSpace(*exec.ErrorMessage) != "" {
		errText := *exec.ErrorMessage
		if len(errText) > 500 {
			errText = errText[:500] + "..."
		}
		fmt.Fprintf(&sb, "Reason: %s", errText)
	}
	return a.publish(ctx, cfg, title, sb.String(), tags, "View Log", payload.DetailURL)
}

func (a *NtfyAlerter) SendRecovered(ctx context.Context, cfg NtfyConfig, payload Payload) error {
	job := payload.Job
	exec := payload.Execution
	title := "[Luix Scheduler] Recovered: " + job.Name

	var sb strings.Builder
	fmt.Fprintf(&sb, "Group: %s\n", job.ProjectGroup)
	sb.WriteString("Status: SUCCEEDED")
	if exec.HttpStatus != nil {
		fmt.Fprintf(&sb, " (HTTP %d)", *exec.HttpStatus)
	}
	sb.WriteByte('\n')
	fmt.Fprintf(&sb, "Recovered after %d consecutive failure(s)\n", payload.ConsecutiveFailures)
	fmt.Fprintf(&sb, "Run ID: %s", exec.ID)

	recoveryCfg := cfg
	if recoveryCfg.Priority <= 0 || recoveryCfg.Priority > 3 {
		recoveryCfg.Priority = 3
	}
	return a.publish(ctx, recoveryCfg, title, sb.String(), []string{"white_check_mark"}, "View Log", payload.DetailURL)
}

func (a *NtfyAlerter) SendTest(ctx context.Context, cfg NtfyConfig, channelName, appURL string) error {
	title := "[Luix Scheduler] Test Notification"
	msg := fmt.Sprintf("Alert channel %q is configured properly and connected to ntfy.", channelName)
	return a.publish(ctx, cfg, title, msg, []string{"white_check_mark"}, "Open Luix Scheduler", appURL)
}

func (a *NtfyAlerter) publish(ctx context.Context, cfg NtfyConfig, title, message string, tags []string, actionLabel, actionURL string) error {
	topic := strings.TrimSpace(cfg.Topic)
	if topic == "" {
		return errors.New("ntfy topic is required")
	}
	priority := cfg.Priority
	if priority < 1 || priority > 5 {
		priority = 4
	}
	msg := ntfy.Message{
		Topic:    topic,
		Title:    title,
		Message:  message,
		Priority: priority,
		Tags:     tags,
		Icon:     ntfy.DeriveIconURL(actionURL, "/images/logo.png"),
	}
	if strings.TrimSpace(actionURL) != "" {
		label := strings.TrimSpace(actionLabel)
		if label == "" {
			label = "View"
		}
		msg.Actions = []ntfy.Action{ntfy.ViewAction(label, actionURL)}
	}
	return a.client.PublishTo(ctx, cfg.ServerURL, cfg.Token, msg)
}
