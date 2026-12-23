package bizverify

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
)

// Webhook delivery headers.
const (
	// WebhookTimestampHeader carries the unix time (seconds) the delivery was signed at.
	WebhookTimestampHeader = "X-BizVerify-Timestamp"
	// WebhookSignatureHeader carries one or more comma-separated "v1=<hex>" signatures.
	WebhookSignatureHeader = "X-BizVerify-Signature"
	// DefaultWebhookTolerance is the default maximum distance between the
	// delivery timestamp and the receiver's clock.
	DefaultWebhookTolerance = 300 * time.Second
)

// Values of WebhookEvent.Event.
const (
	WebhookEventCompleted = "verification.completed"
	WebhookEventFailed    = "verification.failed"
	// WebhookEventRefunded: the job's credits were refunded after the fact.
	WebhookEventRefunded = "verification.refunded"
)

// WebhookEvent is the JSON body of a webhook delivery. Check the signature with
// VerifyWebhookSignature before you decode it.
type WebhookEvent struct {
	Event        string `json:"event"`
	JobID        string `json:"job_id"`
	Jurisdiction string `json:"jurisdiction"`
	// EntityName is the name you submitted.
	EntityName string `json:"entity_name"`
	// Status is "completed", "failed" or "refunded".
	Status string `json:"status"`
	// EntityID is set on completed and refunded events when an entity was matched.
	EntityID *string `json:"entity_id,omitempty"`
	// Data is the quick or deep result object, on completed events.
	Data json.RawMessage `json:"data,omitempty"`
	// Error is a human-readable failure message, on failed events.
	Error *string `json:"error,omitempty"`
	// ErrorCode is set on failed events, with the same value as
	// JobStatusResponse.ErrorCode.
	ErrorCode       *string `json:"error_code,omitempty"`
	CreditsCharged  int     `json:"credits_charged"`
	CreditsRefunded bool    `json:"credits_refunded"`
	CompletedAt     string  `json:"completed_at"`
}

// Errors returned by VerifyWebhookSignature. Every non-nil error means the
// delivery must be rejected; compare with errors.Is to tell them apart.
var (
	// ErrWebhookMalformedHeader: the signature or timestamp header is missing
	// or the timestamp is not a unix time in seconds.
	ErrWebhookMalformedHeader = errors.New("bizverify: webhook signature or timestamp header is missing or malformed")
	// ErrWebhookTimestampExpired: the timestamp is further from the current
	// time than the tolerance.
	ErrWebhookTimestampExpired = errors.New("bizverify: webhook timestamp is outside the tolerance")
	// ErrWebhookNoMatchingSignature: no v1 signature in the header matches the
	// payload and secret.
	ErrWebhookNoMatchingSignature = errors.New("bizverify: no webhook signature matches")
)

type webhookVerifyConfig struct {
	tolerance time.Duration
	now       func() time.Time
}

// WebhookVerifyOption configures VerifyWebhookSignature.
type WebhookVerifyOption func(*webhookVerifyConfig)

// WithTolerance sets the maximum allowed distance between the delivery
// timestamp and the current time (default DefaultWebhookTolerance, 5 minutes).
func WithTolerance(d time.Duration) WebhookVerifyOption {
	return func(c *webhookVerifyConfig) { c.tolerance = d }
}

// WithClock sets the function used to read the current time (default
// time.Now). Useful in tests.
func WithClock(now func() time.Time) WebhookVerifyOption {
	return func(c *webhookVerifyConfig) { c.now = now }
}

// VerifyWebhookSignature checks a BizVerify webhook delivery. It returns nil
// when the delivery is authentic and fresh.
//
// payload must be the raw request body exactly as received. Do not decode and
// re-encode the JSON first: any change in whitespace, key order or escaping
// changes the bytes and the signature will not match. signature and timestamp
// are the X-BizVerify-Signature and X-BizVerify-Timestamp header values;
// secret is your webhook secret (whsec_..., from Account.GetWebhookSecret).
//
// Each v1 value in the signature header is HMAC-SHA256(secret,
// "<timestamp>.<raw body>") in hex. For 24 hours after a secret rotation the
// header carries two v1 values; the delivery is accepted when any of them
// matches (compared in constant time). Unknown schemes are ignored.
func VerifyWebhookSignature(payload []byte, signature, timestamp, secret string, opts ...WebhookVerifyOption) error {
	cfg := webhookVerifyConfig{tolerance: DefaultWebhookTolerance, now: time.Now}
	for _, opt := range opts {
		opt(&cfg)
	}

	if signature == "" || !isASCIIDigits(timestamp) {
		return ErrWebhookMalformedHeader
	}
	signedAt, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrWebhookMalformedHeader
	}

	diff := cfg.now().Unix() - signedAt
	if diff < 0 {
		diff = -diff
	}
	if diff > math.MaxInt64/int64(time.Second) || time.Duration(diff)*time.Second > cfg.tolerance {
		return ErrWebhookTimestampExpired
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte{'.'})
	mac.Write(payload)
	expected := []byte(hex.EncodeToString(mac.Sum(nil)))

	matched := false
	for _, element := range strings.Split(signature, ",") {
		parts := strings.Split(strings.TrimSpace(element), "=")
		if parts[0] != "v1" || len(parts) < 2 {
			continue
		}
		// Compare every element (no early exit).
		if hmac.Equal([]byte(parts[1]), expected) {
			matched = true
		}
	}
	if !matched {
		return ErrWebhookNoMatchingSignature
	}
	return nil
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
