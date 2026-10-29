package bizverify

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

// APIError is the base error type for all BizVerify API errors.
type APIError struct {
	Message    string      `json:"message"`
	Code       string      `json:"code"`
	StatusCode int         `json:"status_code"`
	Details    interface{} `json:"details,omitempty"`
	// Suggestion is an optional, actionable hint from the API on how to resolve
	// the error (e.g. which endpoint to call next). Empty when not provided.
	Suggestion string `json:"suggestion,omitempty"`
}

// Error codes the SDK treats specially.
const (
	// ErrCodeIdempotencyConflict is returned (HTTP 409) when a request with the
	// same Idempotency-Key is still being processed.
	ErrCodeIdempotencyConflict = "IDEMPOTENCY_CONFLICT"
	// ErrCodeUnexpectedResponse is returned when the API response does not have
	// the shape the SDK needs (e.g. a pending verify without a job_id).
	ErrCodeUnexpectedResponse = "UNEXPECTED_RESPONSE"
)

func (e *APIError) Error() string {
	return fmt.Sprintf("bizverify: %s (code=%s, status=%d)", e.Message, e.Code, e.StatusCode)
}

type AuthenticationError struct{ *APIError }
type AuthorizationError struct{ *APIError }
type ValidationError struct{ *APIError }
type NotFoundError struct{ *APIError }
type InsufficientCreditsError struct{ *APIError }
type ConflictError struct{ *APIError }
type InternalError struct{ *APIError }
type TimeoutError struct{ *APIError }

type RateLimitError struct {
	*APIError
	RetryAfter int
}

// JobFailedError is returned by VerifyAndWait when the async job fails.
type JobFailedError struct {
	*APIError
	JobID string
	// CreditsRefunded reports whether the job's credits were refunded, when the
	// API says so (nil if the status response did not include it).
	CreditsRefunded *bool
}

// IdempotencyConflictError is returned for a 409 IDEMPOTENCY_CONFLICT: a request
// with the same Idempotency-Key is still in flight. Retry later with the same key
// to receive the original response.
type IdempotencyConflictError struct{ *ConflictError }

func (e *AuthenticationError) Unwrap() error      { return e.APIError }
func (e *AuthorizationError) Unwrap() error       { return e.APIError }
func (e *ValidationError) Unwrap() error          { return e.APIError }
func (e *NotFoundError) Unwrap() error            { return e.APIError }
func (e *InsufficientCreditsError) Unwrap() error { return e.APIError }
func (e *ConflictError) Unwrap() error            { return e.APIError }
func (e *InternalError) Unwrap() error            { return e.APIError }
func (e *TimeoutError) Unwrap() error             { return e.APIError }
func (e *RateLimitError) Unwrap() error           { return e.APIError }
func (e *JobFailedError) Unwrap() error           { return e.APIError }
func (e *IdempotencyConflictError) Unwrap() error { return e.ConflictError }

// IsIdempotencyConflict reports whether err is a 409 IDEMPOTENCY_CONFLICT error.
func IsIdempotencyConflict(err error) bool {
	var ice *IdempotencyConflictError
	if errors.As(err, &ice) {
		return true
	}
	var base *APIError
	return errors.As(err, &base) && base.StatusCode == 409 && base.Code == ErrCodeIdempotencyConflict
}

type errorResponseBody struct {
	ErrorData struct {
		Code       string      `json:"code"`
		Message    string      `json:"message"`
		Details    interface{} `json:"details,omitempty"`
		Suggestion string      `json:"suggestion,omitempty"`
	} `json:"error"`
}

func parseErrorResponse(statusCode int, body []byte, headers http.Header) error {
	var resp errorResponseBody
	if err := json.Unmarshal(body, &resp); err != nil {
		return &APIError{Message: "Unknown error", Code: "UNKNOWN", StatusCode: statusCode}
	}

	base := &APIError{
		Message:    resp.ErrorData.Message,
		Code:       resp.ErrorData.Code,
		StatusCode: statusCode,
		Details:    resp.ErrorData.Details,
		Suggestion: resp.ErrorData.Suggestion,
	}

	switch statusCode {
	case 400, 422:
		return &ValidationError{APIError: base}
	case 401:
		return &AuthenticationError{APIError: base}
	case 402:
		return &InsufficientCreditsError{APIError: base}
	case 403:
		return &AuthorizationError{APIError: base}
	case 404:
		return &NotFoundError{APIError: base}
	case 409:
		if base.Code == ErrCodeIdempotencyConflict {
			return &IdempotencyConflictError{ConflictError: &ConflictError{APIError: base}}
		}
		return &ConflictError{APIError: base}
	case 429:
		retryAfter := 0
		if ra := headers.Get("Retry-After"); ra != "" {
			if v, err := strconv.Atoi(ra); err == nil {
				retryAfter = v
			}
		}
		return &RateLimitError{APIError: base, RetryAfter: retryAfter}
	default:
		if statusCode >= 500 {
			return &InternalError{APIError: base}
		}
		return base
	}
}
