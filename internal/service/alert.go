package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-go/id"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/db"
)

type AlertChannelView struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	ServerURL     string    `json:"serverUrl"`
	Topic         string    `json:"topic"`
	MaskedToken   *string   `json:"maskedToken"`
	Priority      int       `json:"priority"`
	Enabled       bool      `json:"enabled"`
	FailThreshold int32     `json:"failThreshold"`
	NotifyEvents  []string  `json:"notifyEvents"`
	ProjectGroups []string  `json:"projectGroups"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type AlertChannelForm struct {
	ID                string `json:"id,omitempty"`
	Name              string `json:"name"`
	Enabled           *bool  `json:"enabled"`
	FailThreshold     int32  `json:"failThreshold"`
	ServerURL         string `json:"serverUrl"`
	Topic             string `json:"topic"`
	Token             string `json:"token,omitempty"`
	ClearToken        bool   `json:"clearToken,omitempty"`
	Priority          int    `json:"priority"`
	NotifyFailed      bool   `json:"notifyFailed"`
	NotifyTimeout     bool   `json:"notifyTimeout"`
	NotifyRecovered   bool   `json:"notifyRecovered"`
	ProjectGroupsText string `json:"projectGroupsText,omitempty"`
	HasStoredToken    bool   `json:"hasStoredToken"`
}

type TestPushResult struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type AlertChannelService struct {
	queries *db.Queries
	crypto  *crypto.AesGcmCrypto
	alerter *alert.NtfyAlerter
	appURL  string
}

func NewAlertChannelService(queries *db.Queries, c *crypto.AesGcmCrypto, alerter *alert.NtfyAlerter, appURL string) *AlertChannelService {
	return &AlertChannelService{
		queries: queries,
		crypto:  c,
		alerter: alerter,
		appURL:  appURL,
	}
}

func (s *AlertChannelService) ListAllViews(ctx context.Context) ([]AlertChannelView, error) {
	channels, err := s.queries.ListAlertChannelsOrderByName(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AlertChannelView, 0, len(channels))
	for _, ch := range channels {
		out = append(out, s.toView(ch))
	}
	return out, nil
}

func (s *AlertChannelService) GetByID(ctx context.Context, channelID string) (db.AlertChannel, error) {
	ch, err := s.queries.GetAlertChannelByID(ctx, channelID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.AlertChannel{}, web.Invalid("Alert channel not found: %s", channelID)
	}
	return ch, err
}

func (s *AlertChannelService) ToEditForm(ctx context.Context, channelID string) (AlertChannelForm, error) {
	ch, err := s.GetByID(ctx, channelID)
	if err != nil {
		return AlertChannelForm{}, err
	}
	cfg, err := s.decryptConfig(ch)
	if err != nil {
		return AlertChannelForm{}, err
	}
	serverURL := cfg.ServerURL
	if strings.TrimSpace(serverURL) == "" {
		serverURL = "https://ntfy.sh"
	}
	prio := cfg.Priority
	if prio < 1 || prio > 5 {
		prio = 4
	}
	enabled := ch.Enabled
	return AlertChannelForm{
		ID:                ch.ID,
		Name:              ch.Name,
		Enabled:           &enabled,
		FailThreshold:     ch.FailThreshold,
		ServerURL:         serverURL,
		Topic:             cfg.Topic,
		Priority:          prio,
		NotifyFailed:      cfg.SupportsEvent(alert.EventFailed),
		NotifyTimeout:     cfg.SupportsEvent(alert.EventTimeout),
		NotifyRecovered:   cfg.SupportsEvent(alert.EventRecovered),
		ProjectGroupsText: strings.Join(cfg.ProjectGroups, ", "),
		HasStoredToken:    strings.TrimSpace(cfg.Token) != "",
	}, nil
}

func (s *AlertChannelService) Create(ctx context.Context, form AlertChannelForm) (db.AlertChannel, error) {
	cfg, err := validateAndBuildNtfyConfig(form, nil)
	if err != nil {
		return db.AlertChannel{}, err
	}
	enc, err := s.encryptConfig(cfg)
	if err != nil {
		return db.AlertChannel{}, err
	}
	enabled := true
	if form.Enabled != nil {
		enabled = *form.Enabled
	}
	threshold := form.FailThreshold
	if threshold < 1 {
		threshold = 1
	}
	now := time.Now().UTC()
	return s.queries.UpsertAlertChannel(ctx, db.UpsertAlertChannelParams{
		ID:              id.NextIDString(),
		Name:            strings.TrimSpace(form.Name),
		ChannelType:     "NTFY",
		ConfigEncrypted: enc,
		Enabled:         enabled,
		FailThreshold:   threshold,
		CreatedAt:       now,
		UpdatedAt:       now,
	})
}

func (s *AlertChannelService) Update(ctx context.Context, channelID string, form AlertChannelForm) (db.AlertChannel, error) {
	existing, err := s.GetByID(ctx, channelID)
	if err != nil {
		return db.AlertChannel{}, err
	}
	prev, _ := s.decryptConfig(existing)
	merged, err := validateAndBuildNtfyConfig(form, &prev)
	if err != nil {
		return db.AlertChannel{}, err
	}
	enc, err := s.encryptConfig(merged)
	if err != nil {
		return db.AlertChannel{}, err
	}
	enabled := existing.Enabled
	if form.Enabled != nil {
		enabled = *form.Enabled
	}
	threshold := form.FailThreshold
	if threshold < 1 {
		threshold = 1
	}
	return s.queries.UpsertAlertChannel(ctx, db.UpsertAlertChannelParams{
		ID:              existing.ID,
		Name:            strings.TrimSpace(form.Name),
		ChannelType:     "NTFY",
		ConfigEncrypted: enc,
		Enabled:         enabled,
		FailThreshold:   threshold,
		CreatedAt:       existing.CreatedAt,
		UpdatedAt:       time.Now().UTC(),
	})
}

func (s *AlertChannelService) ToggleEnabled(ctx context.Context, channelID string) (AlertChannelView, error) {
	ch, err := s.GetByID(ctx, channelID)
	if err != nil {
		return AlertChannelView{}, err
	}
	saved, err := s.queries.UpsertAlertChannel(ctx, db.UpsertAlertChannelParams{
		ID:              ch.ID,
		Name:            ch.Name,
		ChannelType:     ch.ChannelType,
		ConfigEncrypted: ch.ConfigEncrypted,
		Enabled:         !ch.Enabled,
		FailThreshold:   ch.FailThreshold,
		CreatedAt:       ch.CreatedAt,
		UpdatedAt:       time.Now().UTC(),
	})
	if err != nil {
		return AlertChannelView{}, err
	}
	return s.toView(saved), nil
}

func (s *AlertChannelService) Delete(ctx context.Context, channelID string) error {
	return s.queries.DeleteAlertChannelByID(ctx, channelID)
}

func (s *AlertChannelService) SendTestPush(ctx context.Context, channelID string) (TestPushResult, error) {
	ch, err := s.GetByID(ctx, channelID)
	if err != nil {
		return TestPushResult{}, err
	}
	cfg, err := s.decryptConfig(ch)
	if err != nil {
		return TestPushResult{Success: false, Message: err.Error()}, nil
	}
	if err := s.alerter.SendTest(ctx, cfg, ch.Name, s.appURL); err != nil {
		return TestPushResult{Success: false, Message: fmt.Sprintf("Failed to send test push: %s", err.Error())}, nil
	}
	return TestPushResult{Success: true, Message: fmt.Sprintf("Test notification sent to %s/%s", cfg.ServerURL, cfg.Topic)}, nil
}

func validateAndBuildNtfyConfig(form AlertChannelForm, prev *alert.NtfyConfig) (alert.NtfyConfig, error) {
	if strings.TrimSpace(form.Name) == "" {
		return alert.NtfyConfig{}, web.Invalid("Channel name is required")
	}
	serverURL := strings.TrimSpace(form.ServerURL)
	if serverURL == "" {
		serverURL = "https://ntfy.sh"
	}
	u, err := url.Parse(serverURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return alert.NtfyConfig{}, web.Invalid("Server URL must be a valid http:// or https:// URL")
	}
	if strings.TrimSpace(form.Topic) == "" {
		return alert.NtfyConfig{}, web.Invalid("Topic is required")
	}
	events := make([]string, 0, 3)
	if form.NotifyFailed {
		events = append(events, alert.EventFailed)
	}
	if form.NotifyTimeout {
		events = append(events, alert.EventTimeout)
	}
	if form.NotifyRecovered {
		events = append(events, alert.EventRecovered)
	}
	if len(events) == 0 {
		return alert.NtfyConfig{}, web.Invalid("At least one notify event must be selected")
	}

	token := ""
	if !form.ClearToken {
		if strings.TrimSpace(form.Token) != "" {
			token = strings.TrimSpace(form.Token)
		} else if prev != nil {
			token = prev.Token
		}
	}

	prio := form.Priority
	if prio < 1 || prio > 5 {
		prio = 4
	}

	return alert.NtfyConfig{
		ServerURL:     serverURL,
		Topic:         strings.TrimSpace(form.Topic),
		Token:         token,
		Priority:      prio,
		NotifyEvents:  events,
		ProjectGroups: parseProjectGroups(form.ProjectGroupsText),
	}, nil
}

// parseProjectGroups splits a list at commas and line breaks. Names of groups may contain spaces.
func parseProjectGroups(raw string) []string {
	out := make([]string, 0)
	seen := make(map[string]struct{})
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune(",，\r\n", r) }) {
		part = strings.TrimSpace(part)
		if _, ok := seen[part]; ok || part == "" {
			continue
		}
		seen[part] = struct{}{}
		out = append(out, part)
	}
	return out
}

func (s *AlertChannelService) decryptConfig(ch db.AlertChannel) (alert.NtfyConfig, error) {
	if strings.TrimSpace(ch.ConfigEncrypted) == "" {
		return alert.NtfyConfig{}, nil
	}
	plain, err := s.crypto.Decrypt(ch.ConfigEncrypted)
	if err != nil {
		return alert.NtfyConfig{}, err
	}
	var cfg alert.NtfyConfig
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return alert.NtfyConfig{}, err
	}
	return cfg, nil
}

func (s *AlertChannelService) encryptConfig(cfg alert.NtfyConfig) (string, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return s.crypto.Encrypt(string(raw))
}

func (s *AlertChannelService) toView(ch db.AlertChannel) AlertChannelView {
	cfg, _ := s.decryptConfig(ch)
	var masked *string
	if strings.TrimSpace(cfg.Token) != "" {
		m := auth.MaskSecret(cfg.Token)
		masked = &m
	}
	groups := cfg.ProjectGroups
	if groups == nil {
		groups = make([]string, 0)
	}
	return AlertChannelView{
		ID:            ch.ID,
		Name:          ch.Name,
		ServerURL:     cfg.ServerURL,
		Topic:         cfg.Topic,
		MaskedToken:   masked,
		Priority:      cfg.Priority,
		Enabled:       ch.Enabled,
		FailThreshold: ch.FailThreshold,
		NotifyEvents:  cfg.EffectiveEvents(),
		ProjectGroups: groups,
		UpdatedAt:     ch.UpdatedAt,
	}
}
