package bizverify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func parsedError(status int, code, retryAfter string) error {
	body, _ := json.Marshal(errBody(code, "m"))
	headers := http.Header{}
	if retryAfter != "" {
		headers.Set("Retry-After", retryAfter)
	}
	return parseErrorResponse(status, body, headers)
}

func TestIsRetryable(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		code       string
		retryAfter string
		want       bool
	}{
		{"422 absence unconfirmed", 422, ErrCodeAbsenceUnconfirmed, "", false},
		{"422 too many matches", 422, ErrCodeTooManyMatches, "", false},
		{"422 record details unavailable", 422, ErrCodeRecordDetailsUnavailable, "", false},
		{"422 idempotency key reused", 422, ErrCodeIdempotencyKeyReused, "", false},
		{"409 idempotency conflict", 409, ErrCodeIdempotencyConflict, "", true},
		{"409 other conflict", 409, "EMAIL_ALREADY_EXISTS", "", false},
		{"503 without Retry-After", 503, ErrCodeDataSourceUnavailable, "", true},
		{"503 short Retry-After", 503, ErrCodeDataSourceUnavailable, "4", true},
		{"503 long Retry-After", 503, ErrCodeDataSourceUnavailable, "5", false},
		{"503 payments unavailable", 503, ErrCodePaymentsUnavailable, "", false},
		{"504", 504, ErrCodeDataSourceTimeout, "", true},
		{"429 without Retry-After", 429, ErrCodeRateLimitExceeded, "", false},
		{"429 zero Retry-After", 429, ErrCodeRateLimitExceeded, "0", true},
		{"429 short Retry-After", 429, ErrCodeRateLimitExceeded, "3", true},
		{"429 long Retry-After", 429, ErrCodeRateLimitExceeded, "60", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isRetryable(parsedError(c.status, c.code, c.retryAfter), true); got != c.want {
				t.Errorf("isRetryable = %v, want %v", got, c.want)
			}
		})
	}
	if isRetryable(parsedError(409, ErrCodeIdempotencyConflict, ""), false) {
		t.Error("an unkeyed request must not retry a conflict")
	}
}

func TestRetryDelay(t *testing.T) {
	for attempt, want := range map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 3: 4 * time.Second, 9: 4 * time.Second} {
		if got := retryDelay(attempt, nil); got != want {
			t.Errorf("attempt %d: %s, want %s", attempt, got, want)
		}
	}
	if got := retryDelay(1, parsedError(503, "X", "3")); got != 3*time.Second {
		t.Errorf("Retry-After is not honoured: %s", got)
	}
	if got := retryDelay(2, parsedError(429, "X", "1")); got != 2*time.Second {
		t.Errorf("the wait is shorter than the backoff: %s", got)
	}
}

func TestUnprocessableOutcomesAreSentOnce(t *testing.T) {
	for _, code := range []string{ErrCodeAbsenceUnconfirmed, ErrCodeTooManyMatches, ErrCodeRecordDetailsUnavailable, ErrCodeIdempotencyKeyReused} {
		var count int64
		client, _ := setupTestClientRetries(t, func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt64(&count, 1)
			writeJSON(w, 422, errBody(code, "m"))
		}, 2)
		_, err := client.Verification.Verify(context.Background(), VerifyParams{EntityName: "Acme", Jurisdiction: "us-pa"})
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Code != code || ve.StatusCode != 422 {
			t.Errorf("%s: unexpected error %#v", code, err)
		}
		if atomic.LoadInt64(&count) != 1 {
			t.Errorf("%s: expected 1 attempt, got %d", code, count)
		}
	}
}

func TestLongRetryAfterIsReturnedAtOnce(t *testing.T) {
	var count int64
	client, _ := setupTestClientRetries(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&count, 1)
		w.Header().Set("Retry-After", "120")
		writeJSON(w, 503, errBody(ErrCodeDataSourceUnavailable, "m"))
	}, 2)
	_, err := client.Verification.Verify(context.Background(), VerifyParams{EntityName: "Acme", Jurisdiction: "us-de"})
	var ie *InternalError
	if !errors.As(err, &ie) || ie.RetryAfter != 120 {
		t.Fatalf("unexpected error %#v", err)
	}
	if atomic.LoadInt64(&count) != 1 {
		t.Errorf("expected 1 attempt, got %d", count)
	}
}

func TestShortRetryAfterIsWaitedForAndRetried(t *testing.T) {
	var count int64
	client, _ := setupTestClientRetries(t, func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt64(&count, 1) == 1 {
			w.Header().Set("Retry-After", "2")
			writeJSON(w, 429, errBody(ErrCodeRateLimitExceeded, "m"))
			return
		}
		writeFixture(t, w, 200, "account.json")
	}, 2)
	start := time.Now()
	if _, err := client.Account.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(start); waited < 2*time.Second {
		t.Errorf("retried after %s, want at least 2s", waited)
	}
}

func TestRetryAfterSources(t *testing.T) {
	var base *APIError

	at := time.Now().Add(90 * time.Second).UTC().Format(http.TimeFormat)
	if !errors.As(parsedError(503, "X", at), &base) || base.RetryAfter < 88 || base.RetryAfter > 90 {
		t.Errorf("HTTP date: got %d", base.RetryAfter)
	}
	if !errors.As(parsedError(503, "X", "soon"), &base) || base.RetryAfter != 0 {
		t.Errorf("unreadable header: got %d", base.RetryAfter)
	}

	body := []byte(`{"error":{"code":"DATA_SOURCE_UNAVAILABLE","message":"m","details":{"retry_after_seconds":45}}}`)
	if !errors.As(parseErrorResponse(503, body, http.Header{}), &base) || base.RetryAfter != 45 {
		t.Errorf("details fallback: got %d", base.RetryAfter)
	}

	var rate *RateLimitError
	if !errors.As(parsedError(429, "X", "30"), &rate) || rate.RetryAfter != 30 || rate.APIError.RetryAfter != 30 {
		t.Error("RateLimitError must carry RetryAfter on itself and on its APIError")
	}
}

func TestNonJSONErrorBodyMapsByStatus(t *testing.T) {
	err := parseErrorResponse(502, []byte("<html>bad gateway</html>"), http.Header{})
	var ie *InternalError
	if !errors.As(err, &ie) || ie.Code != "UNKNOWN" || ie.StatusCode != 502 {
		t.Errorf("unexpected error %#v", err)
	}
}

func TestSearchJurisdictionsIncomplete(t *testing.T) {
	for body, want := range map[string]int{
		`{"results":[],"total":0,"jurisdictions_incomplete":["us-de"]}`: 1,
		`{"results":[],"total":0}`:                                      0,
	} {
		client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		})
		resp, err := client.Search.Find(context.Background(), SearchParams{EntityName: "Acme"})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.JurisdictionsIncomplete) != want {
			t.Errorf("%s: got %v", body, resp.JurisdictionsIncomplete)
		}
	}
}
