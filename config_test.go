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
	if first["code"] != "us-de" {
		t.Errorf("wrong first us jurisdiction: %v", first)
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
	if len(resp.Jurisdictions) != 3 {
		t.Fatalf("expected 3 jurisdictions, got %d", len(resp.Jurisdictions))
	}
	fl := resp.Jurisdictions[0]
	if fl.Code != "us-fl" || fl.Name != "Florida" {
		t.Errorf("wrong jurisdiction: %+v", fl)
	}
	if fl.Capabilities.CanSearch || !fl.Capabilities.CanGetEntity || !fl.Capabilities.SupportsQuick || !fl.Capabilities.SupportsDeep {
		t.Errorf("wrong capabilities: %+v", fl.Capabilities)
	}
	if len(fl.Capabilities.AvailableFields) != 8 {
		t.Errorf("wrong available fields: %v", fl.Capabilities.AvailableFields)
	}
	de := resp.Jurisdictions[1]
	if !de.Capabilities.CanSearch || de.Capabilities.SupportsDeep {
		t.Errorf("wrong us-de capabilities: %+v", de.Capabilities)
	}
}
