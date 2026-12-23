# BizVerify Go SDK

Official Go SDK for the [BizVerify](https://bizverify.co) business entity verification API.

## Installation

```bash
go get github.com/bizverify/bizverify-go
```

## Quick Start

### Authentication (Passwordless)

```go
package main

import (
    "context"
    "fmt"
    "log"

    bv "github.com/bizverify/bizverify-go"
)

func main() {
    client := bv.New()
    ctx := context.Background()

    // Step 1: Request an OTP code via email
    _, err := client.Auth.RequestAccess(ctx, "user@example.com", true)
    if err != nil {
        log.Fatal(err)
    }

    // Step 2: Verify the code — client is auto-configured with the returned API key
    resp, err := client.Auth.VerifyAccess(ctx, "user@example.com", "123456", nil)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println("API Key:", resp.APIKey) // Store this for future use

    // All authenticated endpoints now work automatically
    account, err := client.Account.Get(ctx)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(account.CreditBalance)
}
```

### Using an Existing API Key

```go
client := bv.New(bv.WithAPIKey("bv_live_..."))
```

### Verify a Business Entity

```go
client := bv.New(bv.WithAPIKey("bv_live_..."))
ctx := context.Background()

// Single call: returns 200 "completed" with Data, or 202 "pending" with a JobID
resp, err := client.Verification.Verify(ctx, bv.VerifyParams{
    EntityName:   "Acme Inc",
    Jurisdiction: "us-fl",
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(resp.Status, string(resp.Data))

// Verify and wait: returns immediately for a synchronous result, otherwise
// polls the async job until it completes.
result, err := client.Verification.VerifyAndWait(ctx, bv.VerifyParams{
    EntityName:        "Acme Inc",
    Jurisdiction:      "us-fl",
    VerificationLevel: bv.VerificationLevelDeep,
}, nil)
if err != nil {
    log.Fatal(err)
}
fmt.Println(result.VerificationLevel, string(result.Data))
if result.EntityID != nil {
    fmt.Println("entity:", *result.EntityID)
}

// Poll a job yourself: the result is in job.Data once job.Status == "completed"
job, err := client.Verification.GetStatus(ctx, "job-id")
if err == nil && job.Status == bv.JobStatusCompleted {
    fmt.Println(string(job.Data))
}
```

#### Idempotency

Every `Verify` call sends an `Idempotency-Key` header. If you don't set one, the SDK
generates a UUID v4 per call and reuses it on automatic retries, so a retried request is
never charged twice. Set `IdempotencyKey` yourself to make retries across calls or
processes safe too (the API replays the original response for 24 hours):

```go
resp, err := client.Verification.Verify(ctx, bv.VerifyParams{
    EntityName:     "Acme Inc",
    Jurisdiction:   "us-fl",
    IdempotencyKey: "order-1234-verify",
})
if bv.IsIdempotencyConflict(err) {
    // The original request with this key is still running — retry shortly.
}
```

Use a new key for every distinct request: a key reused with different parameters is refused with
`422 IDEMPOTENCY_KEY_REUSED`.

### Verifying Webhooks

When you set `WebhookURL` on `VerifyParams`, BizVerify POSTs the result to it. Every delivery
is signed with your account's webhook secret (`client.Account.GetWebhookSecret`):

- `X-BizVerify-Timestamp`: unix time in seconds
- `X-BizVerify-Signature`: `v1=<hex>`, HMAC-SHA256 of `<timestamp>.<raw body>`. For 24 hours
  after a secret rotation it carries a second `v1=` value made with the previous secret.

Check both with `bv.VerifyWebhookSignature` before trusting the payload. It needs the **raw**
request body: decoding the JSON and encoding it again changes the bytes and the signature
will not match.

```go
http.HandleFunc("/hook", func(w http.ResponseWriter, r *http.Request) {
    body, err := io.ReadAll(r.Body) // raw body bytes
    if err != nil {
        http.Error(w, "bad request", http.StatusBadRequest)
        return
    }
    err = bv.VerifyWebhookSignature(
        body,
        r.Header.Get(bv.WebhookSignatureHeader),
        r.Header.Get(bv.WebhookTimestampHeader),
        os.Getenv("BIZVERIFY_WEBHOOK_SECRET"),
        // bv.WithTolerance(5*time.Minute), // default
    )
    if err != nil { // bv.ErrWebhookMalformedHeader, ErrWebhookTimestampExpired or ErrWebhookNoMatchingSignature
        http.Error(w, "invalid signature", http.StatusBadRequest)
        return
    }
    var event bv.WebhookEvent
    if err := json.Unmarshal(body, &event); err != nil {
        http.Error(w, "bad request", http.StatusBadRequest)
        return
    }
    if event.Event == bv.WebhookEventFailed && event.ErrorCode != nil {
        log.Println("verification failed:", *event.ErrorCode)
    }
    // event.EntityID is set on verification.completed when an entity was matched.
    // Deliveries are at-least-once: dedupe on (event.JobID, event.Event).
    w.WriteHeader(http.StatusOK)
})
```

The helper accepts a delivery when any `v1` value matches, ignores unknown schemes, and
compares in constant time.

### Search for Entities

```go
// Single page
resp, err := client.Search.Find(ctx, bv.SearchParams{
    EntityName:   "Acme",
    Jurisdiction: "us-fl",
})
for _, r := range resp.Results {
    fmt.Println(r.EntityName, r.Confidence)
}
fmt.Println(resp.JurisdictionsFailed)     // no answer for these, not charged
fmt.Println(resp.JurisdictionsIncomplete) // more businesses match than are listed: use a more complete name

// Auto-paginate through all results
iter := client.Search.FindAll(ctx, bv.SearchParams{EntityName: "Acme"})
for iter.Next() {
    r := iter.Value()
    fmt.Println(r.EntityName)
}
if err := iter.Err(); err != nil {
    log.Fatal(err)
}
```

`FindAll` yields businesses only. Use `Find` when you need to know whether a jurisdiction failed or has
more matches than are listed.

`GoodStanding` on an entity or a verification result is a `*bool`. `nil` means that it is not stated, so do
not treat it as `false`.

### Response Metadata (Credits & Rate Limits)

After any API call, inspect credits and rate limit info from response headers:

```go
resp, err := client.Verification.Verify(ctx, bv.VerifyParams{
    EntityName:   "Acme Inc",
    Jurisdiction: "us-fl",
})
if err != nil {
    log.Fatal(err)
}

meta := client.LastResponseMeta()
if meta.CreditsRemaining != nil {
    fmt.Printf("Credits remaining: %d\n", *meta.CreditsRemaining)
}
if meta.CreditsCharged != nil {
    fmt.Printf("Credits charged: %d\n", *meta.CreditsCharged)
}
```

### Configuration & Jurisdictions

```go
// Get full API configuration (no auth required)
config, err := client.Config.Get(ctx)

// List available jurisdictions (no auth required)
jurisdictions, err := client.Config.Jurisdictions(ctx)
for _, j := range jurisdictions.Jurisdictions {
    fmt.Printf("%s: %s (deep=%v)\n", j.Code, j.Name, j.Capabilities.SupportsDeep)
    // AlwaysAsync: a verification whose result is not already on record is
    // always answered asynchronously (202 + job_id).
    fmt.Println(j.Capabilities.AlwaysAsync, j.Capabilities.AvailableFields)
}
```

### Changing the Account Email

Email changes are two-step: request the change, then confirm with the 6-digit code sent
to the new address. The current email stays active until you confirm.

```go
account, err := client.Account.UpdateEmail(ctx, "new@example.com")
fmt.Println(*account.PendingEmail) // "new@example.com"; account.Email is unchanged

account, err = client.Account.ConfirmEmailChange(ctx, "123456")
fmt.Println(account.Email) // "new@example.com"
```

### Webhook Secret

```go
secret, err := client.Account.GetWebhookSecret(ctx) // created on first use
fmt.Println(secret.Secret, secret.CreatedAt)

// Replace it; the previous secret keeps signing until PreviousSecretExpiresAt (24 hours)
rotated, err := client.Account.RotateWebhookSecret(ctx)
var rateLimit *bv.RateLimitError
if errors.As(err, &rateLimit) {
    fmt.Printf("Rotation limit reached, retry after %ds\n", rateLimit.RetryAfter)
}
```

### Error Handling

```go
import "errors"

resp, err := client.Verification.Verify(ctx, bv.VerifyParams{
    EntityName:   "Acme Inc",
    Jurisdiction: "us-fl",
})
var apiErr *bv.APIError // matches every API error
if errors.As(err, &apiErr) {
    switch {
    case apiErr.Code == bv.ErrCodeEntityNotFound:
        fmt.Println("No such business in this jurisdiction")
    case apiErr.Code == bv.ErrCodeAbsenceUnconfirmed:
        fmt.Println("No match, but this does not prove that the business does not exist")
    case apiErr.Code == bv.ErrCodeTooManyMatches:
        fmt.Println("Use the full legal name, including its suffix")
    case apiErr.Code == bv.ErrCodeInsufficientCredits:
        fmt.Println("Need more credits:", apiErr.Suggestion)
    case apiErr.RetryAfter > 0:
        fmt.Printf("Try again in %ds\n", apiErr.RetryAfter)
    default:
        log.Fatal(err)
    }
}
```

Every API error carries `Code`, `Message`, `StatusCode`, `Details`, an optional `Suggestion` and an optional
`RetryAfter` in seconds. You can also match by type: `*ValidationError` (400, 422), `*AuthenticationError`
(401), `*InsufficientCreditsError` (402), `*AuthorizationError` (403), `*NotFoundError` (404),
`*ConflictError` (409), `*RateLimitError` (429), `*InternalError` (5xx), `*TimeoutError` and
`*JobFailedError`.

These codes need a decision rather than a retry:

| Code | Status | Meaning | What to do |
|------|--------|---------|------------|
| `ENTITY_NOT_FOUND` | 404 | The verification completed and nothing matches (charged) | Check the name and the jurisdiction |
| `ABSENCE_UNCONFIRMED` | 422 | Nothing matches, but the available records cannot prove that the business does not exist (refunded) | Do not report it as "not found". Check the exact legal name or list similar names with `Search.Find` |
| `TOO_MANY_MATCHES` | 422 | Too many businesses match to identify one (refunded) | Use the full legal name, including its suffix |
| `RECORD_DETAILS_UNAVAILABLE` | 422 | The business has no detailed record, so a deep verification cannot be completed (refunded) | Request a `quick` verification |
| `IDEMPOTENCY_KEY_REUSED` | 422 | The key was already used with different parameters | Use a new key |
| `PAYMENTS_UNAVAILABLE` | 503 | Checkout is temporarily unavailable (not charged) | Try again later |

An asynchronous verification that ends without a result returns `*JobFailedError` from `VerifyAndWait`. Its
`Code` is the same code a synchronous `Verify` answers with, so one `switch` on `apiErr.Code` handles both.
`Code` is `JOB_FAILED` when the API sends none (older API versions, and jobs that failed before codes were
recorded). When you poll with `GetStatus`, read `ErrorCode`. Treat a code you do not know as a general failure.

### Automatic Retries

Network errors, 5xx responses and `409 IDEMPOTENCY_CONFLICT` are retried up to `WithMaxRetries` times, waiting
1, 2, then at most 4 seconds. When a 429 or 503 carries `Retry-After`, the SDK waits at least that long. If that
is more than 4 seconds it does not retry: the error is returned at once with `RetryAfter` set, so you can
schedule the next attempt. Other 4xx responses, a 429 without `Retry-After` and `PAYMENTS_UNAVAILABLE` are never
retried.

## API Reference

### Services

| Service | Methods |
|---------|---------|
| `client.Auth` | `RequestAccess()`, `VerifyAccess()` |
| `client.Config` | `Get()`, `Jurisdictions()` |
| `client.Verification` | `Verify()`, `VerifyAndWait()`, `GetStatus()` |
| `client.Entities` | `Get()`, `History()` |
| `client.Search` | `Find()`, `FindAll()` |
| `client.Account` | `Get()`, `Usage()`, `DataExport()`, `UpdateEmail()`, `ConfirmEmailChange()`, `GetWebhookSecret()`, `RotateWebhookSecret()`, `CreateKey()`, `RevokeKey()` |
| `client.Billing` | `Get()`, `Purchase()` |
| `client.Checker` | `Check()` |

### Client Options

```go
client := bv.New(
    bv.WithAPIKey("bv_live_..."),          // API key authentication
    bv.WithBaseURL("https://..."),         // Custom base URL
    bv.WithMaxRetries(2),                  // Automatic retries, see above (default: 2)
    bv.WithTimeout(30 * time.Second),      // Request timeout (default: 30s)
    bv.WithHTTPClient(customHTTPClient),   // Custom http.Client
)
```

## Requirements

- Go >= 1.21
- Zero external dependencies (stdlib only)

## License

MIT
