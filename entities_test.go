package bizverify

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestEntitiesGet(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/entity/ent_123" {
			t.Errorf("wrong path: %s", r.URL.Path)
		}
		writeFixture(t, w, 200, "entity.json")
	})
	entity, err := client.Entities.Get(context.Background(), "ent_123")
	if err != nil {
		t.Fatal(err)
	}
	want := fixtureJSON(t, "entity.json")
	if entity.ID != jstr(t, want, "id") || entity.EntityName != jstr(t, want, "entity_name") || entity.Status != jstr(t, want, "status") {
		t.Errorf("wrong entity: %+v", entity)
	}
	if entity.RegisteredAgent == nil || entity.RegisteredAgent.Name != jstr(t, want, "registered_agent", "name") {
		t.Error("wrong registered agent")
	}
	if entity.Snapshots == nil || *entity.Snapshots != jint(t, want, "snapshots") {
		t.Errorf("wrong snapshots count: %v", entity.Snapshots)
	}
}

// canonicalEntityJSON is the unwrapped, deep-shaped response the API now
// returns from GET /v1/entity/:id (synthetic example data).
const canonicalEntityJSON = `{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "jurisdiction": "us-fl",
  "jurisdiction_id": "L21000098765",
  "entity_name": "ACME WIDGETS LLC",
  "entity_type": "llc",
  "status": "active",
  "good_standing": true,
  "formation_date": "2021-03-15",
  "registered_agent": { "name": "JANE AGENT", "address": { "line1": "100 AGENT WAY", "line2": null, "city": "TALLAHASSEE", "state": "FL", "postal_code": "32301", "country": "US" } },
  "officers": [ { "name": "JOHN DOE", "title": "Manager", "address": null } ],
  "principal_address": { "line1": "200 COMMERCE BLVD", "line2": "SUITE 400", "city": "MIAMI", "state": "FL", "postal_code": "33131", "country": "US" },
  "filing_history_summary": [ { "date": "2024-01-10", "type": "ANNUAL REPORT", "description": null } ],
  "last_verified_at": "2026-06-13T10:30:00.000Z",
  "snapshots": 3,
  "created_at": "2024-01-05T08:00:00.000Z",
  "updated_at": "2026-06-13T10:30:00.000Z"
}`

// TestEntitiesGetUnwrappedShape proves Get() fully populates Entity from the
// unwrapped, deep-shaped API response (regression for the old wrapper shape
// that decoded into a zero-valued struct).
func TestEntitiesGetUnwrappedShape(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(canonicalEntityJSON))
	})
	e, err := client.Entities.Get(context.Background(), "550e8400-e29b-41d4-a716-446655440000")
	if err != nil {
		t.Fatal(err)
	}
	if e.ID == "" {
		t.Error("expected ID to be populated")
	}
	if e.EntityName != "ACME WIDGETS LLC" {
		t.Errorf("wrong entity name: %q", e.EntityName)
	}
	if e.RegisteredAgent == nil || e.RegisteredAgent.Name == "" || e.RegisteredAgent.Address == nil || e.RegisteredAgent.Address.City != "TALLAHASSEE" {
		t.Errorf("registered agent not fully populated: %+v", e.RegisteredAgent)
	}
	if len(e.Officers) != 1 || e.Officers[0].Title != "Manager" {
		t.Errorf("officers not populated: %+v", e.Officers)
	}
	if e.PrincipalAddress == nil || e.PrincipalAddress.Line1 == "" {
		t.Errorf("principal address not populated: %+v", e.PrincipalAddress)
	}
	if len(e.FilingHistorySummary) != 1 {
		t.Errorf("filing history not populated: %+v", e.FilingHistorySummary)
	}
	if e.LastVerifiedAt == nil {
		t.Error("expected last_verified_at to be populated")
	}
	if e.Snapshots == nil || *e.Snapshots != 3 {
		t.Errorf("expected snapshots == 3, got %v", e.Snapshots)
	}
	if e.CreatedAt == "" || e.UpdatedAt == "" {
		t.Errorf("expected timestamps to be populated: created=%q updated=%q", e.CreatedAt, e.UpdatedAt)
	}
}

// TestVerifyResponseTierFields proves the divergence-G fields decode.
func TestVerifyResponseTierFields(t *testing.T) {
	body := `{
		"status": "completed",
		"cached": false,
		"credits_charged": 1,
		"verification_level": "quick",
		"full_verification_available": false,
		"reason": { "code": "DEEP_UNAVAILABLE", "message": "Full verification is not available for this jurisdiction." }
	}`
	var resp VerifyResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.VerificationLevel != VerificationLevelQuick {
		t.Errorf("wrong verification level: %q", resp.VerificationLevel)
	}
	if resp.FullVerificationAvailable {
		t.Error("expected full_verification_available to be false")
	}
	if resp.Reason == nil || resp.Reason.Code != "DEEP_UNAVAILABLE" || resp.Reason.Message == "" {
		t.Errorf("reason not populated: %+v", resp.Reason)
	}
}

func TestEntitiesHistoryNoParams(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/entity/ent_123/history" {
			t.Errorf("wrong path: %s", r.URL.Path)
		}
		writeFixture(t, w, 200, "entity-history.json")
	})
	resp, err := client.Entities.History(context.Background(), "ent_123", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != jint(t, fixtureJSON(t, "entity-history.json"), "total") {
		t.Errorf("wrong total: %d", resp.Total)
	}
}

func TestEntitiesHistoryWithParams(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "10" {
			t.Errorf("expected limit=10, got %s", r.URL.Query().Get("limit"))
		}
		if r.URL.Query().Get("offset") != "5" {
			t.Errorf("expected offset=5, got %s", r.URL.Query().Get("offset"))
		}
		writeFixture(t, w, 200, "entity-history.json")
	})
	client.Entities.History(context.Background(), "ent_123", &HistoryParams{
		Limit: ptr(10), Offset: ptr(5),
	})
}
