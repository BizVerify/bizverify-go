package bizverify

import (
	"context"
	"strconv"
)

// AccountService manages user account operations.
type AccountService struct {
	client *httpClient
}

// Get retrieves the current user's account information.
func (s *AccountService) Get(ctx context.Context) (*Account, error) {
	var resp Account
	err := s.client.request(ctx, requestOptions{
		method: "GET",
		path:   "/v1/account",
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// Usage retrieves usage statistics. Pass nil for default period.
func (s *AccountService) Usage(ctx context.Context, days *int) (*UsageStats, error) {
	query := map[string]string{}
	if days != nil {
		query["days"] = strconv.Itoa(*days)
	}
	var resp UsageStats
	err := s.client.request(ctx, requestOptions{
		method: "GET",
		path:   "/v1/account/usage",
		query:  query,
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// DataExport exports all user data (GDPR).
func (s *AccountService) DataExport(ctx context.Context) (*DataExport, error) {
	var resp DataExport
	err := s.client.request(ctx, requestOptions{
		method: "GET",
		path:   "/v1/account/data-export",
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// UpdateEmail requests an email address change. The new address is stored as
// the account's PendingEmail and a 6-digit code is sent to it; the current
// email stays active until the change is confirmed with ConfirmEmailChange.
// Returns the full account (Email unchanged, PendingEmail set).
func (s *AccountService) UpdateEmail(ctx context.Context, email string) (*Account, error) {
	var resp Account
	err := s.client.request(ctx, requestOptions{
		method: "PATCH",
		path:   "/v1/account",
		body:   map[string]string{"email": email},
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// ConfirmEmailChange confirms a pending email change with the 6-digit code sent
// to the new address. On success the new address becomes the account email and
// is marked verified. Returns the updated account.
func (s *AccountService) ConfirmEmailChange(ctx context.Context, code string) (*Account, error) {
	var resp Account
	err := s.client.request(ctx, requestOptions{
		method: "POST",
		path:   "/v1/account/email/verify",
		body:   map[string]string{"code": code},
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetWebhookSecret returns the account's webhook signing secret
// (GET /v1/account/webhook-secret). The secret is created on first use and can
// be read again at any time. Use it with VerifyWebhookSignature.
func (s *AccountService) GetWebhookSecret(ctx context.Context) (*WebhookSecret, error) {
	var resp WebhookSecret
	err := s.client.request(ctx, requestOptions{
		method: "GET",
		path:   "/v1/account/webhook-secret",
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// RotateWebhookSecret replaces the account's webhook signing secret
// (POST /v1/account/webhook-secret/rotate). The previous secret keeps signing
// deliveries alongside the new one until PreviousSecretExpiresAt (24 hours),
// so receivers can switch over without dropping deliveries. Rotation is
// limited to a few times per hour; beyond that it returns a *RateLimitError
// whose RetryAfter is in seconds.
func (s *AccountService) RotateWebhookSecret(ctx context.Context) (*WebhookSecret, error) {
	var resp WebhookSecret
	err := s.client.request(ctx, requestOptions{
		method: "POST",
		path:   "/v1/account/webhook-secret/rotate",
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// CreateKey creates a new API key.
func (s *AccountService) CreateKey(ctx context.Context, label string) (*CreateKeyResponse, error) {
	var resp CreateKeyResponse
	err := s.client.request(ctx, requestOptions{
		method: "POST",
		path:   "/v1/account/keys",
		body:   map[string]string{"label": label},
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// RevokeKey revokes an existing API key.
func (s *AccountService) RevokeKey(ctx context.Context, keyID string) error {
	return s.client.request(ctx, requestOptions{
		method: "DELETE",
		path:   "/v1/account/keys/" + keyID,
		auth:   authAPIKey,
	}, nil)
}
