package bizverify

import (
	"context"
	"crypto/rand"
	"fmt"
)

// VerificationService handles business entity verification.
type VerificationService struct {
	client *httpClient
}

// Verify initiates a business entity verification.
//
// Every call carries an Idempotency-Key header: params.IdempotencyKey when set,
// otherwise a UUID v4 generated once for this call. Automatic retries (5xx,
// network errors, 409 IDEMPOTENCY_CONFLICT) reuse the same key, so a retried
// verify is never charged twice. Pass your own key to make retries across
// separate calls (or processes) idempotent too; the API replays the stored
// response for the same key for 24 hours.
func (s *VerificationService) Verify(ctx context.Context, params VerifyParams) (*VerifyResponse, error) {
	key := params.IdempotencyKey
	if key == "" {
		var err error
		key, err = newUUIDv4()
		if err != nil {
			return nil, fmt.Errorf("bizverify: failed to generate idempotency key: %w", err)
		}
	}
	var resp VerifyResponse
	err := s.client.request(ctx, requestOptions{
		method:         "POST",
		path:           "/v1/verify",
		body:           params,
		auth:           authAPIKey,
		idempotencyKey: key,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// VerifyAndWait verifies a business and returns the final result.
//
// A synchronous verify response (status "completed") is returned immediately.
// An async response (202 with a job_id) is polled via GetStatus until the job
// completes, fails (*JobFailedError) or the poll timeout elapses (*TimeoutError).
// Either way the caller gets a *VerificationResult carrying Data, EntityID and
// VerificationLevel.
func (s *VerificationService) VerifyAndWait(ctx context.Context, params VerifyParams, opts *PollOptions) (*VerificationResult, error) {
	resp, err := s.Verify(ctx, params)
	if err != nil {
		return nil, err
	}
	return pollUntilComplete(ctx, s.client, resp, opts)
}

// GetStatus retrieves the status of a verification job.
func (s *VerificationService) GetStatus(ctx context.Context, jobID string) (*JobStatusResponse, error) {
	var resp JobStatusResponse
	err := s.client.request(ctx, requestOptions{
		method: "GET",
		path:   "/v1/verify/status/" + jobID,
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// newUUIDv4 returns a random RFC 4122 version 4 UUID.
func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
