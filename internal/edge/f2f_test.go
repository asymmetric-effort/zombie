package edge

import (
	"encoding/hex"
	"testing"
)

func TestF2F_RegisterResolve(t *testing.T) {
	f := NewF2FRouter()
	id := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	f.Register("func", id)
	got, err := f.Resolve("func")
	if err != nil {
		t.Fatal(err)
	}
	if got != id {
		t.Error("mismatch")
	}
}

func TestF2F_ResolveName(t *testing.T) {
	f := NewF2FRouter()
	f.Register("func", [16]byte{1})
	name, _ := f.ResolveName([16]byte{1})
	if name != "func" {
		t.Errorf("got %q", name)
	}
}

func TestF2F_NotFound(t *testing.T) {
	f := NewF2FRouter()
	if _, err := f.Resolve("x"); err != ErrFunctionNotFound {
		t.Errorf("got %v", err)
	}
}

func TestF2F_Unregister(t *testing.T) {
	f := NewF2FRouter()
	f.Register("func", [16]byte{1})
	f.Unregister([16]byte{1})
	if _, err := f.Resolve("func"); err != ErrFunctionNotFound {
		t.Error("not unregistered")
	}
}

func TestF2F_Enrich(t *testing.T) {
	f := NewF2FRouter()
	cid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	f.Register("caller", cid)
	req := &Request{MessageID: [16]byte{99}, FunctionID: [16]byte{50}}
	enriched := f.EnrichRequest(req, hex.EncodeToString(cid[:]))
	if enriched.CallerFunctionID == nil || *enriched.CallerFunctionID != cid {
		t.Error("caller not set")
	}
	if f.ActiveCallCount() != 1 {
		t.Error("active call not recorded")
	}
}

func TestF2F_EnrichInvalid(t *testing.T) {
	f := NewF2FRouter()
	req := &Request{MessageID: [16]byte{99}}
	if f.EnrichRequest(req, "bad").CallerFunctionID != nil {
		t.Error("should be nil for bad hex")
	}
	if f.EnrichRequest(req, "0102030405060708").CallerFunctionID != nil {
		t.Error("should be nil for wrong length")
	}
}

func TestF2F_CompleteCall(t *testing.T) {
	f := NewF2FRouter()
	cid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	f.Register("caller", cid)
	req := &Request{MessageID: [16]byte{99}}
	f.EnrichRequest(req, hex.EncodeToString(cid[:]))
	got, ok := f.CompleteCall([16]byte{99})
	if !ok || got != cid {
		t.Error("complete failed")
	}
	if _, ok := f.CompleteCall([16]byte{99}); ok {
		t.Error("should be removed")
	}
}

func TestF2F_Count(t *testing.T) {
	f := NewF2FRouter()
	f.Register("a", [16]byte{1})
	f.Register("b", [16]byte{2})
	if f.FunctionCount() != 2 {
		t.Errorf("got %d", f.FunctionCount())
	}
}
