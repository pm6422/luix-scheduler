package api

import (
	"net/http"
	"strings"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/pm6422/luix-go/account"
	luixauth "github.com/pm6422/luix-go/auth"
	"github.com/pm6422/luix-go/web"
	localauth "github.com/pm6422/luix-scheduler/internal/auth"
)

// RouterDeps bundles all handlers and auth middleware needed to assemble the HTTP router.
type RouterDeps struct {
	SessionManager       *scs.SessionManager
	AdaptiveSecureCookie bool // when true, marks the session cookie Secure per-request on HTTPS requests
	AccountService       *account.Service
	AccountHandler       *account.Handler
	LocalAuth            *localauth.LocalAuthHandler
	OIDCHandler          *luixauth.OIDCHandler // nil in local auth mode
	JobHandler           *JobHandler
	CredHandler          *CredentialHandler
	AlertHandler         *AlertHandler
	LogHandler           *LogHandler
	DashHandler          *DashboardHandler
	Callback             *CallbackHandler
	StaticDir            string
}

// NewRouter builds the full chi HTTP router matching SecurityConfiguration.java rules 1:1.
func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	if deps.AdaptiveSecureCookie && deps.SessionManager != nil {
		r.Use(adaptiveSecureCookieMiddleware(deps.SessionManager.Cookie.Name))
	}
	r.Use(deps.SessionManager.LoadAndSave)
	r.Use(luixauth.SessionSyncMiddleware(deps.SessionManager, deps.AccountService, "/api/", "/?error=account_disabled"))

	requireAuth := luixauth.RequireAuth("/api/", "/")
	requireAdmin := luixauth.RequireRole(account.DefaultAdminRole, "/api/", "/")

	// Public auth & account discovery endpoints
	deps.LocalAuth.RegisterRoutes(r)
	r.Group(func(r chi.Router) {
		r.Use(noStoreMiddleware)
		deps.AccountHandler.RegisterPublicRoutes(r)
	})

	if deps.OIDCHandler != nil {
		r.Get("/oauth2/authorization/passport", deps.OIDCHandler.HandleLogin)
		r.Get("/login/oauth2/code/passport", deps.OIDCHandler.HandleCallback)
		r.Get("/logout", deps.OIDCHandler.HandleLogout)
		r.Post("/logout", deps.OIDCHandler.HandleLogout)
	} else {
		logout := luixauth.LocalLogoutHandler(deps.SessionManager)
		r.Get("/logout", logout)
		r.Post("/logout", logout)
	}

	// Public async callback endpoint (authenticated via per-run SHA-256 callback token)
	deps.Callback.RegisterRoutes(r)

	// Authenticated API endpoints (ROLE_ADMIN or ROLE_VIEWER)
	r.Group(func(r chi.Router) {
		r.Use(requireAuth)
		deps.AccountHandler.RegisterAuthenticatedRoutes(r)
		deps.DashHandler.RegisterRoutes(r)
		deps.JobHandler.RegisterRoutes(r, requireAdmin)
		deps.AlertHandler.RegisterRoutes(r, requireAdmin)
		deps.LogHandler.RegisterRoutes(r, requireAdmin)
	})

	// Admin-only management API endpoints (ROLE_ADMIN)
	r.Group(func(r chi.Router) {
		r.Use(requireAdmin)
		deps.AccountHandler.RegisterAdminRoutes(r)
		deps.CredHandler.RegisterRoutes(r)
	})

	// Health probe
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		web.WriteJSON(w, http.StatusOK, map[string]string{"status": "UP"})
	})

	// SPA static files & history fallback
	spa := web.SPAHandler(deps.StaticDir, []string{"/api/", "/open-api/", "/oauth2/", "/login/"})
	r.NotFound(spa.ServeHTTP)

	return r
}

func noStoreMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func adaptiveSecureCookieMiddleware(cookieName string) func(http.Handler) http.Handler {
	prefix := cookieName + "="
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isHTTPSRequest(r) {
				next.ServeHTTP(w, r)
				return
			}
			sw := &secureCookieResponseWriter{
				ResponseWriter: w,
				prefix:         prefix,
			}
			next.ServeHTTP(sw, r)
			if !sw.applied {
				sw.apply()
			}
		})
	}
}

type secureCookieResponseWriter struct {
	http.ResponseWriter
	prefix  string
	applied bool
}

func (sw *secureCookieResponseWriter) WriteHeader(code int) {
	sw.apply()
	sw.ResponseWriter.WriteHeader(code)
}

func (sw *secureCookieResponseWriter) Write(b []byte) (int, error) {
	sw.apply()
	return sw.ResponseWriter.Write(b)
}

func (sw *secureCookieResponseWriter) Unwrap() http.ResponseWriter {
	return sw.ResponseWriter
}

func (sw *secureCookieResponseWriter) apply() {
	if sw.applied {
		return
	}
	sw.applied = true
	cookies := sw.Header()["Set-Cookie"]
	for i, c := range cookies {
		if strings.HasPrefix(c, sw.prefix) && !strings.Contains(strings.ToLower(c), "; secure") {
			cookies[i] = c + "; Secure"
		}
	}
}

func isHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if xfp := r.Header.Get("X-Forwarded-Proto"); xfp != "" {
		first := strings.TrimSpace(strings.Split(xfp, ",")[0])
		if strings.EqualFold(first, "https") {
			return true
		}
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Ssl")), "on") {
		return true
	}
	if fwd := r.Header.Get("Forwarded"); fwd != "" {
		for _, part := range strings.Split(strings.ToLower(fwd), ";") {
			part = strings.TrimSpace(part)
			if part == "proto=https" || strings.Contains(part, ",proto=https") {
				return true
			}
		}
	}
	return false
}
