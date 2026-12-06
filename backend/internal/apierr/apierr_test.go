package apierr

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

// TestKindStatus maps every kind to its expected HTTP status code.
func TestKindStatus(t *testing.T) {
	tests := []struct {
		kind Kind
		want int
	}{
		{KindBadRequest, http.StatusBadRequest},
		{KindUnauthorized, http.StatusUnauthorized},
		{KindForbidden, http.StatusForbidden},
		{KindNotFound, http.StatusNotFound},
		{KindConflict, http.StatusConflict},
		{KindTooManyRequests, http.StatusTooManyRequests},
		{KindServiceUnavailable, http.StatusServiceUnavailable},
		{KindMethodNotAllowed, http.StatusMethodNotAllowed},
		{KindInternal, http.StatusInternalServerError},
		{Kind(99), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		if got := tt.kind.Status(); got != tt.want {
			t.Errorf("Kind(%d).Status() = %d, want %d", tt.kind, got, tt.want)
		}
	}
}

// TestFromErrorUnwraps checks that an API error nested inside a wrapped error
// is still recognised, and that anything else becomes an internal failure.
func TestFromErrorUnwraps(t *testing.T) {
	sentinel := Forbidden("not_a_member", "you are not a member of this party")
	wrapped := fmt.Errorf("loading the party: %w", sentinel)

	got := FromError(wrapped)
	if got != sentinel {
		t.Errorf("FromError returned %v, want the original API error", got)
	}
}

// TestFromErrorHidesUnknownFailures checks that a raw error never reaches the
// client with its original message.
func TestFromErrorHidesUnknownFailures(t *testing.T) {
	got := FromError(errors.New("pq: duplicate key value violates unique constraint \"users_email_key\""))

	if got.Kind != KindInternal {
		t.Errorf("kind = %v, want internal", got.Kind)
	}
	if got.Code != "internal_error" {
		t.Errorf("code = %q, want internal_error", got.Code)
	}
	if got.Message == "pq: duplicate key value violates unique constraint \"users_email_key\"" {
		t.Error("the original driver message leaked into the response")
	}
}

// TestFromErrorNilReturnsNil checks the nil guard used by callers that pass an
// error through unconditionally.
func TestFromErrorNilReturnsNil(t *testing.T) {
	if got := FromError(nil); got != nil {
		t.Errorf("FromError(nil) = %v, want nil", got)
	}
}

// TestWithDetails checks that details are attached and that a nil error stays nil.
func TestWithDetails(t *testing.T) {
	err := WithDetails(BadRequest("invalid_field", "the name is required"), map[string]string{"name": "required"})
	if err == nil {
		t.Fatal("WithDetails returned nil for a non nil error")
	}
	if err.Details == nil {
		t.Error("details were not attached")
	}
	if WithDetails(nil, "x") != nil {
		t.Error("WithDetails turned a nil error into a non nil one")
	}
}

// TestErrorString checks the human readable rendering used in server logs.
func TestErrorString(t *testing.T) {
	err := NotFound("party_not_found", "no such party")
	if err.Error() != "party_not_found: no such party" {
		t.Errorf("Error() = %q, want the code and message", err.Error())
	}

	var nilErr *Error
	if nilErr.Error() != "<nil>" {
		t.Errorf("nil Error() = %q, want <nil>", nilErr.Error())
	}
}
