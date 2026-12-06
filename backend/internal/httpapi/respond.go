package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/imeghazi/jellypick/backend/internal/apierr"
)

// errorEnvelope is the shape of every error response body.
type errorEnvelope struct {
	// Error holds the structured error details.
	Error errorBody `json:"error"`
}

// errorBody is the payload of the error envelope.
type errorBody struct {
	// Code is the stable machine readable error identifier.
	Code string `json:"code"`
	// Message is the human readable explanation.
	Message string `json:"message"`
	// Details carries optional structured context, omitted when absent.
	Details any `json:"details,omitempty"`
}

// writeJSON serialises payload and sends it with the given status code.
// It reports an encoding failure so the caller can log it, but the status line
// and headers are already sent by the time encoding can fail.
func writeJSON(w http.ResponseWriter, status int, payload any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if payload == nil {
		return nil
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		return err
	}
	return nil
}

// writeError translates an API error into the error envelope and sends it.
// A nil error is treated as an internal failure so a caller cannot accidentally
// emit an empty 200 response.
func writeError(w http.ResponseWriter, logger *slog.Logger, err *apierr.Error) {
	if err == nil {
		err = apierr.Internal("the request could not be completed")
	}

	body := errorEnvelope{Error: errorBody{
		Code:    err.Code,
		Message: err.Message,
		Details: err.Details,
	}}

	if writeErr := writeJSON(w, err.Kind.Status(), body); writeErr != nil {
		logger.Error("writing the error response failed",
			"error_code", err.Code,
			"write_error", writeErr.Error())
	}
}

// decodeJSON reads a JSON request body into dst, rejecting payloads that are
// too large, malformed or not a JSON object. It reports an API error suitable
// for the error envelope.
func decodeJSON(r *http.Request, dst any, maxBytes int64) *apierr.Error {
	if r.Body == nil {
		return apierr.BadRequest("empty_body", "a JSON body is required")
	}

	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return apierr.BadRequest("empty_body", "a JSON body is required")
		}
		return apierr.WithDetails(
			apierr.BadRequest("invalid_json", "the request body is not valid JSON"),
			map[string]string{"reason": err.Error()},
		)
	}
	return nil
}
