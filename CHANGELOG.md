# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## 0.4.0 — 2026-12-27

### Added
- `SearchResponse.JurisdictionsIncomplete`: jurisdictions where more businesses match the name than
  `Results` lists, none of them a close match. Search again with a more complete name. It is empty when
  the API does not send the field.
- `ErrCode*` constants for the error codes you are most likely to branch on, including the new
  `ErrCodeAbsenceUnconfirmed`, `ErrCodeTooManyMatches`, `ErrCodeRecordDetailsUnavailable` and
  `ErrCodeIdempotencyKeyReused` (422, never retried) and `ErrCodePaymentsUnavailable` (503).
- `APIError.RetryAfter` (seconds), available on every error type and filled for 429 and for 503
  responses that say when to try again. It also accepts an HTTP date in `Retry-After` and falls back to
  `details.retry_after_seconds`.
- `JobStatusResponse.ErrorCode`: why a job failed, as the code a synchronous `Verify` would have answered
  with. It is nil for jobs that failed before codes were recorded.
- `WebhookEvent`, the type of the webhook payload, and `WebhookEvent*` constants for its `Event` field.
  Failed events carry `ErrorCode`.

### Changed
- `JobFailedError.Code` is the job's error code, for example `ENTITY_NOT_FOUND` or `TOO_MANY_MATCHES`. It was
  always `JOB_FAILED` (now also `ErrCodeJobFailed`), which is used only when the API sends no code. If you
  compare `Code` with `JOB_FAILED`, match `*JobFailedError` with `errors.As` instead.
- Automatic retries follow `Retry-After` on 429 and 503. Up to 4 seconds (the longest backoff) the SDK
  waits at least that long and retries. When it is longer, the SDK does not retry and returns the error at once
  with `RetryAfter` set. Before, `Retry-After` on a 503 was ignored and a 429 was never retried. A 429
  without `Retry-After` is still not retried.
- `PAYMENTS_UNAVAILABLE` from `Billing.Purchase` is not retried automatically, because every attempt
  counts towards the limit of 10 checkout sessions per hour.
- Contract fixtures updated to the current API responses (28 active jurisdictions) and extended with the
  account data export.

### Fixed
- An error response whose body is not JSON (e.g. a gateway error page) returns the error type for its
  status with code `UNKNOWN`, instead of a bare `*APIError`.
- `Account.DataExport` works for accounts with verification jobs. It returned a decode error, because
  `DataExportJob.Query` was a `string`. It is now a `json.RawMessage` holding the submitted request.
- `SearchIterator` (`Search.FindAll`) advances in `Next`, like `bufio.Scanner`. It advanced in `Value`, so a loop that
  did not call `Value` never ended, and one that called it twice skipped results or panicked. The usual loop is
  unchanged.

## 0.3.0 — 2026-10-29

### Added
- `APIError.Suggestion`: the API's optional actionable hint, alongside `Code`, `Message` and `Details`.
- `IdempotencyConflictError` (matches `*ConflictError` too), `IsIdempotencyConflict(err)` and
  `ErrCodeIdempotencyConflict` for `409 IDEMPOTENCY_CONFLICT`.
- `VerifyParams.IdempotencyKey`, sent as the `Idempotency-Key` header on `POST /v1/verify`. When unset,
  `Verify` generates a UUID v4 per call and reuses it across automatic retries, so a retried verify is
  never charged twice. Keyed requests also retry on `409 IDEMPOTENCY_CONFLICT`.
- `VerificationResult`: the unified return type of `VerifyAndWait` (`Data`, `EntityID`,
  `VerificationLevel`, `FullVerificationAvailable`, `Reason`, `JobID`, `Cached`, `CreditsCharged`).
- `JobStatusResponse` fields from the documented job-status contract: `JobID`, `Jurisdiction`,
  `CreatedAt`, `CompletedAt`, `Data`, `EntityID`, `Error`, `CreditsRefunded`. All are optional except
  `Status`; `EntityID` also reads the deprecated `entityId` alias. `JobStatus*` constants.
- `JobFailedError.CreditsRefunded`.
- `Account.ConfirmEmailChange(ctx, code)` (`POST /v1/account/email/verify`) and `Account.PendingEmail`.
- `JurisdictionCapabilities` (`CanSearch`, `CanGetEntity`, `SupportsQuick`, `SupportsDeep`, `AvailableFields`).
- `JurisdictionInfo.Active`: whether a jurisdiction from `GET /v1/jurisdictions` is currently available
  (the list also includes inactive ones).
- `VerificationData` and `DecodeData()` on `VerifyResponse`, `JobStatusResponse` and `VerificationResult`:
  typed access to the quick/deep result in `Data`, including officers and their addresses.
- Typed billing: `CreditPackage`, `CreditTransaction` and `TransactionType*` constants, including the new
  `adjustment` ledger type (`Type` stays a plain string, so new types decode).
- Shared API contract fixtures in `testdata/api/`, copied from the API's recorded responses; tests derive
  their expectations from them and strictly decode every file into its model.
- `VerifyWebhookSignature(payload, signature, timestamp, secret, opts...) error`: checks the
  `X-BizVerify-Timestamp` / `X-BizVerify-Signature` headers of a webhook delivery (`v1=` HMAC-SHA256 of
  `<timestamp>.<raw body>`, any of several `v1` values during a secret rotation, constant-time compare).
  Options `WithTolerance` (default `DefaultWebhookTolerance`, 5 minutes) and `WithClock`. Errors
  `ErrWebhookMalformedHeader`, `ErrWebhookTimestampExpired`, `ErrWebhookNoMatchingSignature`. Header-name
  constants `WebhookSignatureHeader`, `WebhookTimestampHeader`.
- `Account.GetWebhookSecret(ctx)` / `Account.RotateWebhookSecret(ctx)` (`GET /v1/account/webhook-secret`,
  `POST /v1/account/webhook-secret/rotate`) returning `*WebhookSecret` (`Secret`, `CreatedAt`,
  `PreviousSecretExpiresAt`). A rate-limited rotation returns `*RateLimitError` with `RetryAfter`.
- `JurisdictionCapabilities.AlwaysAsync`: when true, verifications whose result is not already on record
  are always answered asynchronously (`202` + `job_id`).

### Changed
- BREAKING: `VerifyAndWait` returns `*VerificationResult` instead of `*JobStatusResponse`. A synchronous
  `200` "completed" verify response is now returned immediately (previously it failed with "no job_id");
  a `202` with `job_id` is polled. A non-completed response without `job_id` returns an
  `UNEXPECTED_RESPONSE` `*APIError`.
- BREAKING: `Account.UpdateEmail` returns `*Account` (it previously decoded into `MessageResponse`).
  It now only requests the change: the new address is stored as `PendingEmail` until confirmed.
- BREAKING: `BillingInfo.Packages` / `Transactions` are typed slices instead of `json.RawMessage`.
- BREAKING: `JurisdictionInfo.Features` is replaced by `JurisdictionInfo.Capabilities`.
- `AvailableFields` values are camelCase for every jurisdiction (`entityName`, `jurisdictionId`, ...).

### Removed
- `JobStatusResponse.ID`, `Query`, `VerificationLevel`, `CreditsCharged` and `Result`. These were never
  returned by the API; the job result is in `Data` and the id in `JobID`.

## 0.2.2 — 2026-06-13
- Fixed: `Entities.Get` populates `Entity` from the unwrapped API entity shape (deep-verify fields,
  `LastVerifiedAt`, `Snapshots`).
- Added: verify tier fields on `VerifyResponse`: `VerificationLevel`, `FullVerificationAvailable`, `Reason`.

## 0.2.1
- Not released for Go; the version number was skipped to keep the Go SDK aligned with the Node and
  Python SDKs.

## 0.2.0 — 2026-04-18
- BREAKING: `VerificationLevel` values renamed `pre_check` → `quick`, `full` → `deep`.
- Added `VerificationLevelQuick` and `VerificationLevelDeep` string constants.
