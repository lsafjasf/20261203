package main

import "net/http"

type AppError struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (e *AppError) Error() string {
	return e.Message
}

func badInput(message string) *AppError {
	return &AppError{Status: http.StatusBadRequest, Code: "invalid_input", Message: message}
}

func notFound(message string) *AppError {
	return &AppError{Status: http.StatusNotFound, Code: "not_found", Message: message}
}

func conflictError(code, message string) *AppError {
	return &AppError{Status: http.StatusConflict, Code: code, Message: message}
}

func unavailable(message string) *AppError {
	return &AppError{Status: http.StatusServiceUnavailable, Code: "submission_failed", Message: message}
}
