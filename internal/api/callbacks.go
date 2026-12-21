package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/service"
)

type CallbackHandler struct {
	svc *service.AsyncCallbackService
}

func NewCallbackHandler(svc *service.AsyncCallbackService) *CallbackHandler {
	return &CallbackHandler{svc: svc}
}

func (h *CallbackHandler) RegisterRoutes(r chi.Router) {
	r.Post("/api/callbacks/{runId}", h.completeRun)
}

func (h *CallbackHandler) completeRun(w http.ResponseWriter, r *http.Request) {
	token := extractCallbackToken(r.Header.Get("X-Job-Callback-Token"), r.Header.Get("Authorization"))
	var payload service.CallbackPayload
	_ = web.DecodeOptionalJSON(r, &payload)

	res, err := h.svc.HandleCallback(r.Context(), chi.URLParam(r, "runId"), token, &payload)
	if err != nil {
		service.WriteError(w, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, res)
}

func extractCallbackToken(callbackHeader, authHeader string) string {
	if tok := strings.TrimSpace(callbackHeader); tok != "" {
		return tok
	}
	if len(authHeader) >= 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
		return strings.TrimSpace(authHeader[7:])
	}
	return ""
}
