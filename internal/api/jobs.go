package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/engine"
	"github.com/pm6422/luix-scheduler/internal/service"
)

type JobHandler struct {
	svc *service.JobService
}

func NewJobHandler(svc *service.JobService) *JobHandler {
	return &JobHandler{svc: svc}
}

func (h *JobHandler) RegisterRoutes(r chi.Router, requireAdmin func(http.Handler) http.Handler) {
	r.Route("/api/jobs", func(r chi.Router) {
		r.Get("/", h.list)
		r.Get("/groups", h.groups)
		r.Get("/{id}", h.getForm)

		r.Group(func(r chi.Router) {
			r.Use(requireAdmin)
			r.Post("/", h.create)
			r.Put("/{id}", h.update)
			r.Post("/{id}/toggle", h.toggle)
			r.Post("/{id}/run", h.triggerNow)
			r.Delete("/{id}", h.delete)
			r.Post("/cron-preview", h.previewCron)
		})
	})
}

func (h *JobHandler) list(w http.ResponseWriter, r *http.Request) {
	views, err := h.svc.ListJobs(r.Context(), r.URL.Query().Get("group"), r.URL.Query().Get("q"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, views)
}

func (h *JobHandler) groups(w http.ResponseWriter, r *http.Request) {
	groups, err := h.svc.ListProjectGroups(r.Context())
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, groups)
}

func (h *JobHandler) getForm(w http.ResponseWriter, r *http.Request) {
	form, err := h.svc.ToEditForm(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, form)
}

func (h *JobHandler) create(w http.ResponseWriter, r *http.Request) {
	var form service.JobForm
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

func (h *JobHandler) update(w http.ResponseWriter, r *http.Request) {
	var form service.JobForm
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

func (h *JobHandler) toggle(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.ToggleEnabled(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, view)
}

func (h *JobHandler) triggerNow(w http.ResponseWriter, r *http.Request) {
	runID, jobName, err := h.svc.TriggerNow(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, map[string]string{
		"runId":   runID,
		"jobName": jobName,
	})
}

func (h *JobHandler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		service.WriteError(w, r, err)
		return
	}
	web.WriteNoContent(w)
}

func (h *JobHandler) previewCron(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CronExpr string `json:"cronExpr"`
		Timezone string `json:"timezone"`
	}
	if err := web.DecodeJSON(r, &req); err != nil {
		web.WriteJSON(w, http.StatusOK, map[string]any{"nextRuns": []string{}, "error": "Invalid request body"})
		return
	}
	runs, err := engine.PreviewNextRuns(req.CronExpr, req.Timezone, 5)
	if err != nil {
		web.WriteJSON(w, http.StatusOK, map[string]any{"nextRuns": []string{}, "error": err.Error()})
		return
	}
	web.WriteJSON(w, http.StatusOK, map[string]any{"nextRuns": runs, "error": nil})
}
