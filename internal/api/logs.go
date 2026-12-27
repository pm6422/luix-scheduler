package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/service"
)

type LogHandler struct {
	svc *service.ExecutionService
}

func NewLogHandler(svc *service.ExecutionService) *LogHandler {
	return &LogHandler{svc: svc}
}

func (h *LogHandler) RegisterRoutes(r chi.Router, requireAdmin func(http.Handler) http.Handler) {
	r.Route("/api/logs", func(r chi.Router) {
		r.Get("/", h.list)
		r.Get("/{id}", h.detail)

		r.Group(func(r chi.Router) {
			r.Use(requireAdmin)
			r.Get("/cleanup/preview", h.previewCleanup)
			r.Post("/cleanup", h.cleanup)
			r.Delete("/{id}", h.delete)
		})
	})
}

func (h *LogHandler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := parseIntQuery(q.Get("page"), 0)
	size := parseIntQuery(q.Get("size"), 20)
	result, err := h.svc.FindPage(r.Context(), q.Get("jobId"), q.Get("status"), page, size)
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	hasRunning, _ := h.svc.HasRunning(r.Context())
	web.WriteJSON(w, http.StatusOK, map[string]any{
		"page":       result,
		"hasRunning": hasRunning,
	})
}

func (h *LogHandler) detail(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.GetByID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, view)
}

func (h *LogHandler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteByID(r.Context(), chi.URLParam(r, "id")); err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteNoContent(w)
}

func (h *LogHandler) previewCleanup(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var older *int
	if raw := q.Get("olderThanHours"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			web.WriteError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "olderThanHours must be a whole number")
			return
		}
		older = &n
	}
	preview, err := h.svc.PreviewCleanup(r.Context(), q.Get("jobId"), q.Get("status"), older)
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, preview)
}

func (h *LogHandler) cleanup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		JobID          string `json:"jobId"`
		Status         string `json:"status"`
		OlderThanHours *int   `json:"olderThanHours"`
	}
	// Without its filters this request would delete every log.
	if err := web.DecodeOptionalJSON(r, &req); err != nil {
		web.WriteError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid request body")
		return
	}
	deleted, err := h.svc.Cleanup(r.Context(), req.JobID, req.Status, req.OlderThanHours)
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, map[string]int64{"deletedCount": deleted})
}

func parseIntQuery(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}
