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
	OIDCOrigin           string                 // scheme://host derived from OIDC issuer URI
	RolesManaged         bool                   // roles come from the identity provider, so they cannot be edited here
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

	// Public auth & account discovery endpoints
	if deps.LocalAuth != nil {
		r.Get("/open-api/auth/config", luixauth.ConfigHandler(""))
		r.Post("/open-api/auth/login", deps.LocalAuth.HandleLogin)
	} else {
		r.Get("/open-api/auth/config", func(w http.ResponseWriter, _ *http.Request) {
			resp := map[string]any{
				"mode": "oidc", "oidcLoginUrl": "/oauth2/authorization/passport", "rolesManaged": deps.RolesManaged,
			}
			if deps.OIDCOrigin != "" {
				resp["oidcOrigin"] = deps.OIDCOrigin
			}
			web.WriteJSON(w, http.StatusOK, resp)
		})
		r.Post("/open-api/auth/login", func(w http.ResponseWriter, _ *http.Request) {
			web.WriteError(w, http.StatusNotFound, "LOCAL_AUTH_DISABLED", "Local login is disabled in OIDC mode")
		})
	}
	r.Group(func(r chi.Router) {
		r.Use(web.NoStoreMiddleware)
		deps.AccountHandler.RegisterPublicRoutes(r)
	})

	if deps.OIDCHandler != nil {
		r.Get("/oauth2/authorization/passport", deps.OIDCHandler.HandleLogin)
		r.Get("/login/oauth2/code/passport", deps.OIDCHandler.HandleCallback)
		r.Get("/logout", deps.OIDCHandler.HandleLogout)
		r.Post("/logout", deps.OIDCHandler.HandleLogout)
		// Passport reports here that the user signed out of, or switched accounts in, another application.
		r.Post("/open-api/auth/backchannel-logout", deps.OIDCHandler.HandleBackchannelLogout)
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
	spa := web.SPAHandler(deps.StaticDir, []string{"/api/", "/open-api/", "/oauth2/", "/login/"})
	r.NotFound(spa.ServeHTTP)

	return r
}
