package bizverify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// loadFixture reads a canonical API response fixture from testdata/api/.
// These files are shared byte-for-byte across all BizVerify SDKs.
func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "api", name))
	if err != nil {
		t.Fatalf("load fixture %s: %v", name, err)
	}
	return b
}

// fixtureJSON decodes a fixture into a generic value so tests can derive
// expected values from the recorded file instead of hard-coding them.
func fixtureJSON(t *testing.T, name string) interface{} {
	t.Helper()
	var v interface{}
	if err := json.Unmarshal(loadFixture(t, name), &v); err != nil {
		t.Fatalf("decode fixture %s: %v", name, err)
	}
	return v
}

// jget walks a decoded JSON value by object keys (string) and array indexes (int).
func jget(t *testing.T, v interface{}, path ...interface{}) interface{} {
	t.Helper()
	cur := v
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, ok := cur.(map[string]interface{})
			if !ok {
				t.Fatalf("jget: expected object at %v, got %T", k, cur)
			}
			cur = m[k]
		case int:
			a, ok := cur.([]interface{})
			if !ok || k >= len(a) {
				t.Fatalf("jget: expected array with index %d, got %T", k, cur)
			}
			cur = a[k]
		}
	}
	return cur
}

func jstr(t *testing.T, v interface{}, path ...interface{}) string {
	t.Helper()
	s, _ := jget(t, v, path...).(string)
	return s
}

func jint(t *testing.T, v interface{}, path ...interface{}) int {
	t.Helper()
	f, ok := jget(t, v, path...).(float64)
	if !ok {
		t.Fatalf("jint: %v is not a number", path)
	}
	return int(f)
}

func jlen(t *testing.T, v interface{}, path ...interface{}) int {
	t.Helper()
	a, _ := jget(t, v, path...).([]interface{})
	return len(a)
}

// writeFixture writes a canonical fixture as the HTTP response body.
func writeFixture(t *testing.T, w http.ResponseWriter, status int, name string) {
	t.Helper()
	body := loadFixture(t, name)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(body)
}

// decodeFixture unmarshals a canonical fixture into v.
func decodeFixture(t *testing.T, name string, v interface{}) {
	t.Helper()
	if err := json.Unmarshal(loadFixture(t, name), v); err != nil {
		t.Fatalf("decode fixture %s: %v", name, err)
	}
}

func setupTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := New(
		WithBaseURL(server.URL),
		WithAPIKey("test-key"),
		WithMaxRetries(0),
	)
	return client, server
}

func setupTestClientRetries(t *testing.T, handler http.HandlerFunc, retries int) (*Client, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := New(
		WithBaseURL(server.URL),
		WithAPIKey("test-key"),
		WithMaxRetries(retries),
	)
	return client, server
}

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func writeJSONWithMeta(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Credits-Remaining", "95")
	w.Header().Set("X-Credits-Charged", "5")
	w.Header().Set("X-Ratelimit-Limit", "100")
	w.Header().Set("X-Ratelimit-Remaining", "99")
	w.Header().Set("X-Ratelimit-Reset", "1700000000")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func errBody(code, message string) map[string]interface{} {
	return map[string]interface{}{
		"error": map[string]interface{}{
			"code":    code,
			"message": message,
		},
	}
}

func ptr[T any](v T) *T { return &v }

var fixtureRequestAccessResp = map[string]interface{}{
	"message": "Verification code sent to your email",
}

var fixtureVerifyAccessResp = map[string]interface{}{
	"api_key": "bv_live_abc123def456",
	"key_id":  "key_123",
	"label":   "my-key",
}

var fixtureSearchResp = map[string]interface{}{
	"results": []interface{}{map[string]interface{}{
		"entity_name": "Acme Inc", "jurisdiction": "us-fl", "entity_type": "corporation",
		"status": "active", "jurisdiction_id": "FL12345", "confidence": 0.95,
	}},
	"total": float64(1), "limit": float64(50), "offset": float64(0),
	"jurisdictions_searched": []interface{}{"us-fl"}, "jurisdictions_failed": []interface{}{},
	"credits_charged": float64(2),
}

var fixtureDataExportResp = map[string]interface{}{
	"profile": map[string]interface{}{
		"id": "550e8400-e29b-41d4-a716-446655440000", "email": "test@example.com",
		"email_verified": true, "plan": "free", "credit_balance": float64(100),
		"terms_accepted_at": nil, "terms_version": nil, "created_at": "2026-01-01T00:00:00.000Z",
	},
	"api_keys": []interface{}{}, "credit_transactions": []interface{}{},
	"verification_jobs": []interface{}{
		map[string]interface{}{
			"id": "3f6c2b0e-5d1a-4c1e-9a53-0d7b6c1f2a10", "jurisdiction": "us-fl",
			// The API sends the submitted request as an object, not a string.
			"query":  map[string]interface{}{"entity_name": "Acme Inc", "jurisdiction": "us-fl"},
			"status": "completed", "credits_charged": float64(1),
			"created_at": "2026-01-01T00:00:00.000Z", "completed_at": "2026-01-01T00:00:14.000Z",
		},
	},
	"usage_stats": []interface{}{},
}

var fixtureCreateKeyResp = map[string]interface{}{
	"id": "key_123", "key": "bv_live_newkey", "prefix": "bv_live_new",
	"label": "My Key", "message": "Store this API key securely. It will not be shown again.",
}

var fixturePurchaseResp = map[string]interface{}{
	"session_id": "cs_test_123", "url": "https://checkout.stripe.com/session/cs_test_123",
}

var fixtureCheckerResp = map[string]interface{}{
	"results": []interface{}{map[string]interface{}{
		"entity_name": "Acme Inc", "entity_type": "corporation", "status": "active",
		"jurisdiction": "us-fl", "confidence": 0.9,
	}},
	"query": "Acme", "jurisdiction": "us-fl", "total": float64(1),
}
