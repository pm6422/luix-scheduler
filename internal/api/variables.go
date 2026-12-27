package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/service"
)

type VariableHandler struct {
	svc *service.VariableService
}

func NewVariableHandler(svc *service.VariableService) *VariableHandler {
	return &VariableHandler{svc: svc}
}

func (h *VariableHandler) RegisterRoutes(r chi.Router) {
	r.Route("/api/variables", func(r chi.Router) {
		r.Get("/", h.list)
		r.Get("/{id}", h.getForm)
		r.Post("/", h.create)
		r.Put("/{id}", h.update)
		r.Delete("/{id}", h.delete)
	})
}

func (h *VariableHandler) list(w http.ResponseWriter, r *http.Request) {
	views, err := h.svc.ListAllViews(r.Context())
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, views)
}

func (h *VariableHandler) getForm(w http.ResponseWriter, r *http.Request) {
	form, err := h.svc.ToEditForm(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, form)
}

func (h *VariableHandler) create(w http.ResponseWriter, r *http.Request) {
	var form service.VariableForm
	if err := web.DecodeJSON(r, &form); err != nil {
		web.WriteError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid request body")
		return
	}
	view, err := h.svc.Create(r.Context(), form)
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, view)
}

func (h *VariableHandler) update(w http.ResponseWriter, r *http.Request) {
	var form service.VariableForm
	if err := web.DecodeJSON(r, &form); err != nil {
		web.WriteError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid request body")
		return
	}
	id := chi.URLParam(r, "id")
	form.ID = id
	view, err := h.svc.Update(r.Context(), id, form)
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, view)
}

func (h *VariableHandler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteNoContent(w)
}
