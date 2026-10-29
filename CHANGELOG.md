# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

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
