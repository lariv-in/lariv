package lib

import "errors"

var (
	errPoolMissing = errors.New("pg database pool not found; is lariv.pgdb installed?")

	// ErrValidation is a sentinel for user-fixable validation problems; rendered as HTTP 422.
	ErrValidation = errors.New("validation failed")
	// ErrNotFound is a sentinel for missing records; rendered as HTTP 404.
	ErrNotFound = errors.New("not found")
	// ErrForbidden is a sentinel for authorization failures; rendered as HTTP 403.
	ErrForbidden = errors.New("forbidden")
)

func validationErr(msg string) error { return &ValidationError{Msg: msg} }

// ValidationError carries a user-facing validation message; statusFor maps it to HTTP 422.
type ValidationError struct{ Msg string }

// Error implements the error interface.
func (e *ValidationError) Error() string { return e.Msg }

// NotFoundError wraps a missing record label; statusFor maps it to HTTP 404.
type NotFoundError struct{ What string }

// Error implements the error interface.
func (e *NotFoundError) Error() string { return "not found: " + e.What }

// ForbiddenError wraps an authorization failure message; statusFor maps it to HTTP 403.
type ForbiddenError struct{ Msg string }

// Error implements the error interface.
func (e *ForbiddenError) Error() string { return e.Msg }
