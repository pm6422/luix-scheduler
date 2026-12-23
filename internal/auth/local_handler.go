package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/account"
	luixauth "github.com/pm6422/luix-go/auth"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/config"
)

const localSubjectPrefix = "local:"

// LocalAuthHandler serves /open-api/auth/config and /open-api/auth/login.
type LocalAuthHandler struct {
	cfg     config.Config
	acctSvc *account.Service
	sm      *scs.SessionManager
	limiter loginLimiter
}

func NewLocalAuthHandler(cfg config.Config, acctSvc *account.Service, sm *scs.SessionManager) *LocalAuthHandler {
	return &LocalAuthHandler{cfg: cfg, acctSvc: acctSvc, sm: sm}
}

func (h *LocalAuthHandler) RegisterRoutes(r chi.Router) {
	r.Get("/open-api/auth/config", h.getConfig)
	r.Post("/open-api/auth/login", h.localLogin)
}

func (h *LocalAuthHandler) getConfig(w http.ResponseWriter, r *http.Request) {
	if h.cfg.IsLocalAuth() {
		web.WriteJSON(w, http.StatusOK, map[string]any{
			"mode":         "local",
			"oidcLoginUrl": nil,
		})
		return
	}
	web.WriteJSON(w, http.StatusOK, map[string]any{
		"mode":         "oidc",
		"oidcLoginUrl": "/oauth2/authorization/passport?prompt=login",
	})
}

func (h *LocalAuthHandler) localLogin(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.IsLocalAuth() {
		web.WriteError(w, http.StatusNotFound, "LOCAL_AUTH_DISABLED", "Local login is disabled in OIDC mode")
		return
	}
	expectedUser := strings.TrimSpace(h.cfg.AdminUsername)
	if expectedUser == "" {
		expectedUser = "admin"
	}
	expectedPass := h.cfg.AdminPassword
	if strings.TrimSpace(expectedPass) == "" {
		web.WriteError(w, http.StatusServiceUnavailable, "LOCAL_AUTH_MISCONFIGURED", "Admin password is not configured")
		return
	}

	if !h.limiter.allow(r.RemoteAddr, time.Now()) {
		w.Header().Set("Retry-After", "60")
		web.WriteError(w, http.StatusTooManyRequests, "TOO_MANY_ATTEMPTS", "Too many failed sign-in attempts; try again in a minute")
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	_ = web.DecodeOptionalJSON(r, &req)
	providedUser := strings.TrimSpace(req.Username)
	providedPass := req.Password

	userMatch := constantTimeEquals(expectedUser, providedUser)
	passMatch := constantTimeEquals(expectedPass, providedPass)
	if !userMatch || !passMatch {
		h.limiter.fail(r.RemoteAddr, time.Now())
		slog.Warn("rejected local login attempt", "username", providedUser)
		web.WriteError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid username or password")
		return
	}

	subject := localSubjectPrefix + expectedUser
	if _, err := h.acctSvc.UpsertLocalAdmin(r.Context(), subject, expectedUser); err != nil {
		slog.Error("failed to upsert local admin user", "err", err)
		web.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to sign in")
		return
	}

	if err := h.sm.RenewToken(r.Context()); err != nil {
		slog.Error("failed to renew session token", "err", err)
		web.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create session")
		return
	}
	h.sm.Put(r.Context(), luixauth.SessionKeySubject, subject)

	slog.Info("local admin signed in", "username", expectedUser)
	web.WriteJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func constantTimeEquals(expected, actual string) bool {
	a := sha256.Sum256([]byte(expected))
	b := sha256.Sum256([]byte(actual))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}
