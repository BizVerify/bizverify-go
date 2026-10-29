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
	if resp.Balance != 64 {
		t.Errorf("wrong balance: %d", resp.Balance)
	}
	if len(resp.Packages) != 4 || resp.Packages[0].ID != "credits_100" || resp.Packages[0].PriceInCents != 800 {
		t.Errorf("wrong packages: %+v", resp.Packages)
	}
	if len(resp.Transactions) != 4 {
		t.Fatalf("expected 4 transactions, got %d", len(resp.Transactions))
	}
	adj := resp.Transactions[0]
	if adj.Type != TransactionTypeAdjustment || adj.Amount != 10 || adj.BalanceAfter != 64 || adj.CreatedAt == "" {
		t.Errorf("wrong adjustment row: %+v", adj)
	}
	refund := resp.Transactions[1]
	if refund.Type != TransactionTypeRefund || refund.ReferenceID == nil {
		t.Errorf("wrong refund row: %+v", refund)
	}
	if resp.Transactions[2].Amount != -15 || resp.Transactions[3].Type != TransactionTypeFreeReplenishment {
		t.Errorf("wrong rows: %+v", resp.Transactions)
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
