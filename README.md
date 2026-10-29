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
    var event struct {
        Event    string `json:"event"` // verification.completed | verification.failed | verification.refunded
        JobID    string `json:"job_id"`
        EntityID string `json:"entity_id"` // set on verification.completed when an entity was matched
    }
    _ = json.Unmarshal(body, &event)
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

entity, err := client.Entities.Get(ctx, "ent_nonexistent")
if err != nil {
    var notFound *bv.NotFoundError
    var noCredits *bv.InsufficientCreditsError
    var rateLimit *bv.RateLimitError

    switch {
    case errors.As(err, &notFound):
        // Every API error carries Code, Message, Details and an optional Suggestion.
        fmt.Printf("Not found: %s (code=%s) %s\n", notFound.Message, notFound.Code, notFound.Suggestion)
    case errors.As(err, &noCredits):
        fmt.Println("Need more credits")
    case errors.As(err, &rateLimit):
        fmt.Printf("Rate limited, retry after %ds\n", rateLimit.RetryAfter)
    default:
        log.Fatal(err)
    }
}
```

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
    bv.WithMaxRetries(2),                  // Retry on 5xx/network errors (default: 2)
    bv.WithTimeout(30 * time.Second),      // Request timeout (default: 30s)
    bv.WithHTTPClient(customHTTPClient),   // Custom http.Client
)
```

## Requirements

- Go >= 1.21
- Zero external dependencies (stdlib only)

## License

MIT
