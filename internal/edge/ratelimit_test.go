package edge

import (
	"testing"
	"time"
)

func TestRateLimiter_Unlimited(t *testing.T) {
	rl := NewRateLimiter()
	rl.Configure([16]byte{1}, &FunctionConfig{FunctionID: [16]byte{1}})
	for i := 0; i < 1000; i++ {
		if !rl.Allow([16]byte{1}) {
			t.Fatalf("rejected %d", i)
		}
	}
}

func TestRateLimiter_Limited(t *testing.T) {
	rl := NewRateLimiter()
	now := time.Now()
	rl.now = func() time.Time { return now }
	rl.Configure([16]byte{1}, &FunctionConfig{FunctionID: [16]byte{1}, RateLimit: 5})
	for i := 0; i < 5; i++ {
		if !rl.Allow([16]byte{1}) {
			t.Fatalf("rejected %d", i)
		}
	}
	if rl.Allow([16]byte{1}) {
		t.Error("6th allowed")
	}
	now = now.Add(time.Second)
	for i := 0; i < 5; i++ {
		if !rl.Allow([16]byte{1}) {
			t.Fatalf("after refill rejected %d", i)
		}
	}
}

func TestRateLimiter_CheckSize(t *testing.T) {
	rl := NewRateLimiter()
	rl.Configure([16]byte{1}, &FunctionConfig{FunctionID: [16]byte{1}, MemoryLimit: 1024, MaxRequestSize: 512})
	if !rl.CheckSize([16]byte{1}, 512) {
		t.Error("at limit rejected")
	}
	if rl.CheckSize([16]byte{1}, 513) {
		t.Error("over limit allowed")
	}
}

func TestRateLimiter_Remove(t *testing.T) {
	rl := NewRateLimiter()
	rl.Configure([16]byte{1}, &FunctionConfig{FunctionID: [16]byte{1}, RateLimit: 1})
	rl.Remove([16]byte{1})
	if rl.BucketCount() != 0 {
		t.Error("not removed")
	}
}

func TestRateLimiter_TokensRemaining(t *testing.T) {
	rl := NewRateLimiter()
	rl.Configure([16]byte{1}, &FunctionConfig{FunctionID: [16]byte{1}, RateLimit: 10})
	if tok := rl.TokensRemaining([16]byte{1}); tok < 9.9 {
		t.Errorf("got %f", tok)
	}
	if rl.TokensRemaining([16]byte{99}) != -1 {
		t.Error("expected -1")
	}
}
