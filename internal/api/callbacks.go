package api

import (
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/service"
)

const maxCallbackBody = 4 << 20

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
	body, err := io.ReadAll(io.LimitReader(r.Body, maxCallbackBody))
	if err != nil {
		service.WriteError(w, r, service.BadRequest("The callback body could not be read"))
		return
	}
	payload, err := service.ParseCallback(r.URL.Query().Get("status"), r.Header.Get("Content-Type"), body)
	if err != nil {
		service.WriteError(w, r, err)
		return
	}

	res, err := h.svc.HandleCallback(r.Context(), chi.URLParam(r, "runId"), token, payload)
	if err != nil {
		service.WriteError(w, r, err)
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
