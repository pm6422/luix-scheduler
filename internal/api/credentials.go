package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/service"
)

type CredentialHandler struct {
	svc *service.CredentialService
}

func NewCredentialHandler(svc *service.CredentialService) *CredentialHandler {
	return &CredentialHandler{svc: svc}
}

func (h *CredentialHandler) RegisterRoutes(r chi.Router) {
	r.Route("/api/credentials", func(r chi.Router) {
		r.Get("/", h.list)
		r.Get("/{id}", h.getForm)
		r.Post("/", h.create)
		r.Put("/{id}", h.update)
		r.Delete("/{id}", h.delete)
		r.Post("/{id}/test", h.test)
	})
}

func (h *CredentialHandler) list(w http.ResponseWriter, r *http.Request) {
	views, err := h.svc.ListAllViews(r.Context())
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, views)
}

func (h *CredentialHandler) getForm(w http.ResponseWriter, r *http.Request) {
	form, err := h.svc.ToEditForm(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, form)
}

func (h *CredentialHandler) create(w http.ResponseWriter, r *http.Request) {
	var form service.CredentialForm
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

func (h *CredentialHandler) update(w http.ResponseWriter, r *http.Request) {
	var form service.CredentialForm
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

func (h *CredentialHandler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteNoContent(w)
}

func (h *CredentialHandler) test(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TestURL string `json:"testUrl"`
	}
	_ = web.DecodeOptionalJSON(r, &req)
	res, err := h.svc.TestCredential(r.Context(), chi.URLParam(r, "id"), req.TestURL)
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, res)
}
