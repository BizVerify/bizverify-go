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

// legacyEntityID is the entityId in the SDK-only job-status-*-legacy.json files.
const legacyEntityID = "5f0c7b2e-3a41-4d6b-9c1e-2b7d8a9f0e11"

// asyncJobID is the job_id recorded in verify-async-202.json.
func asyncJobID(t *testing.T) string {
	t.Helper()
	return jstr(t, fixtureJSON(t, "verify-async-202.json"), "job_id")
}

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
	want := fixtureJSON(t, "verify-sync-200.json")
	if result.Status != "completed" || result.JobID != nil || result.Cached != jget(t, want, "cached").(bool) ||
		result.CreditsCharged != jint(t, want, "credits_charged") {
		t.Errorf("unexpected result: %+v", result)
	}
	if result.EntityID == nil || *result.EntityID != jstr(t, want, "entity_id") {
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
	jobID := asyncJobID(t)
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/verify/status/"+jobID {
			t.Errorf("wrong path %s", r.URL.Path)
		}
		switch atomic.AddInt64(&count, 1) {
		case 1:
			writeFixture(t, w, 200, "job-status-pending.json")
		case 2:
			writeFixture(t, w, 200, "job-status-running.json")
		default:
			writeFixture(t, w, 200, "job-status-completed.json")
		}
	})
	var seen []string
	result, err := pollUntilComplete(context.Background(), client.client, asyncVerifyResp(t), &PollOptions{
		PollInterval: time.Millisecond, Timeout: 5 * time.Second,
		OnStatusChange: func(s JobStatusResponse) { seen = append(seen, s.Status) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "completed" || result.JobID == nil || *result.JobID != jobID {
		t.Errorf("unexpected result: %+v", result)
	}
	if result.VerificationLevel != VerificationLevelDeep || result.CreditsCharged != 15 || result.Cached {
		t.Errorf("verify-response fields not carried: %+v", result)
	}
	want := fixtureJSON(t, "job-status-completed.json")
	if result.EntityID == nil || *result.EntityID != jstr(t, want, "entity_id") {
		t.Errorf("wrong entity id: %v", result.EntityID)
	}
	data, err := result.DecodeData()
	if err != nil || data == nil {
		t.Fatalf("decode deep data: %v", err)
	}
	if data.JurisdictionID == nil || *data.JurisdictionID != jstr(t, want, "data", "jurisdiction_id") {
		t.Errorf("deep data missing: %s", result.Data)
	}
	if len(seen) != 3 || seen[0] != "pending" || seen[1] != "running" || seen[2] != "completed" {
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
	if result.EntityID == nil || *result.EntityID != legacyEntityID {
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
	if jfe.JobID != asyncJobID(t) {
		t.Errorf("wrong job ID: %s", jfe.JobID)
	}
	if jfe.CreditsRefunded == nil || !*jfe.CreditsRefunded {
		t.Error("expected CreditsRefunded=true")
	}
	if want := jstr(t, fixtureJSON(t, "job-status-failed.json"), "error_code"); jfe.Message == "" || jfe.Code != want {
		t.Errorf("want code %s, got %+v", want, jfe.APIError)
	}
}

func TestJobFailedErrorCarriesTheJobErrorCode(t *testing.T) {
	for _, tc := range []struct {
		sent interface{}
		want string
	}{
		{"ENTITY_NOT_FOUND", ErrCodeEntityNotFound},
		{"RECORD_DETAILS_UNAVAILABLE", ErrCodeRecordDetailsUnavailable},
		{"A_CODE_ADDED_LATER", "A_CODE_ADDED_LATER"},
		{nil, ErrCodeJobFailed},
	} {
		client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, 200, map[string]interface{}{"status": "failed", "error": "m", "error_code": tc.sent})
		})
		_, err := pollUntilComplete(context.Background(), client.client, asyncVerifyResp(t), nil)
		var jfe *JobFailedError
		if !errors.As(err, &jfe) || jfe.Code != tc.want {
			t.Errorf("error_code %v: want %s, got %v", tc.sent, tc.want, err)
		}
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
	if jfe.Code != "JOB_FAILED" {
		t.Errorf("legacy failure has no code: want JOB_FAILED, got %s", jfe.Code)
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
