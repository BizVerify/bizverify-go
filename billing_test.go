package bizverify

import (
	"context"
	"net/http"
	"testing"
)

func TestBillingGet(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/billing" {
			t.Errorf("wrong path: %s", r.URL.Path)
		}
		writeFixture(t, w, 200, "billing.json")
	})
	resp, err := client.Billing.Get(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := fixtureJSON(t, "billing.json")
	if resp.Balance != jint(t, want, "balance") {
		t.Errorf("wrong balance: %d", resp.Balance)
	}
	if len(resp.Packages) != jlen(t, want, "packages") {
		t.Fatalf("wrong packages: %+v", resp.Packages)
	}
	for i, p := range resp.Packages {
		if p.ID != jstr(t, want, "packages", i, "id") || p.Credits != jint(t, want, "packages", i, "credits") ||
			p.PriceInCents != jint(t, want, "packages", i, "priceInCents") || p.Label != jstr(t, want, "packages", i, "label") {
			t.Errorf("wrong package[%d]: %+v", i, p)
		}
	}
	if len(resp.Transactions) != jlen(t, want, "transactions") {
		t.Fatalf("expected %d transactions, got %d", jlen(t, want, "transactions"), len(resp.Transactions))
	}
	types := map[string]bool{}
	for i, tx := range resp.Transactions {
		types[tx.Type] = true
		if tx.ID != jstr(t, want, "transactions", i, "id") || tx.Type != jstr(t, want, "transactions", i, "type") ||
			tx.Amount != jint(t, want, "transactions", i, "amount") ||
			tx.BalanceAfter != jint(t, want, "transactions", i, "balanceAfter") ||
			tx.Description != jstr(t, want, "transactions", i, "description") ||
			tx.CreatedAt != jstr(t, want, "transactions", i, "createdAt") {
			t.Errorf("wrong transaction[%d]: %+v", i, tx)
		}
		wantRef, _ := jget(t, want, "transactions", i, "referenceId").(string)
		if (tx.ReferenceID == nil) != (wantRef == "") || (tx.ReferenceID != nil && *tx.ReferenceID != wantRef) {
			t.Errorf("wrong transaction[%d] referenceId: %v", i, tx.ReferenceID)
		}
	}
	if !types[TransactionTypeAdjustment] {
		t.Error("recorded ledger should include an adjustment row")
	}
}

func TestBillingGetWithParams(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "10" {
			t.Errorf("expected limit=10, got %s", r.URL.Query().Get("limit"))
		}
		writeFixture(t, w, 200, "billing.json")
	})
	client.Billing.Get(context.Background(), &BillingParams{Limit: ptr(10)})
}

func TestBillingPurchase(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/billing/purchase" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		writeJSON(w, 200, fixturePurchaseResp)
	})
	resp, err := client.Billing.Purchase(context.Background(), "pkg_100")
	if err != nil {
		t.Fatal(err)
	}
	if resp.SessionID != "cs_test_123" {
		t.Errorf("wrong session ID: %s", resp.SessionID)
	}
}
