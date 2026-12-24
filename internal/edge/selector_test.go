package edge

import (
	"errors"
	"testing"
	"time"
)

type mockHubClient struct {
	hosts     map[string][][]byte
	aliveMap  map[string]bool
	failAvail bool
}

func newMockHubClient() *mockHubClient {
	return &mockHubClient{hosts: make(map[string][][]byte), aliveMap: make(map[string]bool)}
}

func (m *mockHubClient) AvailableHosts(funcID []byte) ([][]byte, error) {
	if m.failAvail {
		return nil, errors.New("fail")
	}
	return m.hosts[string(funcID)], nil
}

func (m *mockHubClient) IsHostAlive(hostID []byte) (bool, error) {
	return m.aliveMap[string(hostID)], nil
}

func (m *mockHubClient) addHost(funcID, hostID []byte, alive bool) {
	m.hosts[string(funcID)] = append(m.hosts[string(funcID)], hostID)
	m.aliveMap[string(hostID)] = alive
}

type mockCfgWriter struct {
	rows  []FastMapRow
	certs []StoredCert
}

func (m *mockCfgWriter) WriteFastMapRow(row FastMapRow) error                    { m.rows = append(m.rows, row); return nil }
func (m *mockCfgWriter) StoreCertificate(cert StoredCert) error                  { m.certs = append(m.certs, cert); return nil }
func (m *mockCfgWriter) AcquireClaim(string, string, time.Duration) (bool, error) { return true, nil }
func (m *mockCfgWriter) ReleaseClaim(string, string) error                       { return nil }

func TestSelector_SelectFromHub(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	w := &mockCfgWriter{}
	s := NewSelector(SelectorConfig{HubClient: hub, CfgWriter: w})
	got, err := s.Select([16]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	if !bytesEqual(got, []byte("h1")) {
		t.Errorf("got %q", got)
	}
	if len(w.rows) == 0 {
		t.Error("no fast map row")
	}
}

func TestSelector_Cached(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	s := NewSelector(SelectorConfig{HubClient: hub})
	_, _ = s.Select([16]byte{1})
	hub.hosts = make(map[string][][]byte)
	got, err := s.Select([16]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	if !bytesEqual(got, []byte("h1")) {
		t.Errorf("got %q", got)
	}
}

func TestSelector_NoHost(t *testing.T) {
	s := NewSelector(SelectorConfig{HubClient: newMockHubClient()})
	_, err := s.Select([16]byte{1})
	if !errors.Is(err, ErrNoHost) {
		t.Errorf("got %v", err)
	}
}

func TestSelector_NoHub(t *testing.T) {
	s := NewSelector(SelectorConfig{})
	_, err := s.Select([16]byte{1})
	if !errors.Is(err, ErrNoHost) {
		t.Errorf("got %v", err)
	}
}

func TestSelector_Exclude(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h2"), true)
	s := NewSelector(SelectorConfig{HubClient: hub})
	_, _ = s.Select([16]byte{1})
	got, _ := s.SelectExcluding([16]byte{1}, []byte("h1"))
	if bytesEqual(got, []byte("h1")) {
		t.Error("got excluded host")
	}
}

func TestSelector_Invalidate(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	s := NewSelector(SelectorConfig{HubClient: hub})
	_, _ = s.Select([16]byte{1})
	s.Invalidate([16]byte{1})
	if s.CacheSize() != 0 {
		t.Error("not invalidated")
	}
}

func TestSelector_Expired(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	now := time.Now()
	s := NewSelector(SelectorConfig{HubClient: hub, RefreshInterval: time.Second})
	s.now = func() time.Time { return now }
	_, _ = s.Select([16]byte{1})
	now = now.Add(5 * time.Second)
	got, err := s.Select([16]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	if !bytesEqual(got, []byte("h1")) {
		t.Errorf("got %q", got)
	}
}

func TestSelector_DeadFiltered(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("dead"), false)
	s := NewSelector(SelectorConfig{HubClient: hub})
	_, err := s.Select([16]byte{1})
	if !errors.Is(err, ErrNoHost) {
		t.Errorf("got %v", err)
	}
}

func TestBytesEqual(t *testing.T) {
	if !bytesEqual([]byte("a"), []byte("a")) {
		t.Error("equal mismatch")
	}
	if bytesEqual([]byte("a"), []byte("b")) {
		t.Error("diff match")
	}
	if !bytesEqual(nil, nil) {
		t.Error("nil mismatch")
	}
}
