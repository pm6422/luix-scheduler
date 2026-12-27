package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/service"
)

type AlertHandler struct {
	svc *service.AlertChannelService
}

func NewAlertHandler(svc *service.AlertChannelService) *AlertHandler {
	return &AlertHandler{svc: svc}
}

func (h *AlertHandler) RegisterRoutes(r chi.Router, requireAdmin func(http.Handler) http.Handler) {
	r.Route("/api/alerts", func(r chi.Router) {
		r.Get("/", h.list)
		r.Get("/{id}", h.getForm)

		r.Group(func(r chi.Router) {
			r.Use(requireAdmin)
			r.Post("/", h.create)
			r.Put("/{id}", h.update)
			r.Post("/{id}/toggle", h.toggle)
			r.Post("/{id}/test", h.test)
			r.Delete("/{id}", h.delete)
		})
	})
}

func (h *AlertHandler) list(w http.ResponseWriter, r *http.Request) {
	views, err := h.svc.ListAllViews(r.Context())
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, views)
}

func (h *AlertHandler) getForm(w http.ResponseWriter, r *http.Request) {
	form, err := h.svc.ToEditForm(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, form)
}

func (h *AlertHandler) create(w http.ResponseWriter, r *http.Request) {
	var form service.AlertChannelForm
	if err := web.DecodeJSON(r, &form); err != nil {
		web.WriteError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid request body")
		return
	}
	if _, err := h.svc.Create(r.Context(), form); err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteOK(w)
}

func (h *AlertHandler) update(w http.ResponseWriter, r *http.Request) {
	var form service.AlertChannelForm
	if err := web.DecodeJSON(r, &form); err != nil {
		web.WriteError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid request body")
		return
	}
	id := chi.URLParam(r, "id")
	form.ID = id
	if _, err := h.svc.Update(r.Context(), id, form); err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteOK(w)
}

func (h *AlertHandler) toggle(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.ToggleEnabled(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, view)
}

func (h *AlertHandler) test(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.SendTestPush(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, res)
}

func (h *AlertHandler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteNoContent(w)
}
