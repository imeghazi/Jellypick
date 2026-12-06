// Package apierr defines the error type shared by the service and HTTP layers,
// so a failure raised deep in the business logic can be translated to a
// response without leaking internal details.
package apierr

import (
	"errors"
	"fmt"
	"net/http"
)

// Kind groups errors by the HTTP status they should produce.
type Kind int

// The error kinds used across the API.
const (
	// KindBadRequest maps to 400 and means the request is malformed.
	KindBadRequest Kind = iota
	// KindUnauthorized maps to 401 and means the caller is not authenticated.
	KindUnauthorized
	// KindForbidden maps to 403 and means the caller lacks the permission.
	KindForbidden
	// KindNotFound maps to 404 and means the resource does not exist.
	KindNotFound
	// KindConflict maps to 409 and means the request collides with current state.
	KindConflict
	// KindTooManyRequests maps to 429 and means the rate limit was hit.
	KindTooManyRequests
	// KindInternal maps to 500 and means the server failed unexpectedly.
	KindInternal
	// KindServiceUnavailable maps to 503 and means a dependency is not configured.
	KindServiceUnavailable
	// KindMethodNotAllowed maps to 405 and means the path exists but not for the
	// request method.
	KindMethodNotAllowed
)

// Error is a structured API error. Message is safe to show to the client,
// Details carries optional structured context such as field names.
type Error struct {
	// Kind determines the HTTP status code.
	Kind Kind
	// Code is a stable machine readable identifier, for example "party_closed".
	Code string
	// Message is a human readable explanation safe to expose.
	Message string
	// Details holds optional structured context, serialised as JSON when present.
	Details any
}

// Error implements the error interface, returning the message and code.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// New builds an error of the given kind.
func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// BadRequest builds a 400 error.
func BadRequest(code, message string) *Error {
	return New(KindBadRequest, code, message)
}

// Unauthorized builds a 401 error.
func Unauthorized(code, message string) *Error {
	return New(KindUnauthorized, code, message)
}

// Forbidden builds a 403 error.
func Forbidden(code, message string) *Error {
	return New(KindForbidden, code, message)
}

// NotFound builds a 404 error.
func NotFound(code, message string) *Error {
	return New(KindNotFound, code, message)
}

// Conflict builds a 409 error.
func Conflict(code, message string) *Error {
	return New(KindConflict, code, message)
}

// TooManyRequests builds a 429 error.
func TooManyRequests(code, message string) *Error {
	return New(KindTooManyRequests, code, message)
}

// Internal builds a 500 error whose message must not leak internals.
func Internal(message string) *Error {
	return New(KindInternal, "internal_error", message)
}

// ServiceUnavailable builds a 503 error for an unconfigured dependency.
func ServiceUnavailable(code, message string) *Error {
	return New(KindServiceUnavailable, code, message)
}

// MethodNotAllowed builds a 405 error for a path that does not accept the method.
func MethodNotAllowed(code, message string) *Error {
	return New(KindMethodNotAllowed, code, message)
}

// WithDetails attaches structured context to an error and returns it, so it can
// be used inline while building an error.
func WithDetails(err *Error, details any) *Error {
	if err == nil {
		return nil
	}
	err.Details = details
	return err
}

// Status maps a kind to its HTTP status code. Unknown kinds become 500.
func (k Kind) Status() int {
	switch k {
	case KindBadRequest:
		return http.StatusBadRequest
	case KindUnauthorized:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindTooManyRequests:
		return http.StatusTooManyRequests
	case KindServiceUnavailable:
		return http.StatusServiceUnavailable
	case KindMethodNotAllowed:
		return http.StatusMethodNotAllowed
	default:
		return http.StatusInternalServerError
	}
}

// FromError extracts an *Error from any error, wrapping unknown errors as an
// internal failure so a raw driver message never reaches the client.
func FromError(err error) *Error {
	if err == nil {
		return nil
	}

	var apiErr *Error
	if errors.As(err, &apiErr) && apiErr != nil {
		return apiErr
	}

	return Internal("the request could not be completed")
}
