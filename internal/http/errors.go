package http

import "hh_nas/internal/apperrors"

// AppError is re-exported from apperrors for convenience
type AppError = apperrors.AppError

// NewBadRequest is re-exported from apperrors
func NewBadRequest(code, message string) *AppError {
	return apperrors.NewBadRequest(code, message)
}

// NewConflict is re-exported from apperrors
func NewConflict(code, message string) *AppError {
	return apperrors.NewConflict(code, message)
}

// NewNotFound is re-exported from apperrors
func NewNotFound(code, message string) *AppError {
	return apperrors.NewNotFound(code, message)
}

// NewInternal is re-exported from apperrors
func NewInternal(code, message string) *AppError {
	return apperrors.NewInternal(code, message)
}
