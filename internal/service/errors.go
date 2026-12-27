package service

import (
	"errors"
	"net/http"

	"github.com/pm6422/luix-go/web"
)

// AppError maps service-layer failures cleanly to HTTP statuses and ApiError JSON payloads.
type AppError struct {
	Status  int
	Code    string
	Message string
}

func (e *AppError) Error() string { return e.Message }

func BadRequest(msg string) *AppError {
	return &AppError{Status: http.StatusBadRequest, Code: "INVALID_ARGUMENT", Message: msg}
}

func Conflict(msg string) *AppError {
	return &AppError{Status: http.StatusConflict, Code: "DATA_CONFLICT", Message: msg}
}

func NotFound(msg string) *AppError {
	return &AppError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: msg}
}

func Unauthorized(msg string) *AppError {
	return &AppError{Status: http.StatusUnauthorized, Code: "UNAUTHORIZED", Message: msg}
}

// WriteError writes an AppError or logs any other error and answers HTTP 500 without its details.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		web.WriteError(w, appErr.Status, appErr.Code, appErr.Message)
		return
	}
	web.WriteInternalError(w, r, err)
}
