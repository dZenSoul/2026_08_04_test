// Package domain contains business entities and errors independent of transport and storage.
package domain

import "errors"

var (
	ErrValidation       = errors.New("validation failed")
	ErrNotFound         = errors.New("resource not found")
	ErrConflict         = errors.New("resource conflict")
	ErrUnauthorized     = errors.New("authentication required")
	ErrForbidden        = errors.New("access forbidden")
	ErrEmailUnavailable = errors.New("email service unavailable")
)
