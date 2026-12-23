package bizverify

import (
	"context"
	"fmt"
	"time"
)

const (
	defaultPollInterval = 2 * time.Second
	maxPollInterval     = 10 * time.Second
	defaultPollTimeout  = 60 * time.Second
)

// resultFromSync builds a VerificationResult from a synchronous verify response.
func resultFromSync(resp *VerifyResponse) *VerificationResult {
	return &VerificationResult{
		Status:                    "completed",
		Data:                      resp.Data,
		EntityID:                  resp.EntityID,
		VerificationLevel:         resp.VerificationLevel,
		FullVerificationAvailable: resp.FullVerificationAvailable,
		Reason:                    resp.Reason,
		Cached:                    resp.Cached,
		CreditsCharged:            resp.CreditsCharged,
	}
}

func pollUntilComplete(ctx context.Context, c *httpClient, resp *VerifyResponse, opts *PollOptions) (*VerificationResult, error) {
	pollInterval := defaultPollInterval
	timeout := defaultPollTimeout
	var onStatusChange func(JobStatusResponse)

	if opts != nil {
		if opts.PollInterval > 0 {
			pollInterval = opts.PollInterval
		}
		if opts.Timeout > 0 {
			timeout = opts.Timeout
		}
		onStatusChange = opts.OnStatusChange
	}

	// A synchronous result needs no polling.
	if resp.Status == "completed" {
		return resultFromSync(resp), nil
	}

	if resp.JobID == nil || *resp.JobID == "" {
		return nil, &APIError{
			Message: fmt.Sprintf("verify response has status %q but no job_id; cannot poll", resp.Status),
			Code:    ErrCodeUnexpectedResponse,
		}
	}
	jobID := *resp.JobID

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	timeoutErr := func() error {
		return &TimeoutError{APIError: &APIError{
			Message: fmt.Sprintf("Polling timed out after %s for job %s", timeout, jobID),
			Code:    "TIMEOUT",
		}}
	}

	interval := pollInterval
	var lastStatus string

	for {
		var status JobStatusResponse
		err := c.request(ctx, requestOptions{
			method: "GET",
			path:   "/v1/verify/status/" + jobID,
			auth:   authAPIKey,
		}, &status)
		if err != nil {
			if ctx.Err() != nil {
				return nil, timeoutErr()
			}
			return nil, err
		}

		if onStatusChange != nil && status.Status != lastStatus {
			lastStatus = status.Status
			onStatusChange(status)
		}

		switch status.Status {
		case "completed":
			return &VerificationResult{
				Status:                    "completed",
				Data:                      status.Data,
				EntityID:                  status.EntityID,
				VerificationLevel:         resp.VerificationLevel,
				FullVerificationAvailable: resp.FullVerificationAvailable,
				Reason:                    resp.Reason,
				JobID:                     &jobID,
				Cached:                    false,
				CreditsCharged:            resp.CreditsCharged,
			}, nil
		case "failed":
			errMsg := "Verification job failed"
			if status.Error != nil && *status.Error != "" {
				errMsg = *status.Error
			}
			code := ErrCodeJobFailed
			if status.ErrorCode != nil && *status.ErrorCode != "" {
				code = *status.ErrorCode
			}
			return nil, &JobFailedError{
				APIError:        &APIError{Message: errMsg, Code: code, Details: status},
				JobID:           jobID,
				CreditsRefunded: status.CreditsRefunded,
			}
		}

		select {
		case <-time.After(interval):
		case <-ctx.Done():
			return nil, timeoutErr()
		}

		newInterval := time.Duration(float64(interval) * 1.5)
		if newInterval > maxPollInterval {
			newInterval = maxPollInterval
		}
		interval = newInterval
	}
}
