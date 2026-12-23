package bizverify

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// Vectors produced by the BizVerify API's reference signer.
const (
	whSecret         = "whsec_test_current_0000000000000000000000000000"
	whPreviousSecret = "whsec_test_previous_000000000000000000000000000"
	whBody           = `{"event":"verification.completed","job_id":"job_123","jurisdiction":"us-de","entity_name":"Acme Inc","status":"completed","entity_id":"ent_456","credits_charged":1,"credits_refunded":false,"completed_at":"2026-10-29T12:00:00.000Z"}`
	whUnicodeBody    = `{"entity_name":"Société Générale — Zürich ✓"}`
	whTimestamp      = "1761739200"
	whSigCurrent     = "d913af39a8a1f340c1c8192c37404e3beedc0f6151534a0dda6d4986a64710cd"
	whSigPrevious    = "16af15c5f07c2ef69c921ed4e300d8c213888f1e926cb2771be3eddd02622fd6"
	whSigUnicode     = "b529ca368223e685d2b616dac828d57c2b9630ffaa1ac1e097091cff421604ef"
)

var whNow = time.Unix(1761739200, 0)

func clockAt(t time.Time) WebhookVerifyOption {
	return WithClock(func() time.Time { return t })
}

func TestVerifyWebhookSignatureAcceptsReferenceVectors(t *testing.T) {
	if err := VerifyWebhookSignature([]byte(whBody), "v1="+whSigCurrent, whTimestamp, whSecret, clockAt(whNow)); err != nil {
		t.Errorf("reference signature rejected: %v", err)
	}
	if err := VerifyWebhookSignature([]byte(whUnicodeBody), "v1="+whSigUnicode, whTimestamp, whSecret, clockAt(whNow)); err != nil {
		t.Errorf("non-ASCII body rejected: %v", err)
	}
}

func TestVerifyWebhookSignatureRotation(t *testing.T) {
	header := "v1=" + whSigCurrent + ",v1=" + whSigPrevious
	for _, secret := range []string{whSecret, whPreviousSecret} {
		if err := VerifyWebhookSignature([]byte(whBody), header, whTimestamp, secret, clockAt(whNow)); err != nil {
			t.Errorf("rotation header rejected for %s: %v", secret, err)
		}
	}
	err := VerifyWebhookSignature([]byte(whBody), "v1="+whSigPrevious, whTimestamp, whSecret, clockAt(whNow))
	if !errors.Is(err, ErrWebhookNoMatchingSignature) {
		t.Errorf("expected ErrWebhookNoMatchingSignature, got %v", err)
	}
}

func TestVerifyWebhookSignatureUnknownSchemes(t *testing.T) {
	cases := []struct {
		header string
		want   error
	}{
		{"v2=abc, v1=" + whSigCurrent, nil},
		{"v0=" + whSigCurrent, ErrWebhookNoMatchingSignature},
		{"v2=" + whSigCurrent, ErrWebhookNoMatchingSignature},
	}
	for _, c := range cases {
		err := VerifyWebhookSignature([]byte(whBody), c.header, whTimestamp, whSecret, clockAt(whNow))
		if !errors.Is(err, c.want) {
			t.Errorf("%q: expected %v, got %v", c.header, c.want, err)
		}
	}
}

func TestVerifyWebhookSignatureTampering(t *testing.T) {
	var indented bytes.Buffer
	if err := json.Indent(&indented, []byte(whBody), "", "  "); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		payload   []byte
		timestamp string
		secret    string
	}{
		"tampered body":   {[]byte(strings.Replace(whBody, "Acme", "Acme ", 1)), whTimestamp, whSecret},
		"re-encoded body": {indented.Bytes(), whTimestamp, whSecret},
		"wrong secret":    {[]byte(whBody), whTimestamp, "whsec_wrong"},
		"wrong timestamp": {[]byte(whBody), "1761739201", whSecret},
	}
	for name, c := range cases {
		err := VerifyWebhookSignature(c.payload, "v1="+whSigCurrent, c.timestamp, c.secret, clockAt(whNow))
		if !errors.Is(err, ErrWebhookNoMatchingSignature) {
			t.Errorf("%s: expected ErrWebhookNoMatchingSignature, got %v", name, err)
		}
	}
}

func TestVerifyWebhookSignatureToleranceEdges(t *testing.T) {
	cases := []struct {
		now       time.Time
		tolerance time.Duration
		want      error
	}{
		{whNow.Add(300 * time.Second), 0, nil},
		{whNow.Add(300*time.Second + 999*time.Millisecond), 0, nil},
		{whNow.Add(301 * time.Second), 0, ErrWebhookTimestampExpired},
		{whNow.Add(-300 * time.Second), 0, nil},
		{whNow.Add(-301 * time.Second), 0, ErrWebhookTimestampExpired},
		{whNow.Add(60 * time.Second), 60 * time.Second, nil},
		{whNow.Add(61 * time.Second), 60 * time.Second, ErrWebhookTimestampExpired},
	}
	for _, c := range cases {
		opts := []WebhookVerifyOption{clockAt(c.now)}
		if c.tolerance != 0 {
			opts = append(opts, WithTolerance(c.tolerance))
		}
		err := VerifyWebhookSignature([]byte(whBody), "v1="+whSigCurrent, whTimestamp, whSecret, opts...)
		if !errors.Is(err, c.want) {
			t.Errorf("now=%v tolerance=%v: expected %v, got %v", c.now.Unix(), c.tolerance, c.want, err)
		}
	}
	err := VerifyWebhookSignature([]byte(whBody), "v1="+whSigCurrent, whTimestamp, whSecret,
		clockAt(whNow.Add(time.Second)), WithTolerance(0))
	if !errors.Is(err, ErrWebhookTimestampExpired) {
		t.Errorf("zero tolerance: expected ErrWebhookTimestampExpired, got %v", err)
	}
}

func TestVerifyWebhookSignatureDefaultClock(t *testing.T) {
	err := VerifyWebhookSignature([]byte(whBody), "v1="+whSigCurrent, whTimestamp, whSecret)
	if !errors.Is(err, ErrWebhookTimestampExpired) {
		t.Errorf("expected ErrWebhookTimestampExpired with the real clock, got %v", err)
	}
}

func TestVerifyWebhookSignatureMalformed(t *testing.T) {
	malformed := []struct{ signature, timestamp string }{
		{"", whTimestamp},
		{"v1=" + whSigCurrent, ""},
		{"v1=" + whSigCurrent, "-1761739200"},
		{"v1=" + whSigCurrent, "+1761739200"},
		{"v1=" + whSigCurrent, "1761739200.0"},
		{"v1=" + whSigCurrent, " 1761739200"},
		{"v1=" + whSigCurrent, "99999999999999999999999"},
	}
	for _, c := range malformed {
		err := VerifyWebhookSignature([]byte(whBody), c.signature, c.timestamp, whSecret, clockAt(whNow))
		if !errors.Is(err, ErrWebhookMalformedHeader) {
			t.Errorf("sig=%q ts=%q: expected ErrWebhookMalformedHeader, got %v", c.signature, c.timestamp, err)
		}
	}
	noMatch := []string{
		whSigCurrent,
		"v1=",
		"v1=" + strings.ToUpper(whSigCurrent),
		"v1=" + whSigCurrent[:63],
	}
	for _, header := range noMatch {
		err := VerifyWebhookSignature([]byte(whBody), header, whTimestamp, whSecret, clockAt(whNow))
		if !errors.Is(err, ErrWebhookNoMatchingSignature) {
			t.Errorf("%q: expected ErrWebhookNoMatchingSignature, got %v", header, err)
		}
	}
}

func TestWebhookEventDecodes(t *testing.T) {
	var event WebhookEvent
	strictDecode(t, "verification.failed", []byte(`{"event":"verification.failed","job_id":"job_1","jurisdiction":"us-fl",
		"entity_name":"Acme Corporation","status":"failed","error":"No matching entity found","error_code":"ENTITY_NOT_FOUND",
		"credits_charged":1,"credits_refunded":false,"completed_at":"2026-10-28T12:00:30.000Z"}`), &event)
	if event.Event != WebhookEventFailed || event.ErrorCode == nil || *event.ErrorCode != ErrCodeEntityNotFound {
		t.Errorf("wrong event: %+v", event)
	}
}
