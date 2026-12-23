package bizverify

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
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
	// RetryAfter is the number of seconds to wait before trying again, when the
	// API says so (429 and some 503 responses). 0 when not provided.
	RetryAfter int `json:"retry_after,omitempty"`

	// hasRetryAfter tells "0 seconds" from "not provided".
	hasRetryAfter bool
}

// Error codes you are most likely to branch on (compare with APIError.Code).
// The list is not exhaustive: Code is a plain string and may hold others.
const (
	// ErrCodeEntityNotFound (404): a verification completed and no business
	// matches (charged), or an unknown entity ID.
	ErrCodeEntityNotFound = "ENTITY_NOT_FOUND"
	// ErrCodeAbsenceUnconfirmed (422): nothing matches, but the available records
	// cannot prove that the business does not exist. Not a "not found". Refunded.
	// Retrying the same name does not change the result.
	ErrCodeAbsenceUnconfirmed = "ABSENCE_UNCONFIRMED"
	// ErrCodeTooManyMatches (422): too many businesses match the name to identify
	// one. Refunded. Use the full legal name.
	ErrCodeTooManyMatches = "TOO_MANY_MATCHES"
	// ErrCodeRecordDetailsUnavailable (422): the business has no detailed record,
	// so a deep verification cannot be completed. Refunded. Retrying does not
	// change the result; request "quick" instead.
	ErrCodeRecordDetailsUnavailable = "RECORD_DETAILS_UNAVAILABLE"
	// ErrCodeDataSourceUnavailable (503): temporarily unavailable, not charged.
	// RetryAfter says when to try again, if known.
	ErrCodeDataSourceUnavailable = "DATA_SOURCE_UNAVAILABLE"
	// ErrCodeDataSourceTimeout (504): no answer in time. Not charged.
	ErrCodeDataSourceTimeout = "DATA_SOURCE_TIMEOUT"
	// ErrCodeJurisdictionNotSupported (400): unknown jurisdiction, or one that is
	// not available right now.
	ErrCodeJurisdictionNotSupported = "JURISDICTION_NOT_SUPPORTED"
	// ErrCodeIdempotencyConflict is returned (HTTP 409) when a request with the
	// same Idempotency-Key is still being processed. Retryable.
	ErrCodeIdempotencyConflict = "IDEMPOTENCY_CONFLICT"
	// ErrCodeIdempotencyKeyReused (422): this Idempotency-Key was already used
	// with a different request body. Use a new key.
	ErrCodeIdempotencyKeyReused = "IDEMPOTENCY_KEY_REUSED"
	// ErrCodeInsufficientCredits (402): the credit balance is too low.
	ErrCodeInsufficientCredits = "INSUFFICIENT_CREDITS"
	// ErrCodePaymentsUnavailable (503): checkout is temporarily unavailable. You
	// were not charged; try again later.
	ErrCodePaymentsUnavailable = "PAYMENTS_UNAVAILABLE"
	// ErrCodeRateLimitExceeded (429): too many requests. See RetryAfter.
	ErrCodeRateLimitExceeded = "RATE_LIMIT_EXCEEDED"
	// ErrCodeEmailNotVerified (403): verify the account's email address first.
	ErrCodeEmailNotVerified = "EMAIL_NOT_VERIFIED"
	// ErrCodeUnexpectedResponse is returned when the API response does not have
	// the shape the SDK needs (e.g. a pending verify without a job_id).
	ErrCodeUnexpectedResponse = "UNEXPECTED_RESPONSE"
	// ErrCodeJobFailed is the Code of a JobFailedError when the API sends no
	// error code for the job.
	ErrCodeJobFailed = "JOB_FAILED"
)

func (e *APIError) Error() string {
	return fmt.Sprintf("bizverify: %s (code=%s, status=%d)", e.Message, e.Code, e.StatusCode)
}

type AuthenticationError struct{ *APIError }
type AuthorizationError struct{ *APIError }

// ValidationError is a 400 or 422: the request cannot succeed as sent, so it is
// never retried. Check Code: a 422 can also be the outcome of a lookup
// (ErrCodeAbsenceUnconfirmed, ErrCodeTooManyMatches, ErrCodeRecordDetailsUnavailable).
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
//
// Code is the job's error code, the same one a synchronous Verify answers with
// (e.g. ErrCodeEntityNotFound, ErrCodeTooManyMatches). It is ErrCodeJobFailed
// when the API sends none: older API versions, and jobs that failed before codes
// were recorded.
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

// parseRetryAfter returns the seconds to wait, from the Retry-After header
// (seconds or an HTTP date), else from details.retry_after_seconds, which carries
// the same number. ok is false when neither is present.
func parseRetryAfter(headers http.Header, details interface{}) (seconds int, ok bool) {
	if h := strings.TrimSpace(headers.Get("Retry-After")); h != "" {
		if v, err := strconv.Atoi(h); err == nil && v >= 0 {
			return v, true
		}
		if at, err := http.ParseTime(h); err == nil {
			return int(math.Max(0, math.Ceil(time.Until(at).Seconds()))), true
		}
	}
	if d, isMap := details.(map[string]interface{}); isMap {
		if v, isNumber := d["retry_after_seconds"].(float64); isNumber && v >= 0 {
			return int(math.Ceil(v)), true
		}
	}
	return 0, false
}

func parseErrorResponse(statusCode int, body []byte, headers http.Header) error {
	var resp errorResponseBody
	if err := json.Unmarshal(body, &resp); err != nil {
		// Not a JSON error body (e.g. a gateway error page): the status still
		// picks the error type.
		resp = errorResponseBody{}
	}
	if resp.ErrorData.Code == "" {
		resp.ErrorData.Code = "UNKNOWN"
	}
	if resp.ErrorData.Message == "" {
		resp.ErrorData.Message = "Unknown error"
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
		base.RetryAfter, base.hasRetryAfter = parseRetryAfter(headers, base.Details)
		return &RateLimitError{APIError: base, RetryAfter: base.RetryAfter}
	default:
		if statusCode >= 500 {
			base.RetryAfter, base.hasRetryAfter = parseRetryAfter(headers, base.Details)
			return &InternalError{APIError: base}
		}
		return base
	}
}
