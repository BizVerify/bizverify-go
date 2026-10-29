package bizverify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sync"
	"testing"
)

var uuidV4Re = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestVerify(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/verify" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		writeFixture(t, w, 200, "verify-sync-200.json")
	})
	resp, err := client.Verification.Verify(context.Background(), VerifyParams{
		EntityName: "Acme Inc", Jurisdiction: "us-fl",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "completed" {
		t.Errorf("wrong status: %s", resp.Status)
	}
	if !resp.Cached {
		t.Error("expected cached=true")
	}
	if resp.EntityID == nil || *resp.EntityID != "5f0c7b2e-3a41-4d6b-9c1e-2b7d8a9f0e11" {
		t.Errorf("wrong entity_id: %v", resp.EntityID)
	}
	if resp.JobID != nil {
		t.Error("sync response must not carry a job_id")
	}
}

func TestVerifyQuickOnlyReason(t *testing.T) {
	var resp VerifyResponse
	decodeFixture(t, "verify-sync-quick-only-200.json", &resp)
	if resp.FullVerificationAvailable {
		t.Error("expected full_verification_available=false")
	}
	if resp.Reason == nil || resp.Reason.Code != "jurisdiction_quick_only" {
		t.Errorf("wrong reason: %+v", resp.Reason)
	}
}

func TestVerifyAsync(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeFixture(t, w, 202, "verify-async-202.json")
	})
	resp, err := client.Verification.Verify(context.Background(), VerifyParams{
		EntityName: "Acme Inc", Jurisdiction: "us-fl",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "pending" {
		t.Errorf("wrong status: %s", resp.Status)
	}
	if resp.JobID == nil || *resp.JobID != "9b2e4c6a-1d3f-4a5b-8c7d-0e1f2a3b4c5d" {
		t.Error("wrong job_id")
	}
	if resp.VerificationLevel != VerificationLevelDeep {
		t.Errorf("wrong level: %s", resp.VerificationLevel)
	}
}

func TestGetStatus(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/verify/status/job_456" {
			t.Errorf("wrong path: %s", r.URL.Path)
		}
		writeFixture(t, w, 200, "job-status-completed.json")
	})
	resp, err := client.Verification.GetStatus(context.Background(), "job_456")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != JobStatusCompleted {
		t.Errorf("wrong status: %s", resp.Status)
	}
}

func TestJobStatusFixtures(t *testing.T) {
	const entityID = "5f0c7b2e-3a41-4d6b-9c1e-2b7d8a9f0e11"

	t.Run("completed", func(t *testing.T) {
		var j JobStatusResponse
		decodeFixture(t, "job-status-completed.json", &j)
		if j.JobID != "9b2e4c6a-1d3f-4a5b-8c7d-0e1f2a3b4c5d" || j.Jurisdiction != "us-fl" {
			t.Errorf("wrong ids: %+v", j)
		}
		if j.CreatedAt == "" || j.CompletedAt == nil {
			t.Error("expected timestamps")
		}
		if j.EntityID == nil || *j.EntityID != entityID {
			t.Errorf("wrong entity id: %v", j.EntityID)
		}
		var data map[string]interface{}
		if err := json.Unmarshal(j.Data, &data); err != nil {
			t.Fatal(err)
		}
		if data["entity_name"] != "ACME HOLDINGS LLC" || data["entity_type"] != "llc" {
			t.Errorf("wrong data: %v", data)
		}
	})

	t.Run("completed legacy (entityId only)", func(t *testing.T) {
		var j JobStatusResponse
		decodeFixture(t, "job-status-completed-legacy.json", &j)
		if j.Status != JobStatusCompleted {
			t.Errorf("wrong status: %s", j.Status)
		}
		if j.EntityID == nil || *j.EntityID != entityID {
			t.Errorf("entityId alias not normalized: %v", j.EntityID)
		}
		if len(j.Data) == 0 {
			t.Error("expected data")
		}
		if j.JobID != "" || j.CompletedAt != nil {
			t.Error("legacy shape has no job_id/completed_at")
		}
	})

	t.Run("pending", func(t *testing.T) {
		var j JobStatusResponse
		decodeFixture(t, "job-status-pending.json", &j)
		if j.Status != JobStatusRunning || j.CompletedAt != nil || len(j.Data) != 0 {
			t.Errorf("unexpected: %+v", j)
		}
	})

	t.Run("failed", func(t *testing.T) {
		var j JobStatusResponse
		decodeFixture(t, "job-status-failed.json", &j)
		if j.Status != JobStatusFailed || j.Error == nil || *j.Error == "" {
			t.Errorf("unexpected: %+v", j)
		}
		if j.CreditsRefunded == nil || !*j.CreditsRefunded {
			t.Error("expected credits_refunded=true")
		}
	})

	t.Run("failed legacy", func(t *testing.T) {
		var j JobStatusResponse
		decodeFixture(t, "job-status-failed-legacy.json", &j)
		if j.Status != JobStatusFailed || j.Error == nil || j.CreditsRefunded != nil {
			t.Errorf("unexpected: %+v", j)
		}
	})
}

func TestVerifyUsesAPIKey(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "test-key" {
			t.Error("expected API key header")
		}
		writeFixture(t, w, 200, "verify-sync-200.json")
	})
	client.Verification.Verify(context.Background(), VerifyParams{
		EntityName: "Acme", Jurisdiction: "us-fl",
	})
}

func TestVerifySendsGeneratedIdempotencyKey(t *testing.T) {
	var keys []string
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		writeFixture(t, w, 200, "verify-sync-200.json")
	})
	for i := 0; i < 2; i++ {
		if _, err := client.Verification.Verify(context.Background(), VerifyParams{EntityName: "Acme", Jurisdiction: "us-fl"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range keys {
		if !uuidV4Re.MatchString(k) {
			t.Errorf("expected UUID v4 idempotency key, got %q", k)
		}
	}
	if keys[0] == keys[1] {
		t.Error("separate Verify calls must get distinct generated keys")
	}
}

func TestVerifyIdempotencyKeyNotInBody(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body)
		if _, ok := body["IdempotencyKey"]; ok {
			t.Error("idempotency key leaked into body")
		}
		if r.Header.Get("Idempotency-Key") != "caller-key-1" {
			t.Errorf("caller key not honored: %q", r.Header.Get("Idempotency-Key"))
		}
		writeFixture(t, w, 200, "verify-sync-200.json")
	})
	_, err := client.Verification.Verify(context.Background(), VerifyParams{
		EntityName: "Acme", Jurisdiction: "us-fl", IdempotencyKey: "caller-key-1",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRetryReusesIdempotencyKey(t *testing.T) {
	var mu sync.Mutex
	var keys []string
	client, _ := setupTestClientRetries(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		n := len(keys)
		mu.Unlock()
		if n == 1 {
			writeJSON(w, 500, errBody("INTERNAL_ERROR", "boom"))
			return
		}
		writeFixture(t, w, 200, "verify-sync-200.json")
	}, 1)
	resp, err := client.Verification.Verify(context.Background(), VerifyParams{EntityName: "Acme", Jurisdiction: "us-fl"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "completed" {
		t.Errorf("wrong status: %s", resp.Status)
	}
	if len(keys) != 2 || keys[0] == "" || keys[0] != keys[1] {
		t.Errorf("retry must reuse the same key, got %v", keys)
	}
}

func TestVerifyRetriesIdempotencyConflict(t *testing.T) {
	var mu sync.Mutex
	var keys []string
	client, _ := setupTestClientRetries(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		n := len(keys)
		mu.Unlock()
		if n == 1 {
			writeFixture(t, w, 409, "error-idempotency-conflict.json")
			return
		}
		writeFixture(t, w, 200, "verify-sync-200.json")
	}, 1)
	if _, err := client.Verification.Verify(context.Background(), VerifyParams{EntityName: "Acme", Jurisdiction: "us-fl"}); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] != keys[1] {
		t.Errorf("expected one retry with the same key, got %v", keys)
	}
}

func TestVerifyIdempotencyConflictTypedError(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeFixture(t, w, 409, "error-idempotency-conflict.json")
	})
	_, err := client.Verification.Verify(context.Background(), VerifyParams{EntityName: "Acme", Jurisdiction: "us-fl"})
	var ice *IdempotencyConflictError
	if !errors.As(err, &ice) {
		t.Fatalf("expected IdempotencyConflictError, got %T: %v", err, err)
	}
	if !IsIdempotencyConflict(err) {
		t.Error("IsIdempotencyConflict should be true")
	}
	var ce *ConflictError
	if !errors.As(err, &ce) {
		t.Error("IdempotencyConflictError should also match *ConflictError")
	}
	if ice.Suggestion == "" {
		t.Error("expected suggestion")
	}
}

func TestNonVerifyRequestDoesNotRetry409(t *testing.T) {
	calls := 0
	client, _ := setupTestClientRetries(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Idempotency-Key") != "" {
			t.Error("non-verify requests must not send Idempotency-Key")
		}
		writeFixture(t, w, 409, "error-idempotency-conflict.json")
	}, 2)
	client.Account.Get(context.Background())
	if calls != 1 {
		t.Errorf("expected 1 call, got %d", calls)
	}
}

func TestNewUUIDv4(t *testing.T) {
	a, err := newUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newUUIDv4()
	if !uuidV4Re.MatchString(a) || a == b {
		t.Errorf("bad uuids %q %q", a, b)
	}
}
