package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteError(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		body   string
	}{
		{NotFound("Job not found"), http.StatusNotFound, `{"error":"NOT_FOUND","message":"Job not found"}`},
		{errors.New("column secret does not exist"), http.StatusInternalServerError, `{"error":"INTERNAL_ERROR","message":"Internal server error"}`},
	} {
		rec := httptest.NewRecorder()
		WriteError(rec, httptest.NewRequest(http.MethodGet, "/api/jobs", nil), tc.err)
		if body := strings.TrimSpace(rec.Body.String()); rec.Code != tc.status || body != tc.body {
			t.Errorf("got %d %s", rec.Code, body)
		}
	}
}
