package edge

import (
	"context"
	"errors"
	"testing"
	"time"
)

type mockForwarder struct {
	responses []*Response
	errs      []error
	callIndex int
	calls     int
}

func (m *mockForwarder) Forward(_ []byte, _ *Request) (*Response, error) {
	idx := m.callIndex
	m.callIndex++
	m.calls++
	if idx < len(m.errs) && m.errs[idx] != nil {
		return nil, m.errs[idx]
	}
	if idx < len(m.responses) {
		return m.responses[idx], nil
	}
	return &Response{StatusCode: 200}, nil
}

func (m *mockForwarder) ForwardStream([]byte, []byte) (StreamConn, error) {
	return nil, errors.New("not implemented")
}

func TestRetrier_Success(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &mockForwarder{responses: []*Response{{StatusCode: 200}}}
	resp, err := NewRetrier().DoWithRetry(context.Background(), &Request{FunctionID: [16]byte{1}}, &FunctionConfig{FunctionID: [16]byte{1}, MaxRetries: 3, RetryDelay: time.Millisecond}, sel, fwd)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Errorf("got %d", resp.StatusCode)
	}
}

func TestRetrier_CrashRetry(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &mockForwarder{errs: []error{errors.New("crash"), nil}, responses: []*Response{nil, {StatusCode: 200}}}
	resp, err := NewRetrier().DoWithRetry(context.Background(), &Request{FunctionID: [16]byte{1}}, &FunctionConfig{FunctionID: [16]byte{1}, MaxRetries: 3, RetryDelay: time.Millisecond}, sel, fwd)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Errorf("got %d", resp.StatusCode)
	}
	if fwd.calls != 2 {
		t.Errorf("expected 2 calls, got %d", fwd.calls)
	}
}

func TestRetrier_Exhausted(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &mockForwarder{errs: []error{errors.New("1"), errors.New("2"), errors.New("3"), errors.New("4")}}
	_, err := NewRetrier().DoWithRetry(context.Background(), &Request{FunctionID: [16]byte{1}}, &FunctionConfig{FunctionID: [16]byte{1}, MaxRetries: 3, RetryDelay: time.Millisecond}, sel, fwd)
	if !errors.Is(err, ErrAllRetriesExhausted) {
		t.Errorf("got %v", err)
	}
}

func TestRetrier_PartialNoRetry(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &mockForwarder{responses: []*Response{{StatusCode: 200, Partial: true}}}
	_, err := NewRetrier().DoWithRetry(context.Background(), &Request{FunctionID: [16]byte{1}}, &FunctionConfig{FunctionID: [16]byte{1}, MaxRetries: 3, RetryDelay: time.Millisecond}, sel, fwd)
	if !errors.Is(err, ErrPartialResponse) {
		t.Errorf("got %v", err)
	}
	if fwd.calls != 1 {
		t.Errorf("expected 1 call, got %d", fwd.calls)
	}
}

func TestRetrier_ContextCancel(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &mockForwarder{errs: []error{errors.New("crash")}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewRetrier().DoWithRetry(ctx, &Request{FunctionID: [16]byte{1}}, &FunctionConfig{FunctionID: [16]byte{1}, MaxRetries: 10, RetryDelay: time.Second}, sel, fwd)
	if err == nil {
		t.Error("expected error")
	}
}

func TestRetrier_MaxTime(t *testing.T) {
	callCount := 0
	start := time.Now()
	rt := NewRetrier()
	rt.now = func() time.Time {
		callCount++
		if callCount <= 1 {
			return start
		}
		return start.Add(200 * time.Millisecond)
	}
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &mockForwarder{errs: []error{errors.New("1"), errors.New("2"), errors.New("3")}}
	_, err := rt.DoWithRetry(context.Background(), &Request{FunctionID: [16]byte{1}}, &FunctionConfig{FunctionID: [16]byte{1}, MaxRetries: 10, RetryDelay: time.Millisecond, MaxRetryTime: 100 * time.Millisecond}, sel, fwd)
	if !errors.Is(err, ErrAllRetriesExhausted) {
		t.Errorf("got %v", err)
	}
}

func TestClassifyFailure(t *testing.T) {
	if classifyFailure(errors.New("connection refused")) != FailureHostDown {
		t.Error("conn refused")
	}
	if classifyFailure(errors.New("EOF")) != FailureHostDown {
		t.Error("EOF")
	}
	if classifyFailure(errors.New("crash")) != FailureContainerCrash {
		t.Error("crash")
	}
	if classifyFailure(ErrPartialResponse) != FailurePartial {
		t.Error("partial")
	}
}

func TestContainsString(t *testing.T) {
	if !containsString("hello world", "world") {
		t.Error("1")
	}
	if containsString("hello", "world") {
		t.Error("2")
	}
}
