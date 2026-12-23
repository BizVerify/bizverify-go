package bizverify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

func TestAccountGet(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/account" {
			t.Errorf("wrong path: %s", r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "test-key" {
			t.Error("expected API key auth")
		}
		writeFixture(t, w, 200, "account.json")
	})
	account, err := client.Account.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if account.CreditBalance != 50 {
		t.Errorf("wrong balance: %d", account.CreditBalance)
	}
	if account.PendingEmail != nil {
		t.Errorf("expected nil pending email, got %v", *account.PendingEmail)
	}
	if len(account.APIKeys) != 1 || account.APIKeys[0].RateLimit != 60 {
		t.Errorf("wrong api keys: %+v", account.APIKeys)
	}
}

func TestAccountUsageWithDays(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("days") != "7" {
			t.Errorf("expected days=7, got %s", r.URL.Query().Get("days"))
		}
		writeFixture(t, w, 200, "usage.json")
	})
	days := 7
	usage, err := client.Account.Usage(context.Background(), &days)
	if err != nil {
		t.Fatal(err)
	}
	want := fixtureJSON(t, "usage.json")
	if usage.PeriodDays != jint(t, want, "period_days") {
		t.Errorf("wrong period: %d", usage.PeriodDays)
	}
	if len(usage.Daily) != jlen(t, want, "daily") {
		t.Fatalf("wrong daily: %+v", usage.Daily)
	}
	for i, d := range usage.Daily {
		if d.Date != jstr(t, want, "daily", i, "date") || d.Endpoint != jstr(t, want, "daily", i, "endpoint") ||
			d.RequestCount != jint(t, want, "daily", i, "request_count") || d.CreditsUsed != jint(t, want, "daily", i, "credits_used") {
			t.Errorf("wrong daily[%d]: %+v", i, d)
		}
		wantJ, _ := jget(t, want, "daily", i, "jurisdiction").(string)
		if (d.Jurisdiction == nil) != (wantJ == "") || (d.Jurisdiction != nil && *d.Jurisdiction != wantJ) {
			t.Errorf("wrong daily[%d] jurisdiction: %v", i, d.Jurisdiction)
		}
	}
	if len(usage.ByEndpoint) != jlen(t, want, "by_endpoint") {
		t.Fatalf("wrong by_endpoint: %+v", usage.ByEndpoint)
	}
	for i, e := range usage.ByEndpoint {
		if e.Endpoint != jstr(t, want, "by_endpoint", i, "endpoint") ||
			e.TotalRequests != jint(t, want, "by_endpoint", i, "total_requests") ||
			e.TotalCredits != jint(t, want, "by_endpoint", i, "total_credits") {
			t.Errorf("wrong by_endpoint[%d]: %+v", i, e)
		}
	}
	if len(usage.ByJurisdiction) != jlen(t, want, "by_jurisdiction") {
		t.Fatalf("wrong by_jurisdiction: %+v", usage.ByJurisdiction)
	}
	for i, j := range usage.ByJurisdiction {
		if j.Jurisdiction != jstr(t, want, "by_jurisdiction", i, "jurisdiction") ||
			j.TotalRequests != jint(t, want, "by_jurisdiction", i, "total_requests") ||
			j.TotalCredits != jint(t, want, "by_jurisdiction", i, "total_credits") {
			t.Errorf("wrong by_jurisdiction[%d]: %+v", i, j)
		}
	}
}

func TestAccountUsageNoDays(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeFixture(t, w, 200, "usage.json")
	})
	_, err := client.Account.Usage(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAccountDataExport(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeFixture(t, w, 200, "account-data-export.json")
	})
	export, err := client.Account.DataExport(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := fixtureJSON(t, "account-data-export.json")
	if export.Profile.Email != jstr(t, want, "profile", "email") {
		t.Errorf("wrong email: %s", export.Profile.Email)
	}
	if len(export.APIKeys) != jlen(t, want, "api_keys") || len(export.CreditTransactions) != jlen(t, want, "credit_transactions") ||
		len(export.VerificationJobs) != jlen(t, want, "verification_jobs") || len(export.UsageStats) != jlen(t, want, "usage_stats") {
		t.Fatalf("lost entries: %+v", export)
	}
	var query struct {
		EntityName string `json:"entity_name"`
	}
	if err := json.Unmarshal(export.VerificationJobs[0].Query, &query); err != nil {
		t.Fatal(err)
	}
	if query.EntityName != jstr(t, want, "verification_jobs", 0, "query", "entity_name") {
		t.Errorf("wrong query: %+v", query)
	}
}

func TestAccountUpdateEmail(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PATCH" || r.URL.Path != "/v1/account" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["email"] != "new@example.com" {
			t.Errorf("wrong body: %v", body)
		}
		writeFixture(t, w, 200, "account-pending-email.json")
	})
	account, err := client.Account.UpdateEmail(context.Background(), "new@example.com")
	if err != nil {
		t.Fatal(err)
	}
	want := fixtureJSON(t, "account-pending-email.json")
	if account.Email != jstr(t, want, "email") {
		t.Errorf("email must stay unchanged until confirmed, got %s", account.Email)
	}
	if account.PendingEmail == nil || *account.PendingEmail != jstr(t, want, "pending_email") {
		t.Errorf("wrong pending email: %v", account.PendingEmail)
	}
}

func TestAccountConfirmEmailChange(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/account/email/verify" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["code"] != "123456" {
			t.Errorf("wrong body: %v", body)
		}
		writeFixture(t, w, 200, "account-email-confirmed.json")
	})
	account, err := client.Account.ConfirmEmailChange(context.Background(), "123456")
	if err != nil {
		t.Fatal(err)
	}
	want := fixtureJSON(t, "account-email-confirmed.json")
	if account.Email != jstr(t, want, "email") || account.PendingEmail != nil {
		t.Errorf("unexpected account after confirm: %+v", account)
	}
	if len(account.APIKeys) != jlen(t, want, "api_keys") || account.APIKeys[0].Prefix != jstr(t, want, "api_keys", 0, "prefix") {
		t.Errorf("wrong api keys: %+v", account.APIKeys)
	}
}

func TestAccountCreateKey(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, fixtureCreateKeyResp)
	})
	resp, err := client.Account.CreateKey(context.Background(), "My Key")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Key != "bv_live_newkey" {
		t.Errorf("wrong key: %s", resp.Key)
	}
}

func TestAccountRevokeKey(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/account/keys/key_123" {
			t.Errorf("wrong path: %s", r.URL.Path)
		}
		w.WriteHeader(204)
	})
	err := client.Account.RevokeKey(context.Background(), "key_123")
	if err != nil {
		t.Fatal(err)
	}
}

func TestAccountGetWebhookSecret(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/account/webhook-secret" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "test-key" {
			t.Error("expected API key auth")
		}
		writeFixture(t, w, 200, "webhook-secret.json")
	})
	got, err := client.Account.GetWebhookSecret(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := fixtureJSON(t, "webhook-secret.json")
	if got.Secret != jstr(t, want, "secret") || got.CreatedAt != jstr(t, want, "created_at") {
		t.Errorf("wrong secret: %+v", got)
	}
	if got.PreviousSecretExpiresAt != nil {
		t.Errorf("expected nil previous expiry, got %v", *got.PreviousSecretExpiresAt)
	}
}

func TestAccountRotateWebhookSecret(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/account/webhook-secret/rotate" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if r.ContentLength > 0 {
			t.Errorf("expected no request body, got %d bytes", r.ContentLength)
		}
		writeFixture(t, w, 200, "webhook-secret-rotated.json")
	})
	got, err := client.Account.RotateWebhookSecret(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := fixtureJSON(t, "webhook-secret-rotated.json")
	if got.Secret != jstr(t, want, "secret") {
		t.Errorf("wrong secret: %+v", got)
	}
	if got.PreviousSecretExpiresAt == nil || *got.PreviousSecretExpiresAt != jstr(t, want, "previous_secret_expires_at") {
		t.Errorf("wrong previous expiry: %v", got.PreviousSecretExpiresAt)
	}
}

func TestAccountRotateWebhookSecretRateLimited(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "1800")
		writeJSON(w, 429, map[string]interface{}{
			"error": map[string]string{"code": "RATE_LIMIT_EXCEEDED", "message": "Too many requests"},
		})
	})
	_, err := client.Account.RotateWebhookSecret(context.Background())
	var rle *RateLimitError
	if !errors.As(err, &rle) {
		t.Fatalf("expected *RateLimitError, got %T: %v", err, err)
	}
	if rle.RetryAfter != 1800 {
		t.Errorf("expected RetryAfter 1800, got %d", rle.RetryAfter)
	}
}
