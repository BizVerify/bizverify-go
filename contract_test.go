package bizverify

import (
	"bytes"
	"encoding/json"
	"testing"
)

// strictDecode decodes data into v and fails on any field the model does not
// declare, so a field added to the API surfaces here instead of being dropped.
func strictDecode(t *testing.T, name string, data []byte, v interface{}) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Errorf("%s: strict decode into %T: %v", name, v, err)
	}
}

// jobStatusPlain drops JobStatusResponse's UnmarshalJSON so the strict decoder
// sees its fields; entityId is the deprecated alias handled by that method.
type jobStatusPlain JobStatusResponse

type jobStatusStrict struct {
	jobStatusPlain
	LegacyEntityID *string `json:"entityId"`
}

func TestContractFixturesDecodeStrictly(t *testing.T) {
	cases := []struct {
		file  string
		model func() interface{}
		// data, when set, returns the nested `data` payload to check as VerificationData.
		data func(v interface{}) json.RawMessage
	}{
		{"account.json", func() interface{} { return &Account{} }, nil},
		{"account-data-export.json", func() interface{} { return &DataExport{} }, nil},
		{"account-pending-email.json", func() interface{} { return &Account{} }, nil},
		{"account-email-confirmed.json", func() interface{} { return &Account{} }, nil},
		{"billing.json", func() interface{} { return &BillingInfo{} }, nil},
		{"config.json", func() interface{} { return &ConfigResponse{} }, nil},
		{"entity.json", func() interface{} { return &Entity{} }, nil},
		{"entity-history.json", func() interface{} { return &PaginatedSnapshots{} }, nil},
		{"error-with-suggestion.json", func() interface{} { return &errorResponseBody{} }, nil},
		{"error-idempotency-conflict.json", func() interface{} { return &errorResponseBody{} }, nil},
		{"error-insufficient-credits.json", func() interface{} { return &errorResponseBody{} }, nil},
		{"jurisdictions.json", func() interface{} { return &JurisdictionsResponse{} }, nil},
		{"search.json", func() interface{} { return &SearchResponse{} }, nil},
		{"search-auto.json", func() interface{} { return &SearchResponse{} }, nil},
		{"usage.json", func() interface{} { return &UsageStats{} }, nil},
		{"webhook-secret.json", func() interface{} { return &WebhookSecret{} }, nil},
		{"webhook-secret-rotated.json", func() interface{} { return &WebhookSecret{} }, nil},
		{"verify-async-202.json", func() interface{} { return &VerifyResponse{} }, nil},
		{"verify-sync-200.json", func() interface{} { return &VerifyResponse{} },
			func(v interface{}) json.RawMessage { return v.(*VerifyResponse).Data }},
		{"verify-sync-deep-200.json", func() interface{} { return &VerifyResponse{} },
			func(v interface{}) json.RawMessage { return v.(*VerifyResponse).Data }},
		{"verify-sync-quick-only-200.json", func() interface{} { return &VerifyResponse{} },
			func(v interface{}) json.RawMessage { return v.(*VerifyResponse).Data }},
		{"job-status-pending.json", func() interface{} { return &jobStatusStrict{} }, nil},
		{"job-status-running.json", func() interface{} { return &jobStatusStrict{} }, nil},
		{"job-status-failed.json", func() interface{} { return &jobStatusStrict{} }, nil},
		{"job-status-failed-legacy.json", func() interface{} { return &jobStatusStrict{} }, nil},
		{"job-status-completed-legacy.json", func() interface{} { return &jobStatusStrict{} },
			func(v interface{}) json.RawMessage { return v.(*jobStatusStrict).Data }},
		{"job-status-completed.json", func() interface{} { return &jobStatusStrict{} },
			func(v interface{}) json.RawMessage { return v.(*jobStatusStrict).Data }},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			v := c.model()
			strictDecode(t, c.file, loadFixture(t, c.file), v)
			if c.data != nil {
				strictDecode(t, c.file+" data", c.data(v), &VerificationData{})
			}
		})
	}
}

// assertOfficersMatch checks decoded officers against the fixture, including
// officers whose address is an object rather than null.
func assertOfficersMatch(t *testing.T, got []Officer, want interface{}) {
	t.Helper()
	wantList, _ := want.([]interface{})
	if len(got) != len(wantList) {
		t.Fatalf("expected %d officers, got %d", len(wantList), len(got))
	}
	withAddress := 0
	for i, o := range got {
		w := wantList[i]
		if o.Name != jstr(t, w, "name") || o.Title != jstr(t, w, "title") {
			t.Errorf("officer[%d] name/title: %+v", i, o)
		}
		wantAddr, isObject := jget(t, w, "address").(map[string]interface{})
		if !isObject {
			if o.Address != nil {
				t.Errorf("officer[%d]: expected nil address, got %+v", i, o.Address)
			}
			continue
		}
		withAddress++
		if o.Address == nil {
			t.Fatalf("officer[%d]: address object did not decode", i)
		}
		if o.Address.Line1 != wantAddr["line1"] || o.Address.City != wantAddr["city"] || o.Address.Country != wantAddr["country"] {
			t.Errorf("officer[%d] address: %+v", i, o.Address)
		}
		if pc, _ := wantAddr["postal_code"].(string); o.Address.PostalCode == nil || *o.Address.PostalCode != pc {
			t.Errorf("officer[%d] postal code: %v", i, o.Address.PostalCode)
		}
	}
	if withAddress == 0 {
		t.Error("fixture should contain at least one officer with an address object")
	}
}

func TestOfficerAddressObjectsDecode(t *testing.T) {
	t.Run("verify-sync-deep-200.json", func(t *testing.T) {
		var resp VerifyResponse
		decodeFixture(t, "verify-sync-deep-200.json", &resp)
		data, err := resp.DecodeData()
		if err != nil || data == nil {
			t.Fatalf("decode data: %v", err)
		}
		assertOfficersMatch(t, data.Officers, jget(t, fixtureJSON(t, "verify-sync-deep-200.json"), "data", "officers"))
	})
	t.Run("job-status-completed.json", func(t *testing.T) {
		var j JobStatusResponse
		decodeFixture(t, "job-status-completed.json", &j)
		data, err := j.DecodeData()
		if err != nil || data == nil {
			t.Fatalf("decode data: %v", err)
		}
		assertOfficersMatch(t, data.Officers, jget(t, fixtureJSON(t, "job-status-completed.json"), "data", "officers"))
	})
	t.Run("entity.json", func(t *testing.T) {
		var e Entity
		decodeFixture(t, "entity.json", &e)
		assertOfficersMatch(t, e.Officers, jget(t, fixtureJSON(t, "entity.json"), "officers"))
	})
}

func TestVerifyDeepDataDecodes(t *testing.T) {
	var resp VerifyResponse
	decodeFixture(t, "verify-sync-deep-200.json", &resp)
	want := fixtureJSON(t, "verify-sync-deep-200.json")
	data, err := resp.DecodeData()
	if err != nil || data == nil {
		t.Fatalf("decode data: %v", err)
	}
	if resp.VerificationLevel != VerificationLevelDeep || data.EntityName != jstr(t, want, "data", "entity_name") {
		t.Errorf("wrong deep response: %+v / %+v", resp, data)
	}
	if data.RegisteredAgent == nil || data.RegisteredAgent.Name != jstr(t, want, "data", "registered_agent", "name") {
		t.Errorf("wrong registered agent: %+v", data.RegisteredAgent)
	}
	if len(data.FilingHistorySummary) != jlen(t, want, "data", "filing_history_summary") {
		t.Errorf("wrong filing history: %+v", data.FilingHistorySummary)
	}

	var quick VerifyResponse
	decodeFixture(t, "verify-sync-200.json", &quick)
	q, err := quick.DecodeData()
	if err != nil || q == nil || q.EntityType != nil || q.Officers != nil {
		t.Errorf("quick data should leave deep fields empty: %+v (%v)", q, err)
	}
	var async VerifyResponse
	decodeFixture(t, "verify-async-202.json", &async)
	if d, err := async.DecodeData(); d != nil || err != nil {
		t.Errorf("async response has no data: %+v (%v)", d, err)
	}
}

func TestSearchAutoPartialResult(t *testing.T) {
	var resp SearchResponse
	decodeFixture(t, "search-auto.json", &resp)
	want := fixtureJSON(t, "search-auto.json")
	if resp.Total != jint(t, want, "total") || len(resp.Results) != jlen(t, want, "results") {
		t.Errorf("wrong totals: %+v", resp)
	}
	if len(resp.JurisdictionsFailed) == 0 || len(resp.JurisdictionsFailed) != jlen(t, want, "jurisdictions_failed") {
		t.Errorf("expected failed jurisdictions: %v", resp.JurisdictionsFailed)
	}
	if resp.CreditsCharged != jint(t, want, "credits_charged") {
		t.Errorf("wrong credits: %d", resp.CreditsCharged)
	}
	for i, r := range resp.Results {
		if r.Confidence != jget(t, want, "results", i, "confidence").(float64) || r.Jurisdiction != jstr(t, want, "results", i, "jurisdiction") {
			t.Errorf("wrong result[%d]: %+v", i, r)
		}
	}
}

func TestEntityHistoryFixture(t *testing.T) {
	var resp PaginatedSnapshots
	decodeFixture(t, "entity-history.json", &resp)
	want := fixtureJSON(t, "entity-history.json")
	if resp.Total != jint(t, want, "total") || resp.Limit != jint(t, want, "limit") || len(resp.Snapshots) != jlen(t, want, "snapshots") {
		t.Fatalf("wrong history page: %+v", resp)
	}
	var snap struct {
		ID         string          `json:"id"`
		Data       json.RawMessage `json:"data"`
		VerifiedAt string          `json:"verified_at"`
	}
	if err := json.Unmarshal(resp.Snapshots[0], &snap); err != nil {
		t.Fatal(err)
	}
	if snap.ID != jstr(t, want, "snapshots", 0, "id") || snap.VerifiedAt != jstr(t, want, "snapshots", 0, "verified_at") || len(snap.Data) == 0 {
		t.Errorf("wrong snapshot: %+v", snap)
	}
}
