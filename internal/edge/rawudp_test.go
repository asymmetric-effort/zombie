package edge

import (
	"net"
	"testing"
	"time"
)

func TestUDP_GetOrCreate(t *testing.T) {
	tbl := NewUDPSessionTable(60 * time.Second)
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 12345}
	s1, isNew := tbl.GetOrCreate(addr, [16]byte{1})
	if !isNew || s1 == nil {
		t.Error("expected new")
	}
	s2, isNew := tbl.GetOrCreate(addr, [16]byte{1})
	if isNew || s2 != s1 {
		t.Error("expected existing")
	}
}

func TestUDP_DiffClients(t *testing.T) {
	tbl := NewUDPSessionTable(60 * time.Second)
	tbl.GetOrCreate(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}, [16]byte{1})
	tbl.GetOrCreate(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2}, [16]byte{1})
	if tbl.Count() != 2 {
		t.Errorf("got %d", tbl.Count())
	}
}

func TestUDP_Remove(t *testing.T) {
	tbl := NewUDPSessionTable(60 * time.Second)
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}
	tbl.GetOrCreate(addr, [16]byte{1})
	tbl.Remove(addr.String())
	if tbl.Count() != 0 {
		t.Error("not removed")
	}
}

func TestUDP_ExpireIdle(t *testing.T) {
	tbl := NewUDPSessionTable(time.Millisecond)
	tbl.GetOrCreate(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}, [16]byte{1})
	time.Sleep(5 * time.Millisecond)
	if tbl.ExpireIdle() != 1 {
		t.Error("expected 1 expired")
	}
}

func TestUDP_CloseAll(t *testing.T) {
	tbl := NewUDPSessionTable(60 * time.Second)
	for i := 0; i < 5; i++ {
		tbl.GetOrCreate(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 10000 + i}, [16]byte{byte(i)})
	}
	tbl.CloseAll()
	if tbl.Count() != 0 {
		t.Error("not all closed")
	}
}

func TestUDP_Touch(t *testing.T) {
	s := &udpSession{lastActive: time.Now().Add(-time.Hour)}
	s.touch()
	if time.Since(s.lastActive) > time.Second {
		t.Error("not touched")
	}
}

func TestUDP_IsIdle(t *testing.T) {
	s := &udpSession{lastActive: time.Now().Add(-2 * time.Minute)}
	if !s.isIdle(time.Minute) {
		t.Error("should be idle")
	}
	if s.isIdle(5 * time.Minute) {
		t.Error("should not be idle")
	}
}
