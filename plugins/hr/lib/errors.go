package lib

import "errors"

var (
	errPoolMissing = errors.New("pg database pool not found; is lariv.pgdb installed?")

	// ValidationError is a user-fixable validation problem; rendered as 422.
	ErrValidation = errors.New("validation failed")
	// NotFoundError is a missing record; rendered as 404.
	ErrNotFound = errors.New("not found")
	// ForbiddenError is an authorization failure; rendered as 403.
	ErrForbidden = errors.New("forbidden")
)

func validationErr(msg string) error { return &ValidationError{Msg: msg} }

// ValidationError carries a user-facing message.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// NotFoundError wraps a not-found record.
type NotFoundError struct{ What string }

func (e *NotFoundError) Error() string { return "not found: " + e.What }

// ForbiddenError wraps an authorization failure.
type ForbiddenError struct{ Msg string }

func (e *ForbiddenError) Error() string { return e.Msg }
