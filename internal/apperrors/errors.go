package apperrors

import "fmt"

// AppError represents an application-level error with HTTP status
type AppError struct {
	HTTPStatus int
	Code       string
	Message    string
}

func (e *AppError) Error() string {
	return fmt.Sprintf("%s (%d): %s", e.Code, e.HTTPStatus, e.Message)
}

func NewBadRequest(code, message string) *AppError {
	return &AppError{HTTPStatus: 400, Code: code, Message: message}
}

func NewConflict(code, message string) *AppError {
	return &AppError{HTTPStatus: 409, Code: code, Message: message}
}

func NewNotFound(code, message string) *AppError {
	return &AppError{HTTPStatus: 404, Code: code, Message: message}
}

func NewInternal(code, message string) *AppError {
	return &AppError{HTTPStatus: 500, Code: code, Message: message}
}
