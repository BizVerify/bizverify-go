package bizverify

import (
	"encoding/json"
	"time"
)

type Address struct {
	Line1      string  `json:"line1"`
	Line2      *string `json:"line2"`
	City       string  `json:"city"`
	State      *string `json:"state"`
	PostalCode *string `json:"postal_code"`
	Country    string  `json:"country"`
}

type RegisteredAgent struct {
	Name    string   `json:"name"`
	Address *Address `json:"address"`
}

type Officer struct {
	Name    string   `json:"name"`
	Title   string   `json:"title"`
	Address *Address `json:"address"`
}

type FilingSummary struct {
	Date        string  `json:"date"`
	Type        string  `json:"type"`
	Description *string `json:"description"`
}

type User struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Plan          string `json:"plan"`
	CreditBalance int    `json:"credit_balance"`
	CreatedAt     string `json:"created_at"`
}

type RequestAccessParams struct {
	Email       string `json:"email"`
	AcceptTerms bool   `json:"accept_terms"`
}

type RequestAccessResponse struct {
	Message string `json:"message"`
}

type VerifyAccessParams struct {
	Email string  `json:"email"`
	Code  string  `json:"code"`
	Label *string `json:"label,omitempty"`
}

type VerifyAccessResponse struct {
	APIKey string `json:"api_key"`
	KeyID  string `json:"key_id"`
	Label  string `json:"label"`
}

type ResponseMeta struct {
	CreditsRemaining   *int `json:"credits_remaining"`
	CreditsCharged     *int `json:"credits_charged"`
	RateLimitLimit     *int `json:"rate_limit_limit"`
	RateLimitRemaining *int `json:"rate_limit_remaining"`
	RateLimitReset     *int `json:"rate_limit_reset"`
}

type MessageResponse struct {
	Message string `json:"message"`
}

type ConfigResponse struct {
	Jurisdictions interface{} `json:"jurisdictions"`
	Checker       interface{} `json:"checker"`
	Pricing       interface{} `json:"pricing"`
	Features      interface{} `json:"features"`
	RateLimits    interface{} `json:"rateLimits"`
	Status        interface{} `json:"status"`
	Legal         interface{} `json:"legal"`
	Docs          interface{} `json:"docs"`
}

// JurisdictionCapabilities describes what a jurisdiction supports.
type JurisdictionCapabilities struct {
	CanSearch     bool `json:"canSearch"`
	CanGetEntity  bool `json:"canGetEntity"`
	SupportsQuick bool `json:"supportsQuick"`
	SupportsDeep  bool `json:"supportsDeep"`
	// AvailableFields lists the fields this jurisdiction can return, as
	// camelCase names (e.g. "entityName", "jurisdictionId").
	AvailableFields []string `json:"availableFields"`
	// AlwaysAsync reports that a verification whose result is not already on
	// record is always delivered asynchronously (202 + job_id).
	AlwaysAsync bool `json:"alwaysAsync"`
}

// JurisdictionInfo is one entry of GET /v1/jurisdictions.
type JurisdictionInfo struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Active reports whether the jurisdiction is currently available for
	// verification. The list also includes registered but inactive ones.
	Active       bool                     `json:"active"`
	Capabilities JurisdictionCapabilities `json:"capabilities"`
}

type JurisdictionsResponse struct {
	Jurisdictions []JurisdictionInfo `json:"jurisdictions"`
}

// VerificationLevel values accepted by the API.
// Use VerificationLevelQuick for a fast lookup or VerificationLevelDeep for a
// thorough verification.
const (
	VerificationLevelQuick = "quick"
	VerificationLevelDeep  = "deep"
)

type VerifyParams struct {
	EntityName   string `json:"entity_name"`
	Jurisdiction string `json:"jurisdiction"`
	EntityType   string `json:"entity_type,omitempty"`
	// VerificationLevel selects the tier of verification to run.
	// Accepted values: "quick" (VerificationLevelQuick) or "deep" (VerificationLevelDeep).
	VerificationLevel string `json:"verification_level,omitempty"`
	ForceRefresh      *bool  `json:"force_refresh,omitempty"`
	WebhookURL        string `json:"webhook_url,omitempty"`
	// IdempotencyKey is sent as the Idempotency-Key header (max 128 chars), not
	// in the body. When empty, Verify generates a UUID v4 per call. Use a new key
	// for every distinct request: a key reused with a different body is refused
	// with 422 IDEMPOTENCY_KEY_REUSED.
	IdempotencyKey string `json:"-"`
}

// VerificationReason explains why full verification was unavailable.
// Present on VerifyResponse only when FullVerificationAvailable is false.
type VerificationReason struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// VerificationData is the result object carried in `data` by a verify
// response, a completed job status, and a VerificationResult. A quick result
// fills Exists, Status, GoodStanding, EntityName and Jurisdiction; a deep
// result also fills the remaining fields. A nil GoodStanding means not stated: do
// not read it as false.
type VerificationData struct {
	Exists               bool             `json:"exists"`
	Status               string           `json:"status"`
	GoodStanding         *bool            `json:"good_standing"`
	EntityName           string           `json:"entity_name"`
	Jurisdiction         string           `json:"jurisdiction"`
	EntityType           *string          `json:"entity_type,omitempty"`
	FormationDate        *string          `json:"formation_date,omitempty"`
	JurisdictionID       *string          `json:"jurisdiction_id,omitempty"`
	RegisteredAgent      *RegisteredAgent `json:"registered_agent,omitempty"`
	Officers             []Officer        `json:"officers,omitempty"`
	PrincipalAddress     *Address         `json:"principal_address,omitempty"`
	FilingHistorySummary []FilingSummary  `json:"filing_history_summary,omitempty"`
}

// decodeVerificationData decodes a raw `data` payload; nil when absent.
func decodeVerificationData(raw json.RawMessage) (*VerificationData, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var d VerificationData
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

type VerifyResponse struct {
	Status         string          `json:"status"`
	Data           json.RawMessage `json:"data,omitempty"`
	JobID          *string         `json:"job_id,omitempty"`
	EntityID       *string         `json:"entity_id,omitempty"`
	Cached         bool            `json:"cached"`
	CreditsCharged int             `json:"credits_charged"`
	// VerificationLevel is the tier actually performed for this request.
	// One of "quick" (VerificationLevelQuick) or "deep" (VerificationLevelDeep).
	VerificationLevel string `json:"verification_level"`
	// FullVerificationAvailable reports whether the deep tier is available for
	// this jurisdiction.
	FullVerificationAvailable bool `json:"full_verification_available"`
	// Reason is present when full verification is unavailable.
	Reason *VerificationReason `json:"reason,omitempty"`
}

// Job status values returned by GetStatus.
const (
	JobStatusPending   = "pending"
	JobStatusRunning   = "running"
	JobStatusCompleted = "completed"
	JobStatusFailed    = "failed"
)

// JobStatusResponse is the GET /v1/verify/status/:jobId response.
//
// Only Status is guaranteed. Older API deployments return just
// {status, data?, error?, entityId?}; the other fields are filled when present.
// EntityID is normalized from `entity_id`, falling back to the deprecated
// camelCase `entityId` alias.
type JobStatusResponse struct {
	JobID        string  `json:"job_id,omitempty"`
	Status       string  `json:"status"`
	Jurisdiction string  `json:"jurisdiction,omitempty"`
	CreatedAt    string  `json:"created_at,omitempty"`
	CompletedAt  *string `json:"completed_at,omitempty"`
	// Data is the verification result (same quick/deep object as a synchronous
	// verify's Data); present when Status is "completed".
	Data json.RawMessage `json:"data,omitempty"`
	// EntityID is the matched entity, present on a completed job with a match.
	EntityID *string `json:"entity_id,omitempty"`
	// Error is a human-readable failure message; present when Status is "failed".
	Error *string `json:"error,omitempty"`
	// ErrorCode says why the job failed, as the code a synchronous Verify would
	// have answered with (compare with the ErrCode constants). It is nil for a job
	// that failed before codes were recorded and on older API versions. Treat an
	// unknown code as a general failure.
	ErrorCode *string `json:"error_code,omitempty"`
	// CreditsRefunded reports whether credits were refunded for a failed job.
	CreditsRefunded *bool `json:"credits_refunded,omitempty"`
}

// UnmarshalJSON decodes a job status, normalizing entity_id from the
// deprecated `entityId` alias when needed.
func (j *JobStatusResponse) UnmarshalJSON(b []byte) error {
	type plain JobStatusResponse
	var aux struct {
		plain
		LegacyEntityID *string `json:"entityId"`
	}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	*j = JobStatusResponse(aux.plain)
	if (j.EntityID == nil || *j.EntityID == "") && aux.LegacyEntityID != nil {
		j.EntityID = aux.LegacyEntityID
	}
	return nil
}

// VerificationResult is the final outcome returned by VerifyAndWait, for both
// synchronous (200) and async (202 + polling) verifications.
type VerificationResult struct {
	// Status is always "completed".
	Status string `json:"status"`
	// Data is the quick or deep verification result object.
	Data json.RawMessage `json:"data,omitempty"`
	// EntityID is the matched entity ID, when a match was found.
	EntityID *string `json:"entity_id,omitempty"`
	// VerificationLevel is the tier actually performed ("quick" or "deep").
	VerificationLevel         string              `json:"verification_level"`
	FullVerificationAvailable bool                `json:"full_verification_available"`
	Reason                    *VerificationReason `json:"reason,omitempty"`
	// JobID is set when the result was delivered through an async job.
	JobID          *string `json:"job_id,omitempty"`
	Cached         bool    `json:"cached"`
	CreditsCharged int     `json:"credits_charged"`
}

type PollOptions struct {
	PollInterval   time.Duration
	Timeout        time.Duration
	OnStatusChange func(JobStatusResponse)
}

type Entity struct {
	ID                   string           `json:"id"`
	EntityName           string           `json:"entity_name"`
	Jurisdiction         string           `json:"jurisdiction"`
	EntityType           string           `json:"entity_type"`
	Status               string           `json:"status"`
	JurisdictionID       *string          `json:"jurisdiction_id"`
	GoodStanding         *bool            `json:"good_standing"` // nil: not stated
	FormationDate        *string          `json:"formation_date"`
	RegisteredAgent      *RegisteredAgent `json:"registered_agent"`
	Officers             []Officer        `json:"officers"`
	PrincipalAddress     *Address         `json:"principal_address"`
	FilingHistorySummary []FilingSummary  `json:"filing_history_summary"`
	// LastVerifiedAt is the timestamp of the most recent verification of this
	// entity. Cache-only; absent on freshly verified entities.
	LastVerifiedAt *string `json:"last_verified_at,omitempty"`
	// Snapshots is the count of recorded snapshots for this entity. Cache-only.
	Snapshots *int   `json:"snapshots,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type HistoryParams struct {
	Limit  *int
	Offset *int
}

type PaginatedSnapshots struct {
	Snapshots []json.RawMessage `json:"snapshots"`
	Total     int               `json:"total"`
	Limit     int               `json:"limit"`
	Offset    int               `json:"offset"`
}

type SearchParams struct {
	EntityName   string `json:"entity_name"`
	Jurisdiction string `json:"jurisdiction,omitempty"`
	EntityType   string `json:"entity_type,omitempty"`
	Limit        *int   `json:"limit,omitempty"`
	Offset       *int   `json:"offset,omitempty"`
}

type SearchResult struct {
	EntityName     string  `json:"entity_name"`
	Jurisdiction   string  `json:"jurisdiction"`
	EntityType     string  `json:"entity_type"`
	Status         string  `json:"status"`
	JurisdictionID *string `json:"jurisdiction_id"`
	Confidence     float64 `json:"confidence"`
}

// SearchResponse is the POST /v1/search response. Check JurisdictionsFailed and
// JurisdictionsIncomplete before you treat Results as the full picture.
type SearchResponse struct {
	Results               []SearchResult `json:"results"`
	Total                 int            `json:"total"`
	Limit                 int            `json:"limit"`
	Offset                int            `json:"offset"`
	JurisdictionsSearched []string       `json:"jurisdictions_searched"`
	// JurisdictionsFailed lists jurisdictions where the search could not be
	// completed. Not charged. Empty Results say nothing about these.
	JurisdictionsFailed []string `json:"jurisdictions_failed"`
	// JurisdictionsIncomplete lists jurisdictions where more businesses match the
	// name than Results lists, none of them a close match. Charged as usual.
	// Search again with a more complete name to narrow the list. Empty when the
	// API does not report it.
	JurisdictionsIncomplete []string `json:"jurisdictions_incomplete"`
	CreditsCharged          int      `json:"credits_charged"`
}

type ApiKeyInfo struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Prefix    string `json:"prefix"`
	RateLimit int    `json:"rate_limit"`
	IsActive  bool   `json:"is_active"`
	CreatedAt string `json:"created_at"`
}

type Account struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	// PendingEmail is a requested new address awaiting confirmation via
	// Account.ConfirmEmailChange, or nil.
	PendingEmail  *string      `json:"pending_email"`
	Plan          string       `json:"plan"`
	CreditBalance int          `json:"credit_balance"`
	APIKeys       []ApiKeyInfo `json:"api_keys"`
	CreatedAt     string       `json:"created_at"`
}

// WebhookSecret is the account's webhook signing secret
// (GET /v1/account/webhook-secret, POST /v1/account/webhook-secret/rotate).
type WebhookSecret struct {
	// Secret (whsec_...) is the key for VerifyWebhookSignature.
	Secret    string `json:"secret"`
	CreatedAt string `json:"created_at"`
	// PreviousSecretExpiresAt is set after a rotation: until then (24 hours)
	// the previous secret keeps signing deliveries alongside the new one. Nil
	// when no previous secret is active.
	PreviousSecretExpiresAt *string `json:"previous_secret_expires_at"`
}

type UsageEntry struct {
	Date         string  `json:"date"`
	Endpoint     string  `json:"endpoint"`
	Jurisdiction *string `json:"jurisdiction"`
	RequestCount int     `json:"request_count"`
	CreditsUsed  int     `json:"credits_used"`
}

type EndpointSummary struct {
	Endpoint      string `json:"endpoint"`
	TotalRequests int    `json:"total_requests"`
	TotalCredits  int    `json:"total_credits"`
}

type JurisdictionSummary struct {
	Jurisdiction  string `json:"jurisdiction"`
	TotalRequests int    `json:"total_requests"`
	TotalCredits  int    `json:"total_credits"`
}

type UsageStats struct {
	PeriodDays     int                   `json:"period_days"`
	Daily          []UsageEntry          `json:"daily"`
	ByEndpoint     []EndpointSummary     `json:"by_endpoint"`
	ByJurisdiction []JurisdictionSummary `json:"by_jurisdiction"`
}

type DataExportProfile struct {
	ID              string  `json:"id"`
	Email           string  `json:"email"`
	EmailVerified   bool    `json:"email_verified"`
	Plan            string  `json:"plan"`
	CreditBalance   int     `json:"credit_balance"`
	TermsAcceptedAt *string `json:"terms_accepted_at"`
	TermsVersion    *string `json:"terms_version"`
	CreatedAt       string  `json:"created_at"`
}

type DataExportApiKey struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	Prefix    string  `json:"prefix"`
	RateLimit int     `json:"rate_limit"`
	IsActive  bool    `json:"is_active"`
	CreatedAt string  `json:"created_at"`
	RevokedAt *string `json:"revoked_at"`
}

type DataExportTransaction struct {
	ID           string  `json:"id"`
	Amount       int     `json:"amount"`
	BalanceAfter int     `json:"balance_after"`
	Type         string  `json:"type"`
	Description  string  `json:"description"`
	ReferenceID  *string `json:"reference_id"`
	CreatedAt    string  `json:"created_at"`
}

type DataExportJob struct {
	ID           string `json:"id"`
	Jurisdiction string `json:"jurisdiction"`
	// Query is the verification request as submitted, a JSON object.
	Query          json.RawMessage `json:"query"`
	Status         string          `json:"status"`
	CreditsCharged int             `json:"credits_charged"`
	CreatedAt      string          `json:"created_at"`
	CompletedAt    *string         `json:"completed_at"`
}

type DataExport struct {
	Profile            DataExportProfile       `json:"profile"`
	APIKeys            []DataExportApiKey      `json:"api_keys"`
	CreditTransactions []DataExportTransaction `json:"credit_transactions"`
	VerificationJobs   []DataExportJob         `json:"verification_jobs"`
	UsageStats         []UsageEntry            `json:"usage_stats"`
}

type CreateKeyResponse struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Prefix  string `json:"prefix"`
	Label   string `json:"label"`
	Message string `json:"message"`
}

type BillingParams struct {
	Limit  *int
	Offset *int
}

// Credit transaction types. The list may grow; Type is a plain string so
// unknown values decode fine.
const (
	TransactionTypePurchase          = "purchase"
	TransactionTypeDeduction         = "deduction"
	TransactionTypeRefund            = "refund"
	TransactionTypeFreeReplenishment = "free_replenishment"
	TransactionTypeAdjustment        = "adjustment"
)

// CreditPackage is a purchasable credit package (see Billing.Purchase).
type CreditPackage struct {
	ID           string `json:"id"`
	Credits      int    `json:"credits"`
	PriceInCents int    `json:"priceInCents"`
	Label        string `json:"label"`
}

// CreditTransaction is one ledger entry from GET /v1/billing.
// Note the API uses camelCase keys for these entries.
type CreditTransaction struct {
	ID           string  `json:"id"`
	Amount       int     `json:"amount"`
	BalanceAfter int     `json:"balanceAfter"`
	Type         string  `json:"type"`
	Description  string  `json:"description"`
	ReferenceID  *string `json:"referenceId"`
	CreatedAt    string  `json:"createdAt"`
}

type BillingInfo struct {
	Balance      int                 `json:"balance"`
	Packages     []CreditPackage     `json:"packages"`
	Transactions []CreditTransaction `json:"transactions"`
}

type PurchaseResponse struct {
	SessionID string `json:"session_id"`
	URL       string `json:"url"`
}

type CheckerResult struct {
	EntityName   string  `json:"entity_name"`
	EntityType   string  `json:"entity_type"`
	Status       string  `json:"status"`
	Jurisdiction string  `json:"jurisdiction"`
	Confidence   float64 `json:"confidence"`
}

type CheckerResponse struct {
	Results      []CheckerResult `json:"results"`
	Query        string          `json:"query"`
	Jurisdiction string          `json:"jurisdiction"`
	Total        int             `json:"total"`
}

// DecodeData decodes Data into a VerificationData (nil when absent).
func (r *VerifyResponse) DecodeData() (*VerificationData, error) {
	return decodeVerificationData(r.Data)
}

// DecodeData decodes Data into a VerificationData (nil when absent).
func (r *JobStatusResponse) DecodeData() (*VerificationData, error) {
	return decodeVerificationData(r.Data)
}

// DecodeData decodes Data into a VerificationData (nil when absent).
func (r *VerificationResult) DecodeData() (*VerificationData, error) {
	return decodeVerificationData(r.Data)
}
