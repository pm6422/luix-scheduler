package api

import (
	"net/http"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/pm6422/luix-go/account"
	luixauth "github.com/pm6422/luix-go/auth"
	"github.com/pm6422/luix-go/web"
)

// Deps bundles all handlers and auth middleware needed to assemble the HTTP router.
type Deps struct {
	SessionManager       *scs.SessionManager
	AdaptiveSecureCookie bool // when true, marks the session cookie Secure per-request on HTTPS requests
	AccountService       *account.Service
	AccountHandler       *account.Handler
	LocalAuth            *luixauth.LocalHandler // nil in OIDC mode
	OIDCHandler          *luixauth.OIDCHandler  // nil in local auth mode
	JobHandler           *JobHandler
	CredHandler          *CredentialHandler
	VarHandler           *VariableHandler
	AlertHandler         *AlertHandler
	LogHandler           *LogHandler
	DashHandler          *DashboardHandler
	Callback             *CallbackHandler
	StaticDir            string
}

// NewRouter builds the HTTP router and its access rules.
func NewRouter(deps Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RealIP, middleware.Recoverer, web.SecurityHeaders)
	if deps.AdaptiveSecureCookie && deps.SessionManager != nil {
		r.Use(web.AdaptiveSecureCookieMiddleware(deps.SessionManager.Cookie.Name))
	}
	r.Use(deps.SessionManager.LoadAndSave)
	r.Use(luixauth.SessionSyncMiddleware(deps.SessionManager, deps.AccountService, "/api/", "/?error=account_disabled"))

	requireAuth := luixauth.RequireAuth("/api/", "/")
	requireAdmin := luixauth.RequireRole(account.DefaultAdminRole, "/api/", "/")

	// Signing in and out
	r.Group(func(r chi.Router) {
		r.Use(web.NoStoreMiddleware)
		if deps.OIDCHandler != nil {
			deps.OIDCHandler.RegisterRoutes(r)
		} else {
			deps.LocalAuth.RegisterRoutes(r)
		}
	})

	// Public async callback endpoint (authenticated via per-run SHA-256 callback token)
	deps.Callback.RegisterRoutes(r)

	// Authenticated API endpoints (ROLE_ADMIN or ROLE_VIEWER)
	r.Group(func(r chi.Router) {
		r.Use(web.NoStoreMiddleware, requireAuth)
		deps.AccountHandler.RegisterAuthenticatedRoutes(r)
		deps.DashHandler.RegisterRoutes(r)
		deps.JobHandler.RegisterRoutes(r, requireAdmin)
		deps.AlertHandler.RegisterRoutes(r, requireAdmin)
		deps.LogHandler.RegisterRoutes(r, requireAdmin)
	})

	// Admin-only management API endpoints (ROLE_ADMIN)
	r.Group(func(r chi.Router) {
		r.Use(web.NoStoreMiddleware, requireAdmin)
		deps.AccountHandler.RegisterAdminRoutes(r)
		deps.CredHandler.RegisterRoutes(r)
		if deps.VarHandler != nil {
			deps.VarHandler.RegisterRoutes(r)
		}
	})

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		web.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	// The older address, kept for monitors that still use it.
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		web.WriteJSON(w, http.StatusOK, map[string]string{"status": "UP"})
	})

	// SPA static files & history fallback
	spa := web.SPAHandler(deps.StaticDir, []string{"/api/"})
	r.NotFound(spa.ServeHTTP)

	return r
}
