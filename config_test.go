package bizverify

import (
	"context"
	"net/http"
	"testing"
)

func TestConfigGet(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/config" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "" {
			t.Error("config endpoint should not send auth headers")
		}
		writeFixture(t, w, 200, "config.json")
	})
	// Clear API key to verify authNone is used
	client.client.mu.Lock()
	client.client.apiKey = ""
	client.client.mu.Unlock()

	resp, err := client.Config.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	j, ok := resp.Jurisdictions.(map[string]interface{})
	if !ok {
		t.Fatalf("expected jurisdictions object, got %T", resp.Jurisdictions)
	}
	supported := j["supported"].(map[string]interface{})
	us := supported["us"].([]interface{})
	first := us[0].(map[string]interface{})
	want := fixtureJSON(t, "config.json")
	if first["code"] != jstr(t, want, "jurisdictions", "supported", "us", 0, "code") {
		t.Errorf("wrong first us jurisdiction: %v", first)
	}
	stats := j["stats"].(map[string]interface{})
	if int(stats["totalJurisdictions"].(float64)) != len(us)+len(supported["international"].([]interface{})) {
		t.Errorf("stats.totalJurisdictions does not match supported lists: %v", stats)
	}
	if _, ok := first["capabilities"].(map[string]interface{}); !ok {
		t.Error("expected capabilities object")
	}
	legal := resp.Legal.(map[string]interface{})
	if legal["acceptable_use_url"] != "https://bizverify.co/acceptable-use" {
		t.Errorf("wrong legal: %v", legal)
	}
}

func TestConfigJurisdictions(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/jurisdictions" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		writeFixture(t, w, 200, "jurisdictions.json")
	})
	resp, err := client.Config.Jurisdictions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := fixtureJSON(t, "jurisdictions.json")
	if len(resp.Jurisdictions) != jlen(t, want, "jurisdictions") {
		t.Fatalf("expected %d jurisdictions, got %d", jlen(t, want, "jurisdictions"), len(resp.Jurisdictions))
	}
	active, inactive := 0, 0
	for i, j := range resp.Jurisdictions {
		w := jget(t, want, "jurisdictions", i)
		c := j.Capabilities
		if j.Code != jstr(t, w, "code") || j.Name != jstr(t, w, "name") || j.Active != jget(t, w, "active").(bool) {
			t.Errorf("wrong jurisdiction[%d]: %+v", i, j)
		}
		if c.CanSearch != jget(t, w, "capabilities", "canSearch").(bool) ||
			c.CanGetEntity != jget(t, w, "capabilities", "canGetEntity").(bool) ||
			c.SupportsQuick != jget(t, w, "capabilities", "supportsQuick").(bool) ||
			c.SupportsDeep != jget(t, w, "capabilities", "supportsDeep").(bool) ||
			len(c.AvailableFields) != jlen(t, w, "capabilities", "availableFields") {
			t.Errorf("wrong capabilities for %s: %+v", j.Code, c)
		}
		if j.Active {
			active++
		} else {
			inactive++
		}
	}
	if active == 0 || inactive == 0 {
		t.Errorf("recorded list should mix active and inactive jurisdictions (active=%d inactive=%d)", active, inactive)
	}
}
