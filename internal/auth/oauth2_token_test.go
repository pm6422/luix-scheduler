package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-scheduler/internal/db"
)

// tokenServer hands out tok-1, tok-2, … and checks the client credentials request.
func tokenServer(t *testing.T, expiresIn int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var issued atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		if r.Method != http.MethodPost || user != "my%3Aid" || pass != "s%26cret" ||
			r.FormValue("grant_type") != "client_credentials" || r.FormValue("scope") != "read" || r.FormValue("resource") != "https://api" {
			t.Errorf("unexpected token request: %s user=%q pass=%q form=%v", r.Method, user, pass, r.Form)
		}
		time.Sleep(20 * time.Millisecond) // let concurrent callers pile up
		_, _ = fmt.Fprintf(w, `{"access_token":"tok-%d","expires_in":%d}`, issued.Add(1), expiresIn)
	}))
	t.Cleanup(srv.Close)
	return srv, &issued
}

func tokenConfig(url string) CredentialConfig {
	return CredentialConfig{TokenURL: url, ClientID: "my:id", ClientSecret: "s&cret", Scope: " read ", Resource: "https://api"}
}

func TestOAuth2TokenIsCachedUntilShortlyBeforeItExpires(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		expiresIn int
		valid     time.Duration // how long the token is reused
	}{
		{3600, 3540 * time.Second}, // refreshed at most 60 s early
		{100, 80 * time.Second},    // or a fifth of its life
		{1, 0},
		{0, 3540 * time.Second}, // the server did not say: one hour
	} {
		srv, issued := tokenServer(t, c.expiresIn)
		m := NewOAuth2TokenManager()
		now := time.Now()
		m.nowFn = func() time.Time { return now }
		get := func(want string) {
			t.Helper()
			if tok, err := m.GetAccessToken(ctx, "cred", tokenConfig(srv.URL)); err != nil || tok != want {
				t.Fatalf("expires_in=%d: got %q, %v, want %q", c.expiresIn, tok, err, want)
			}
		}
		get("tok-1")
		if c.valid > 0 {
			now = now.Add(c.valid - time.Second)
			get("tok-1")
			now = now.Add(time.Second)
		}
		get("tok-2")
		if issued.Load() != 2 {
			t.Fatalf("expires_in=%d: %d tokens were requested", c.expiresIn, issued.Load())
		}
	}
}

func TestOAuth2ConcurrentRunsShareOneTokenRequest(t *testing.T) {
	srv, issued := tokenServer(t, 3600)
	m := NewOAuth2TokenManager()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if tok, err := m.GetAccessToken(context.Background(), "cred", tokenConfig(srv.URL)); err != nil || tok != "tok-1" {
				t.Errorf("got %q, %v", tok, err)
			}
		})
	}
	wg.Wait()
	if issued.Load() != 1 {
		t.Fatalf("%d tokens were requested", issued.Load())
	}
}

func TestOAuth2EvictAndFetchFresh(t *testing.T) {
	ctx := context.Background()
	srv, _ := tokenServer(t, 3600)
	m, cfg := NewOAuth2TokenManager(), tokenConfig(srv.URL)
	get := func(id, want string) {
		t.Helper()
		if tok, err := m.GetAccessToken(ctx, id, cfg); err != nil || tok != want {
			t.Fatalf("%s: got %q, %v, want %q", id, tok, err, want)
		}
	}
	get("a", "tok-1")
	get("b", "tok-2")
	m.Evict("a")
	get("a", "tok-3")
	get("b", "tok-2")
	if fresh, err := m.FetchFreshToken(ctx, "b", cfg); err != nil || fresh.AccessToken != "tok-4" || fresh.ExpiresInSeconds != 3600 {
		t.Fatalf("fresh token: %+v, %v", fresh, err)
	}
	get("b", "tok-4")
}

func TestOAuth2Errors(t *testing.T) {
	ctx := context.Background()
	var status int
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	m := NewOAuth2TokenManager()
	for _, c := range []struct {
		status     int
		body, want string
	}{
		{401, `{"error":"invalid_client"}`, "HTTP 401: " + `{"error":"invalid_client"}`},
		{200, `<html>`, "decode error"},
		{200, `{"token_type":"Bearer"}`, "did not contain access_token"},
	} {
		status, body = c.status, c.body
		if _, err := m.GetAccessToken(ctx, "cred", tokenConfig(srv.URL)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("got %v, want %q", err, c.want)
		}
	}
	// A failure is not remembered.
	status, body = 200, `{"access_token":"ok"}`
	if tok, err := m.GetAccessToken(ctx, "cred", tokenConfig(srv.URL)); err != nil || tok != "ok" {
		t.Errorf("after recovery: %q, %v", tok, err)
	}
	if _, err := m.GetAccessToken(ctx, "other", CredentialConfig{TokenURL: srv.URL, ClientID: "id"}); err == nil {
		t.Error("a missing client secret was accepted")
	}
}

func TestResolveHeadersAndMaskedSummary(t *testing.T) {
	srv, _ := tokenServer(t, 3600)
	r := NewCredentialResolver(crypto.MustStandard("LuixSchedulerDevMasterKey2026!!"), NewOAuth2TokenManager())
	host := strings.TrimPrefix(srv.URL, "http://")
	for _, c := range []struct {
		authType      string
		cfg           CredentialConfig
		header, value string
		summary       string
	}{
		{"NONE", CredentialConfig{}, "", "", "No Auth"},
		{"API_KEY", CredentialConfig{APIKey: "sk_secret_12345"}, "X-API-Key", "sk_secret_12345", "X-API-Key: sk_••••345"},
		{"API_KEY", CredentialConfig{HeaderName: " X-Key ", APIKey: "short"}, "X-Key", "short", "X-Key: ******"},
		{"BEARER_TOKEN", CredentialConfig{Token: "tok_secret_12345"}, "Authorization", "Bearer tok_secret_12345", "Bearer tok••••345"},
		{"BASIC_AUTH", CredentialConfig{Username: "bob", Password: "p:w"}, "Authorization", "Basic Ym9iOnA6dw==", "bob / ******"},
		{"OAUTH2_CLIENT_CREDENTIALS", tokenConfig(srv.URL), "Authorization", "Bearer tok-1", "my:id @ " + host},
		{"SSH_PASSWORD", CredentialConfig{Username: "root", Password: "pass"}, "", "", "root / ******"},
		{"SSH_PRIVATE_KEY", CredentialConfig{Username: "root", PrivateKey: "k", HostKeyFingerprint: "f"}, "", "", "root · SSH Key (pinned)"},
	} {
		enc, err := r.EncryptConfig(c.cfg)
		if err != nil {
			t.Fatal(err)
		}
		cred := db.AuthCredential{ID: "id", Name: "n", AuthType: c.authType, ConfigEncrypted: enc}
		headers, err := r.ResolveHeaders(context.Background(), cred, nil)
		if err != nil || headers[c.header] != c.value || (c.header == "") != (len(headers) == 0) {
			t.Errorf("%s: headers %v, %v", c.authType, headers, err)
		}
		if got := r.BuildMaskedSummary(cred); got != c.summary {
			t.Errorf("%s: summary %q, want %q", c.authType, got, c.summary)
		}
	}

	// A job must not run without its authentication.
	for _, authType := range []string{"API_KEY", "BEARER_TOKEN", "HMAC_SHA256", "OAUTH2_CLIENT_CREDENTIALS", "UNKNOWN"} {
		enc, _ := r.EncryptConfig(CredentialConfig{})
		if _, err := r.ResolveHeaders(context.Background(), db.AuthCredential{ID: "empty", AuthType: authType, ConfigEncrypted: enc}, &SigningRequestContext{Method: "GET", URL: "http://x"}); err == nil {
			t.Errorf("%s: an empty secret was accepted", authType)
		}
	}
	broken := db.AuthCredential{AuthType: "API_KEY", ConfigEncrypted: "not encrypted"}
	if _, err := r.ResolveHeaders(context.Background(), broken, nil); err == nil || r.BuildMaskedSummary(broken) != "(decrypt error)" {
		t.Errorf("undecryptable credential: %v", err)
	}
}
