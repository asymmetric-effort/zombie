package edge

import "testing"

func TestRouter_ExactMatch(t *testing.T) {
	r := NewRouter(nil)
	r.Register(&FunctionConfig{LogicalName: "a", FunctionID: [16]byte{1}, Hostnames: []string{"app.example.com"}})
	got, err := r.Route("app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if got.LogicalName != "a" {
		t.Errorf("got %q", got.LogicalName)
	}
}

func TestRouter_CaseInsensitive(t *testing.T) {
	r := NewRouter(nil)
	r.Register(&FunctionConfig{LogicalName: "a", FunctionID: [16]byte{1}, Hostnames: []string{"APP.Example.COM"}})
	if _, err := r.Route("app.example.com"); err != nil {
		t.Fatal(err)
	}
}

func TestRouter_StripPort(t *testing.T) {
	r := NewRouter(nil)
	r.Register(&FunctionConfig{LogicalName: "a", FunctionID: [16]byte{1}, Hostnames: []string{"app.example.com"}})
	if _, err := r.Route("app.example.com:443"); err != nil {
		t.Fatal(err)
	}
}

func TestRouter_Wildcard(t *testing.T) {
	r := NewRouter(nil)
	r.Register(&FunctionConfig{LogicalName: "w", FunctionID: [16]byte{2}, Hostnames: []string{"*.example.com"}})
	got, _ := r.Route("any.example.com")
	if got.LogicalName != "w" {
		t.Errorf("got %q", got.LogicalName)
	}
}

func TestRouter_ExactPriority(t *testing.T) {
	r := NewRouter(nil)
	r.Register(&FunctionConfig{LogicalName: "exact", FunctionID: [16]byte{1}, Hostnames: []string{"api.example.com"}})
	r.Register(&FunctionConfig{LogicalName: "wild", FunctionID: [16]byte{2}, Hostnames: []string{"*.example.com"}})
	got, _ := r.Route("api.example.com")
	if got.LogicalName != "exact" {
		t.Errorf("got %q, want exact", got.LogicalName)
	}
}

func TestRouter_IPFallback(t *testing.T) {
	r := NewRouter(nil)
	r.Register(&FunctionConfig{LogicalName: "ip", FunctionID: [16]byte{3}, Hostnames: []string{"192.168.1.1"}})
	got, _ := r.Route("192.168.1.1")
	if got.LogicalName != "ip" {
		t.Errorf("got %q", got.LogicalName)
	}
}

func TestRouter_NoRoute(t *testing.T) {
	r := NewRouter(nil)
	if _, err := r.Route("unknown"); err != ErrNoRoute {
		t.Errorf("expected ErrNoRoute, got %v", err)
	}
}

func TestRouter_Unregister(t *testing.T) {
	r := NewRouter(nil)
	r.Register(&FunctionConfig{FunctionID: [16]byte{1}, Hostnames: []string{"a.com", "*.b.com", "10.0.0.1"}})
	r.Unregister([16]byte{1})
	if r.RouteCount() != 0 {
		t.Errorf("expected 0, got %d", r.RouteCount())
	}
}

func TestRouter_TrailingDot(t *testing.T) {
	r := NewRouter(nil)
	r.Register(&FunctionConfig{LogicalName: "a", FunctionID: [16]byte{1}, Hostnames: []string{"app.example.com."}})
	if _, err := r.Route("app.example.com"); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeHost(t *testing.T) {
	if normalizeHost("Example.COM.") != "example.com" {
		t.Error("failed")
	}
}
