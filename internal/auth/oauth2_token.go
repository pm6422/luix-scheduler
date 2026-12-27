package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const defaultExpiresInSec = 3600

// CachedToken holds a cached OAuth2 access token and its proactive refresh deadline.
type CachedToken struct {
	AccessToken      string
	ExpiresInSeconds int64
	RefreshAfter     time.Time
}

func (t CachedToken) IsValidAt(now time.Time) bool {
	return now.Before(t.RefreshAfter)
}

// OAuth2TokenManager caches and proactively refreshes OAuth2 Client Credentials access tokens.
type OAuth2TokenManager struct {
	httpClient *http.Client
	nowFn      func() time.Time

	mu    sync.RWMutex
	cache map[string]CachedToken

	lockMu sync.Mutex
	locks  map[string]*sync.Mutex
}

// NewOAuth2TokenManager creates a token manager with a 15-second HTTP timeout.
func NewOAuth2TokenManager() *OAuth2TokenManager {
	return &OAuth2TokenManager{
		httpClient: &http.Client{Timeout: 15 * time.Second},
		nowFn:      time.Now,
		cache:      make(map[string]CachedToken),
		locks:      make(map[string]*sync.Mutex),
	}
}

func (m *OAuth2TokenManager) GetAccessToken(ctx context.Context, credentialID string, cfg CredentialConfig) (string, error) {
	now := m.nowFn()
	m.mu.RLock()
	if cached, ok := m.cache[credentialID]; ok && cached.IsValidAt(now) {
		m.mu.RUnlock()
		return cached.AccessToken, nil
	}
	m.mu.RUnlock()

	keyLock := m.getLock(credentialID)
	keyLock.Lock()
	defer keyLock.Unlock()

	now = m.nowFn()
	m.mu.RLock()
	if cached, ok := m.cache[credentialID]; ok && cached.IsValidAt(now) {
		m.mu.RUnlock()
		return cached.AccessToken, nil
	}
	m.mu.RUnlock()

	fresh, err := m.requestNewToken(ctx, cfg)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	m.cache[credentialID] = fresh
	m.mu.Unlock()
	slog.Info("Fetched fresh OAuth2 access token.", "credentialId", credentialID, "expiresInSec", fresh.ExpiresInSeconds)
	return fresh.AccessToken, nil
}

// FetchFreshToken forces a fresh token exchange (used by connectivity test).
func (m *OAuth2TokenManager) FetchFreshToken(ctx context.Context, credentialID string, cfg CredentialConfig) (CachedToken, error) {
	fresh, err := m.requestNewToken(ctx, cfg)
	if err != nil {
		return CachedToken{}, err
	}
	if strings.TrimSpace(credentialID) != "" {
		m.mu.Lock()
		m.cache[credentialID] = fresh
		m.mu.Unlock()
	}
	return fresh, nil
}

// Evict removes a credential's cached token.
func (m *OAuth2TokenManager) Evict(credentialID string) {
	if credentialID == "" {
		return
	}
	m.mu.Lock()
	delete(m.cache, credentialID)
	m.mu.Unlock()

	m.lockMu.Lock()
	delete(m.locks, credentialID)
	m.lockMu.Unlock()
}

func (m *OAuth2TokenManager) getLock(credentialID string) *sync.Mutex {
	m.lockMu.Lock()
	defer m.lockMu.Unlock()
	l, ok := m.locks[credentialID]
	if !ok {
		l = &sync.Mutex{}
		m.locks[credentialID] = l
	}
	return l
}

func (m *OAuth2TokenManager) requestNewToken(ctx context.Context, cfg CredentialConfig) (CachedToken, error) {
	if strings.TrimSpace(cfg.TokenURL) == "" || strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(cfg.ClientSecret) == "" {
		return CachedToken{}, errors.New("OAUTH2_CLIENT_CREDENTIALS requires tokenUrl, clientId, and clientSecret")
	}
	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	if strings.TrimSpace(cfg.Scope) != "" {
		form.Set("scope", strings.TrimSpace(cfg.Scope))
	}
	if strings.TrimSpace(cfg.Resource) != "" {
		form.Set("resource", strings.TrimSpace(cfg.Resource))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(cfg.TokenURL), strings.NewReader(form.Encode()))
	if err != nil {
		return CachedToken{}, err
	}
	basicRaw := url.QueryEscape(strings.TrimSpace(cfg.ClientID)) + ":" + url.QueryEscape(strings.TrimSpace(cfg.ClientSecret))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(basicRaw)))

	resp, err := m.httpClient.Do(req)
	if err != nil {
		return CachedToken{}, fmt.Errorf("OAuth2 token endpoint I/O error: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return CachedToken{}, fmt.Errorf("OAuth2 token endpoint returned HTTP %d: %s", resp.StatusCode, snippet)
	}

	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return CachedToken{}, fmt.Errorf("OAuth2 token response decode error: %w", err)
	}
	if strings.TrimSpace(parsed.AccessToken) == "" {
		return CachedToken{}, errors.New("OAuth2 token response did not contain access_token")
	}
	expiresIn := parsed.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = defaultExpiresInSec
	}
	margin := expiresIn / 5
	if margin < 1 {
		margin = 1
	}
	if margin > 60 {
		margin = 60
	}
	refreshAfter := m.nowFn().Add(time.Duration(expiresIn-margin) * time.Second)
	return CachedToken{
		AccessToken:      parsed.AccessToken,
		ExpiresInSeconds: expiresIn,
		RefreshAfter:     refreshAfter,
	}, nil
}
