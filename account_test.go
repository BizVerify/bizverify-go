package bizverify

import (
	"context"
	"encoding/json"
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
	if usage.PeriodDays != 30 {
		t.Errorf("wrong period: %d", usage.PeriodDays)
	}
	if len(usage.Daily) != 2 || usage.Daily[0].RequestCount != 12 || usage.Daily[0].CreditsUsed != 40 {
		t.Errorf("wrong daily: %+v", usage.Daily)
	}
	if usage.Daily[1].Jurisdiction != nil {
		t.Error("expected nil jurisdiction on search row")
	}
	if len(usage.ByEndpoint) != 2 || usage.ByEndpoint[0].TotalRequests != 12 || usage.ByEndpoint[0].TotalCredits != 40 {
		t.Errorf("wrong by_endpoint: %+v", usage.ByEndpoint)
	}
	if len(usage.ByJurisdiction) != 1 || usage.ByJurisdiction[0].Jurisdiction != "us-fl" {
		t.Errorf("wrong by_jurisdiction: %+v", usage.ByJurisdiction)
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
		writeJSON(w, 200, fixtureDataExportResp)
	})
	export, err := client.Account.DataExport(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if export.Profile.Email != "test@example.com" {
		t.Errorf("wrong email: %s", export.Profile.Email)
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
	if account.Email != "dev@example.com" {
		t.Errorf("email must stay unchanged until confirmed, got %s", account.Email)
	}
	if account.PendingEmail == nil || *account.PendingEmail != "new@example.com" {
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
	if account.Email != "new@example.com" || account.PendingEmail != nil {
		t.Errorf("unexpected account after confirm: %+v", account)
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
