package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/pm6422/luix-go/account"
	luixauth "github.com/pm6422/luix-go/auth"
	"github.com/pm6422/luix-go/session"
	"github.com/pm6422/luix-scheduler/internal/api"
	"github.com/pm6422/luix-scheduler/internal/config"
)

type memAccountStore struct {
	mu    sync.Mutex
	users map[string]*account.AppUser
}

func newMemAccountStore() *memAccountStore {
	return &memAccountStore{users: make(map[string]*account.AppUser)}
}

func (s *memAccountStore) FindByID(_ context.Context, userID string) (*account.AppUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.ID == userID {
			cp := *u
			return &cp, nil
		}
	}
	return nil, nil
}

func (s *memAccountStore) FindBySubject(_ context.Context, oidcSub string) (*account.AppUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[oidcSub]
	if !ok {
		return nil, nil
	}
	cp := *u
	return &cp, nil
}

func (s *memAccountStore) FindByEmailIgnoreCase(_ context.Context, email string) (*account.AppUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if strings.EqualFold(u.Email, email) {
			cp := *u
			return &cp, nil
		}
	}
	return nil, nil
}

func (s *memAccountStore) FindAllOrderByCreatedAtAsc(_ context.Context) ([]*account.AppUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*account.AppUser, 0, len(s.users))
	for _, u := range s.users {
		cp := *u
		out = append(out, &cp)
	}
	return out, nil
}

func (s *memAccountStore) Count(_ context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.users)), nil
}

func (s *memAccountStore) CountEnabledByRole(_ context.Context, role string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, u := range s.users {
		if u.Enabled && u.HasRole(role) {
			n++
		}
	}
	return n, nil
}

func (s *memAccountStore) Save(_ context.Context, user *account.AppUser) (*account.AppUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if user.ID == "" {
		user.ID = "user-1"
	}
	cp := *user
	s.users[user.OIDCSub] = &cp
	ret := cp
	return &ret, nil
}

func (s *memAccountStore) DeleteByID(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, u := range s.users {
		if u.ID == userID {
			delete(s.users, k)
		}
	}
	return nil
}

func newLocalAuth(t *testing.T, cfg config.Config, sm *scs.SessionManager, acctSvc *account.Service) *luixauth.LocalHandler {
	t.Helper()
	h, err := luixauth.NewLocalHandler(luixauth.LocalConfig{Username: cfg.AdminUsername, Password: cfg.AdminPassword}, sm, acctSvc)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func newTestAuthRouter(t *testing.T, forceSecure bool, adaptive bool) http.Handler {
	t.Helper()
	cfg := config.Config{
		AuthMode:          "local",
		AdminUsername:     "admin",
		AdminPassword:     "secret",
		AppURL:            "https://scheduler.example.com",
		SessionCookieName: "LUIX_SCHEDULER_SESSION",
		SessionLifetime:   24 * time.Hour,
	}
	acctSvc := account.NewService(newMemAccountStore(), account.Properties{
		AdminRole:      account.DefaultAdminRole,
		DefaultRole:    account.DefaultViewerRole,
		AvailableRoles: []string{account.DefaultAdminRole, account.DefaultViewerRole},
		SingleRole:     true,
	})
	sm := session.NewMemoryManager(session.Config{
		CookieName: cfg.SessionCookieName,
		Lifetime:   cfg.SessionLifetime,
		Secure:     forceSecure,
		SameSite:   http.SameSiteLaxMode,
	})
	return api.NewRouter(api.Deps{
		SessionManager:       sm,
		AdaptiveSecureCookie: adaptive,
		AccountService:       acctSvc,
		AccountHandler:       account.NewHandler(acctSvc, luixauth.UserFromRequest),
		LocalAuth:            newLocalAuth(t, cfg, sm, acctSvc),
		StaticDir:            t.TempDir(),
	})
}

func findSessionCookie(t *testing.T, resp *http.Response, name string) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("missing cookie %s", name)
	return nil
}

func TestSessionCookieAdaptiveSecureBehavior(t *testing.T) {
	loginBody := `{"username":"admin","password":"secret"}`

	t.Run("adaptive mode on plain HTTP omits Secure and authenticates subsequent request", func(t *testing.T) {
		router := newTestAuthRouter(t, false, true)
		req := httptest.NewRequest(http.MethodPost, "http://10.197.73.107:3005/open-api/auth/login", bytes.NewBufferString(loginBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
		}

		c := findSessionCookie(t, rec.Result(), "LUIX_SCHEDULER_SESSION")
		if c.Secure {
			t.Fatalf("expected non-Secure cookie on plain HTTP, got Set-Cookie: %v", rec.Header().Values("Set-Cookie"))
		}

		meReq := httptest.NewRequest(http.MethodGet, "http://10.197.73.107:3005/open-api/accounts/user", nil)
		meReq.AddCookie(c)
		meRec := httptest.NewRecorder()
		router.ServeHTTP(meRec, meReq)
		if meRec.Code != http.StatusOK {
			t.Fatalf("getCurrentUser failed: %d %s", meRec.Code, meRec.Body.String())
		}
		if cc := meRec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
			t.Fatalf("expected Cache-Control containing no-store, got %q", cc)
		}
		var body map[string]any
		if err := json.Unmarshal(meRec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode user response: %v", err)
		}
		if body["isAuthenticated"] != true {
			t.Fatalf("expected isAuthenticated=true, got %v", body)
		}
	})

	t.Run("adaptive mode with X-Forwarded-Proto https sets Secure", func(t *testing.T) {
		router := newTestAuthRouter(t, false, true)
		req := httptest.NewRequest(http.MethodPost, "http://10.197.73.107:3005/open-api/auth/login", bytes.NewBufferString(loginBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
		}

		c := findSessionCookie(t, rec.Result(), "LUIX_SCHEDULER_SESSION")
		if !c.Secure {
			t.Fatalf("expected Secure cookie for X-Forwarded-Proto: https, got Set-Cookie: %v", rec.Header().Values("Set-Cookie"))
		}
	})

	t.Run("explicit Secure true forces Secure even on plain HTTP", func(t *testing.T) {
		router := newTestAuthRouter(t, true, false)
		req := httptest.NewRequest(http.MethodPost, "http://10.197.73.107:3005/open-api/auth/login", bytes.NewBufferString(loginBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
		}

		c := findSessionCookie(t, rec.Result(), "LUIX_SCHEDULER_SESSION")
		if !c.Secure {
			t.Fatalf("expected Secure cookie when forced true, got Set-Cookie: %v", rec.Header().Values("Set-Cookie"))
		}
	})

	t.Run("explicit Secure false omits Secure even with X-Forwarded-Proto https", func(t *testing.T) {
		router := newTestAuthRouter(t, false, false)
		req := httptest.NewRequest(http.MethodPost, "http://10.197.73.107:3005/open-api/auth/login", bytes.NewBufferString(loginBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
		}

		c := findSessionCookie(t, rec.Result(), "LUIX_SCHEDULER_SESSION")
		if c.Secure {
			t.Fatalf("expected non-Secure cookie when forced false, got Set-Cookie: %v", rec.Header().Values("Set-Cookie"))
		}
	})
}

func TestSessionCookieConfigParsing(t *testing.T) {
	t.Setenv("AUTH_MODE", "local")
	t.Setenv("ADMIN_PASSWORD", "secret")
	t.Setenv("APP_SECRET_KEY", "LuixSchedulerDevMasterKey2026!!")
	t.Setenv("APP_URL", "https://scheduler.example.com")
	t.Setenv("POSTGRES_PASSWORD", "secret")

	t.Run("unset SESSION_COOKIE_SECURE defaults to nil (adaptive)", func(t *testing.T) {
		t.Setenv("SESSION_COOKIE_SECURE", "")
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("config.Load failed: %v", err)
		}
		if cfg.SessionSecure != nil {
			t.Fatalf("expected nil SessionSecure when unset, got %v", *cfg.SessionSecure)
		}
	})

	t.Run("SESSION_COOKIE_SECURE=true sets true", func(t *testing.T) {
		t.Setenv("SESSION_COOKIE_SECURE", "true")
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("config.Load failed: %v", err)
		}
		if cfg.SessionSecure == nil || !*cfg.SessionSecure {
			t.Fatalf("expected SessionSecure=true, got %v", cfg.SessionSecure)
		}
	})

	t.Run("SESSION_COOKIE_SECURE=false sets false", func(t *testing.T) {
		t.Setenv("SESSION_COOKIE_SECURE", "false")
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("config.Load failed: %v", err)
		}
		if cfg.SessionSecure == nil || *cfg.SessionSecure {
			t.Fatalf("expected SessionSecure=false, got %v", cfg.SessionSecure)
		}
	})
}

func TestRouterWorksWhileOIDCProviderIsDown(t *testing.T) {
	provider := httptest.NewServer(http.NotFoundHandler())
	provider.Close()

	acctSvc := account.NewService(newMemAccountStore(), account.Properties{})
	sm := session.NewMemoryManager(session.Config{CookieName: "SID"})
	oidcHandler, err := luixauth.NewOIDCHandler(t.Context(), luixauth.OIDCConfig{
		IssuerURI:     provider.URL,
		ClientID:      "client",
		ClientSecret:  "secret",
		AppURL:        "https://scheduler.example.com",
		LazyDiscovery: true,
	}, sm, acctSvc)
	if err != nil {
		t.Fatalf("startup must not depend on the provider: %v", err)
	}
	router := api.NewRouter(api.Deps{
		SessionManager: sm,
		AccountService: acctSvc,
		AccountHandler: account.NewHandler(acctSvc, luixauth.UserFromRequest),
		OIDCHandler:    oidcHandler,
		RolesManaged:   true,
		StaticDir:      t.TempDir(),
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("health probe: status %d", rec.Code)
	}
	if h := rec.Header(); h.Get("X-Frame-Options") != "DENY" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("security headers are missing: %v", h)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/open-api/auth/config", nil))
	if body := strings.TrimSpace(rec.Body.String()); body != `{"mode":"oidc","oidcLoginUrl":"/oauth2/authorization/passport","rolesManaged":true}` {
		t.Fatalf("auth config: %s", body)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/oauth2/authorization/passport", nil))
	if loc := rec.Header().Get("Location"); rec.Code != http.StatusFound || !strings.HasSuffix(loc, "/?error=provider_unavailable") {
		t.Fatalf("login: status %d, location %q", rec.Code, loc)
	}
}
