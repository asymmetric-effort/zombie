package edge

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrAllRetriesExhausted indicates all retry attempts failed.
	ErrAllRetriesExhausted = errors.New("edge: all retries exhausted")
	// ErrPartialResponse indicates a partial response was sent.
	ErrPartialResponse = errors.New("edge: partial response, cannot retry")
)

// FailureType classifies why a request failed.
type FailureType int

const (
	// FailureContainerCrash indicates the container crashed.
	FailureContainerCrash FailureType = iota
	// FailureHostDown indicates the host is unreachable.
	FailureHostDown
	// FailurePartial indicates a partial response was already sent.
	FailurePartial
)

// RetryOutcome is the result of a single forward attempt.
type RetryOutcome struct {
	Response *Response
	Err      error
	FailType FailureType
	HostID   []byte
}

// Retrier implements the edge retry state machine.
type Retrier struct {
	now func() time.Time
}

// NewRetrier creates a Retrier.
func NewRetrier() *Retrier { return &Retrier{now: time.Now} }

// DoWithRetry forwards a request with retry logic.
func (rt *Retrier) DoWithRetry(ctx context.Context, req *Request, cfg *FunctionConfig, selector *Selector, forwarder HostForwarder) (*Response, error) {
	maxRetries := cfg.MaxRetries
	retryDelay := cfg.RetryDelay
	maxTime := cfg.MaxRetryTime
	startTime := rt.now()
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if maxTime > 0 && rt.now().Sub(startTime) >= maxTime {
			return nil, ErrAllRetriesExhausted
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		hostID, selectErr := selector.Select(req.FunctionID)
		if selectErr != nil {
			if attempt < maxRetries {
				rt.waitRetryDelay(ctx, retryDelay)
				continue
			}
			return nil, ErrAllRetriesExhausted
		}
		resp, fwdErr := forwarder.Forward(hostID, req)
		if fwdErr == nil && resp != nil {
			if resp.Partial {
				return nil, ErrPartialResponse
			}
			return resp, nil
		}
		failType := classifyFailure(fwdErr)
		if failType == FailurePartial {
			return nil, ErrPartialResponse
		}
		if attempt < maxRetries {
			rt.waitRetryDelay(ctx, retryDelay)
			continue
		}
		return nil, ErrAllRetriesExhausted
	}
	return nil, ErrAllRetriesExhausted
}

func (rt *Retrier) waitRetryDelay(ctx context.Context, delay time.Duration) {
	if delay <= 0 {
		return
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func classifyFailure(err error) FailureType {
	if err == nil {
		return FailureContainerCrash
	}
	if errors.Is(err, ErrPartialResponse) {
		return FailurePartial
	}
	errMsg := err.Error()
	for _, kw := range []string{"connection refused", "connection reset", "no such host", "host unreachable", "network unreachable", "i/o timeout", "EOF"} {
		if containsString(errMsg, kw) {
			return FailureHostDown
		}
	}
	return FailureContainerCrash
}

func containsString(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
