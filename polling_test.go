package bizverify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

const fixtureJobID = "9b2e4c6a-1d3f-4a5b-8c7d-0e1f2a3b4c5d"

func asyncVerifyResp(t *testing.T) *VerifyResponse {
	t.Helper()
	var r VerifyResponse
	decodeFixture(t, "verify-async-202.json", &r)
	return &r
}

func TestPollSyncCompletedReturnsImmediately(t *testing.T) {
	var calls int64
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
		t.Errorf("no HTTP call expected for a sync result, got %s", r.URL.Path)
	})
	var resp VerifyResponse
	decodeFixture(t, "verify-sync-200.json", &resp)
	result, err := pollUntilComplete(context.Background(), client.client, &resp, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "completed" || result.JobID != nil || !result.Cached || result.CreditsCharged != 1 {
		t.Errorf("unexpected result: %+v", result)
	}
	if result.EntityID == nil || *result.EntityID != "5f0c7b2e-3a41-4d6b-9c1e-2b7d8a9f0e11" {
		t.Errorf("wrong entity id: %v", result.EntityID)
	}
	if result.VerificationLevel != VerificationLevelQuick {
		t.Errorf("wrong level: %s", result.VerificationLevel)
	}
	var data map[string]interface{}
	json.Unmarshal(result.Data, &data)
	if data["exists"] != true {
		t.Errorf("wrong data: %s", result.Data)
	}
	if atomic.LoadInt64(&calls) != 0 {
		t.Error("expected no calls")
	}
}

func TestPollSyncQuickOnlyCarriesReason(t *testing.T) {
	client := New()
	var resp VerifyResponse
	decodeFixture(t, "verify-sync-quick-only-200.json", &resp)
	result, err := pollUntilComplete(context.Background(), client.client, &resp, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Reason == nil || result.FullVerificationAvailable {
		t.Errorf("reason not propagated: %+v", result)
	}
}

func TestPollPendingToCompleted(t *testing.T) {
	var count int64
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/verify/status/"+fixtureJobID {
			t.Errorf("wrong path %s", r.URL.Path)
		}
		n := atomic.AddInt64(&count, 1)
		if n < 2 {
			writeFixture(t, w, 200, "job-status-pending.json")
			return
		}
		writeFixture(t, w, 200, "job-status-completed.json")
	})
	var seen []string
	result, err := pollUntilComplete(context.Background(), client.client, asyncVerifyResp(t), &PollOptions{
		PollInterval: time.Millisecond, Timeout: 5 * time.Second,
		OnStatusChange: func(s JobStatusResponse) { seen = append(seen, s.Status) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "completed" || result.JobID == nil || *result.JobID != fixtureJobID {
		t.Errorf("unexpected result: %+v", result)
	}
	if result.VerificationLevel != VerificationLevelDeep || result.CreditsCharged != 15 || result.Cached {
		t.Errorf("verify-response fields not carried: %+v", result)
	}
	if result.EntityID == nil || *result.EntityID != "5f0c7b2e-3a41-4d6b-9c1e-2b7d8a9f0e11" {
		t.Errorf("wrong entity id: %v", result.EntityID)
	}
	var data map[string]interface{}
	json.Unmarshal(result.Data, &data)
	if data["jurisdiction_id"] != "L15000038211" {
		t.Errorf("deep data missing: %s", result.Data)
	}
	if len(seen) != 2 || seen[0] != "running" || seen[1] != "completed" {
		t.Errorf("unexpected status changes: %v", seen)
	}
}

func TestPollCompletedLegacyShape(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeFixture(t, w, 200, "job-status-completed-legacy.json")
	})
	result, err := pollUntilComplete(context.Background(), client.client, asyncVerifyResp(t), &PollOptions{
		PollInterval: time.Millisecond, Timeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.EntityID == nil || *result.EntityID != "5f0c7b2e-3a41-4d6b-9c1e-2b7d8a9f0e11" {
		t.Errorf("entityId alias not used: %v", result.EntityID)
	}
	if len(result.Data) == 0 {
		t.Error("expected data")
	}
}

func TestPollPendingToFailed(t *testing.T) {
	var count int64
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt64(&count, 1)
		if n < 2 {
			writeFixture(t, w, 200, "job-status-pending.json")
			return
		}
		writeFixture(t, w, 200, "job-status-failed.json")
	})
	_, err := pollUntilComplete(context.Background(), client.client, asyncVerifyResp(t), &PollOptions{
		PollInterval: time.Millisecond, Timeout: 5 * time.Second,
	})
	var jfe *JobFailedError
	if !errors.As(err, &jfe) {
		t.Fatalf("expected JobFailedError, got %T: %v", err, err)
	}
	if jfe.JobID != fixtureJobID {
		t.Errorf("wrong job ID: %s", jfe.JobID)
	}
	if jfe.CreditsRefunded == nil || !*jfe.CreditsRefunded {
		t.Error("expected CreditsRefunded=true")
	}
	if jfe.Message == "" || jfe.Code != "JOB_FAILED" {
		t.Errorf("unexpected error: %+v", jfe.APIError)
	}
}

func TestPollFailedLegacyShape(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeFixture(t, w, 200, "job-status-failed-legacy.json")
	})
	_, err := pollUntilComplete(context.Background(), client.client, asyncVerifyResp(t), &PollOptions{
		PollInterval: time.Millisecond, Timeout: time.Second,
	})
	var jfe *JobFailedError
	if !errors.As(err, &jfe) {
		t.Fatalf("expected JobFailedError, got %T", err)
	}
	if jfe.CreditsRefunded != nil {
		t.Error("legacy failure has no credits_refunded")
	}
}

func TestPollTimeout(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeFixture(t, w, 200, "job-status-pending.json")
	})
	_, err := pollUntilComplete(context.Background(), client.client, asyncVerifyResp(t), &PollOptions{
		PollInterval: time.Millisecond, Timeout: 50 * time.Millisecond,
	})
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("expected TimeoutError, got %T: %v", err, err)
	}
}

func TestPollPendingWithoutJobID(t *testing.T) {
	client := New()
	resp := &VerifyResponse{Status: "pending"}
	_, err := pollUntilComplete(context.Background(), client.client, resp, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != ErrCodeUnexpectedResponse {
		t.Fatalf("expected UNEXPECTED_RESPONSE APIError, got %T: %v", err, err)
	}
}

func TestVerifyAndWaitSync(t *testing.T) {
	var calls int64
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
		if r.URL.Path != "/v1/verify" {
			t.Errorf("unexpected call %s", r.URL.Path)
		}
		writeFixture(t, w, 200, "verify-sync-200.json")
	})
	result, err := client.Verification.VerifyAndWait(context.Background(), VerifyParams{EntityName: "Acme", Jurisdiction: "us-fl"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "completed" || result.EntityID == nil {
		t.Errorf("unexpected: %+v", result)
	}
	if calls != 1 {
		t.Errorf("expected exactly 1 call, got %d", calls)
	}
}

func TestVerifyAndWaitAsync(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/verify" {
			writeFixture(t, w, 202, "verify-async-202.json")
			return
		}
		writeFixture(t, w, 200, "job-status-completed.json")
	})
	result, err := client.Verification.VerifyAndWait(context.Background(), VerifyParams{EntityName: "Acme", Jurisdiction: "us-fl"},
		&PollOptions{PollInterval: time.Millisecond, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if result.JobID == nil || result.EntityID == nil || result.VerificationLevel != VerificationLevelDeep {
		t.Errorf("unexpected: %+v", result)
	}
}
