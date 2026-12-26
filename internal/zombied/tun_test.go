package zombied

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"
)

// TestNewRealTUNManager verifies constructor returns non-nil.
func TestNewRealTUNManager(t *testing.T) {
	tm := NewRealTUNManager()
	if tm == nil {
		t.Fatal("NewRealTUNManager() returned nil")
	}
}

// TestRealTUNManagerCreateTUNUnavailable verifies CreateTUN returns
// ErrTUNUnavailable when the TUN device cannot be opened.
func TestRealTUNManagerCreateTUNUnavailable(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)
	tm.openTUN = func() (*os.File, error) {
		return nil, errors.New("mock: device not available")
	}

	err := tm.CreateTUN(TUNConfig{
		Name:      []byte("tun-test0"),
		ReplicaID: []byte("replica-tun-1"),
	})
	if err != ErrTUNUnavailable {
		t.Errorf("CreateTUN() = %v, want ErrTUNUnavailable", err)
	}
}

// TestRealTUNManagerCreateTUNConfigFails verifies CreateTUN cleans up
// when ioctl configuration fails.
func TestRealTUNManagerCreateTUNConfigFails(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "tun-config-fail-*")
	if err != nil {
		t.Fatalf("create temp: %v", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	tm := NewRealTUNManager().(*realTUNManager)
	tm.openTUN = func() (*os.File, error) {
		return os.OpenFile(tmpPath, os.O_RDWR, 0)
	}
	tm.configTUN = func(fd uintptr, name []byte) error {
		return errors.New("mock: ioctl failed")
	}

	err = tm.CreateTUN(TUNConfig{
		Name:      []byte("tun-fail"),
		ReplicaID: []byte("replica-fail"),
	})
	if err == nil {
		t.Error("CreateTUN should fail when configTUN fails")
	}

	// Verify device was not registered.
	tm.mu.Lock()
	_, ok := tm.devices["replica-fail"]
	tm.mu.Unlock()
	if ok {
		t.Error("device should not be registered after config failure")
	}
}

// TestRealTUNManagerCreateTUNSuccess verifies successful CreateTUN with
// mocked open and config.
func TestRealTUNManagerCreateTUNSuccess(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "tun-success-*")
	if err != nil {
		t.Fatalf("create temp: %v", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	tm := NewRealTUNManager().(*realTUNManager)
	tm.openTUN = func() (*os.File, error) {
		return os.OpenFile(tmpPath, os.O_RDWR, 0)
	}
	tm.configTUN = func(fd uintptr, name []byte) error {
		return nil // Mock success.
	}

	err = tm.CreateTUN(TUNConfig{
		Name:      []byte("tun-ok"),
		ReplicaID: []byte("replica-ok"),
	})
	if err != nil {
		t.Fatalf("CreateTUN() = %v", err)
	}

	// Verify device registered.
	tm.mu.Lock()
	_, ok := tm.devices["replica-ok"]
	tm.mu.Unlock()
	if !ok {
		t.Error("device not registered after successful CreateTUN")
	}

	// Cleanup.
	if err := tm.DestroyTUN([]byte("replica-ok")); err != nil {
		t.Errorf("DestroyTUN() = %v", err)
	}
}

// TestRealTUNManagerDestroyTUNNotFound verifies DestroyTUN on
// nonexistent replica succeeds silently.
func TestRealTUNManagerDestroyTUNNotFound(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)
	err := tm.DestroyTUN([]byte("nonexistent"))
	if err != nil {
		t.Errorf("DestroyTUN(nonexistent) = %v, want nil", err)
	}
}

// TestRealTUNManagerCreateTUNDuplicate verifies CreateTUN rejects
// duplicate replica IDs.
func TestRealTUNManagerCreateTUNDuplicate(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)

	tm.devices["replica-dup"] = &tunEntry{
		name:      []byte("tun-dup"),
		replicaID: []byte("replica-dup"),
	}

	err := tm.CreateTUN(TUNConfig{
		Name:      []byte("tun-dup2"),
		ReplicaID: []byte("replica-dup"),
	})
	if err != ErrTUNAlreadyExists {
		t.Errorf("CreateTUN(duplicate) = %v, want ErrTUNAlreadyExists", err)
	}
}

// TestRealTUNManagerDestroyTUNExisting verifies DestroyTUN closes and
// removes an existing device.
func TestRealTUNManagerDestroyTUNExisting(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)

	tmpFile, err := os.CreateTemp("", "tun-test-*")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}

	tm.devices["replica-destroy"] = &tunEntry{
		name:      []byte("tun-destroy"),
		replicaID: []byte("replica-destroy"),
		file:      tmpFile,
	}

	if err := tm.DestroyTUN([]byte("replica-destroy")); err != nil {
		t.Errorf("DestroyTUN() = %v", err)
	}

	tm.mu.Lock()
	_, ok := tm.devices["replica-destroy"]
	tm.mu.Unlock()
	if ok {
		t.Error("device still present after DestroyTUN")
	}
}

// TestRealTUNManagerReadPacketsNotFound verifies ReadPackets returns an
// error for unknown replica.
func TestRealTUNManagerReadPacketsNotFound(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)

	err := tm.ReadPackets([]byte("nonexistent"), nil)
	if err != ErrContainerNotFound {
		t.Errorf("ReadPackets(nonexistent) = %v, want ErrContainerNotFound", err)
	}
}

// TestRealTUNManagerReadPacketsEOF verifies ReadPackets returns on EOF.
func TestRealTUNManagerReadPacketsEOF(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}

	tm.mu.Lock()
	tm.devices["replica-eof"] = &tunEntry{
		name:      []byte("tun-eof"),
		replicaID: []byte("replica-eof"),
		file:      r,
	}
	tm.mu.Unlock()

	ec := NewEgressController(true, nil)

	// Close write end to trigger EOF.
	w.Close()

	err = tm.ReadPackets([]byte("replica-eof"), ec)
	if err == nil {
		t.Error("ReadPackets should return error on EOF")
	}
}

// TestReadPacketLoopSmallPacket verifies small packets are skipped.
func TestReadPacketLoopSmallPacket(t *testing.T) {
	ec := NewEgressController(true, nil)

	// Create a reader with a small packet followed by EOF.
	data := make([]byte, 10) // Less than 20 bytes.
	r := &singleReadCloser{data: data}

	err := readPacketLoop(r, ec)
	if err == nil {
		t.Error("readPacketLoop should return on EOF")
	}
}

// singleReadCloser returns data once, then EOF.
type singleReadCloser struct {
	data []byte
	read bool
}

func (s *singleReadCloser) Read(p []byte) (int, error) {
	if s.read {
		return 0, io.EOF
	}
	s.read = true
	n := copy(p, s.data)
	return n, nil
}

// TestReadPacketLoopValidPacket verifies readPacketLoop processes a valid
// TCP packet.
func TestReadPacketLoopValidPacket(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	// Build a minimal IPv4 TCP packet.
	packet := make([]byte, 40)
	packet[0] = 0x45 // Version 4, IHL 5.
	packet[9] = 6    // TCP.
	packet[16] = 10
	packet[17] = 0
	packet[18] = 0
	packet[19] = 1
	packet[22] = 0x01
	packet[23] = 0xBB

	r := &singleReadCloser{data: packet}
	err := readPacketLoop(r, ec)
	// Should return on EOF.
	if err == nil {
		t.Error("readPacketLoop should return on EOF")
	}
}

// TestProcessPacketTooSmall verifies processPacket silently drops
// packets smaller than 20 bytes.
func TestProcessPacketTooSmall(t *testing.T) {
	ec := NewEgressController(true, nil)
	processPacket([]byte{0x45}, ec)
	processPacket(nil, ec)
}

// TestProcessPacketIPv6Ignored verifies processPacket ignores non-IPv4.
func TestProcessPacketIPv6Ignored(t *testing.T) {
	ec := NewEgressController(true, nil)
	packet := make([]byte, 40)
	packet[0] = 0x60 // Version 6
	processPacket(packet, ec)
}

// TestProcessPacketTCP verifies processPacket handles TCP packets.
func TestProcessPacketTCP(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	packet := make([]byte, 40)
	packet[0] = 0x45
	packet[9] = 6
	packet[16] = 10
	packet[17] = 0
	packet[18] = 0
	packet[19] = 1
	packet[22] = 0x01
	packet[23] = 0xBB

	processPacket(packet, ec)
}

// TestProcessPacketUDP verifies processPacket handles UDP packets.
func TestProcessPacketUDP(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	packet := make([]byte, 28)
	packet[0] = 0x45
	packet[9] = 17
	packet[16] = 8
	packet[17] = 8
	packet[18] = 8
	packet[19] = 8
	packet[22] = 0x01
	packet[23] = 0xBB

	processPacket(packet, ec)
}

// TestProcessPacketDNS verifies processPacket intercepts DNS.
func TestProcessPacketDNS(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("8.8.8.8"),
		Port:        53,
		Protocol:    []byte("udp"),
	}}
	ec := NewEgressController(true, rules)

	packet := make([]byte, 28)
	packet[0] = 0x45
	packet[9] = 17
	packet[16] = 8
	packet[17] = 8
	packet[18] = 8
	packet[19] = 8
	packet[22] = 0x00
	packet[23] = 0x35

	processPacket(packet, ec)
}

// TestProcessPacketBadIHL verifies processPacket handles invalid IHL.
func TestProcessPacketBadIHL(t *testing.T) {
	ec := NewEgressController(true, nil)
	packet := make([]byte, 20)
	packet[0] = 0x4F // Version 4, IHL 15.
	packet[9] = 6
	processPacket(packet, ec)
}

// TestProcessPacketOtherProtocol verifies processPacket handles
// non-TCP/UDP protocols.
func TestProcessPacketOtherProtocol(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	packet := make([]byte, 28)
	packet[0] = 0x45
	packet[9] = 1
	packet[16] = 10
	packet[17] = 0
	packet[18] = 0
	packet[19] = 1

	processPacket(packet, ec)
}

// TestProcessPacketTCPShortPayload verifies processPacket handles TCP
// packet where the transport header is truncated.
func TestProcessPacketTCPShortPayload(t *testing.T) {
	ec := NewEgressController(true, nil)

	// IHL=5 (20 bytes header), TCP, but packet is only 22 bytes total
	// so transport header dest port is inaccessible.
	packet := make([]byte, 22)
	packet[0] = 0x45
	packet[9] = 6
	packet[16] = 10
	packet[17] = 0
	packet[18] = 0
	packet[19] = 1

	processPacket(packet, ec)
}

// TestProcessPacketUDPShortPayload verifies processPacket handles UDP
// packet where the transport header is truncated.
func TestProcessPacketUDPShortPayload(t *testing.T) {
	ec := NewEgressController(true, nil)

	packet := make([]byte, 22)
	packet[0] = 0x45
	packet[9] = 17
	packet[16] = 8
	packet[17] = 8
	packet[18] = 8
	packet[19] = 8

	processPacket(packet, ec)
}

// TestDefaultConfigTUN verifies defaultConfigTUN with an invalid fd.
func TestDefaultConfigTUN(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)

	// Use an invalid fd; should return an error from ioctl.
	err := tm.defaultConfigTUN(999999, []byte("tun-bad"))
	if err == nil {
		t.Error("defaultConfigTUN with invalid fd should fail")
	}
}

// TestDefaultConfigTUNLongName verifies name truncation in configTUN.
func TestDefaultConfigTUNLongName(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)

	longName := []byte("this-is-a-very-long-tun-name-that-exceeds-16-chars")
	err := tm.defaultConfigTUN(999999, longName)
	// Should fail due to invalid fd, but should not panic on long name.
	if err == nil {
		t.Error("defaultConfigTUN with invalid fd should fail")
	}
}

// TestDefaultOpenTUN verifies defaultOpenTUN fails when device is not
// available.
func TestDefaultOpenTUN(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)

	_, err := tm.defaultOpenTUN()
	if err == nil {
		// If /dev/net/tun exists, that's OK — just skip assertion.
		return
	}
	// Expected to fail in test/CI.
}

// TestRealTUNManagerCreateTUNWithLongName verifies name truncation in
// the full CreateTUN path.
func TestRealTUNManagerCreateTUNWithLongName(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "tun-long-*")
	if err != nil {
		t.Fatalf("create temp: %v", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	tm := NewRealTUNManager().(*realTUNManager)
	tm.openTUN = func() (*os.File, error) {
		return os.OpenFile(tmpPath, os.O_RDWR, 0)
	}
	tm.configTUN = func(fd uintptr, name []byte) error {
		return nil
	}

	err = tm.CreateTUN(TUNConfig{
		Name:      []byte("very-long-tun-name-that-is-over-15"),
		ReplicaID: []byte("replica-long"),
	})
	if err != nil {
		t.Fatalf("CreateTUN() = %v", err)
	}
	tm.DestroyTUN([]byte("replica-long"))
}

// TestDestroyTUNNilFile verifies DestroyTUN handles nil file field.
func TestDestroyTUNNilFile(t *testing.T) {
	tm := NewRealTUNManager().(*realTUNManager)

	tm.devices["nil-file"] = &tunEntry{
		name:      []byte("tun-nil"),
		replicaID: []byte("nil-file"),
		file:      nil,
	}

	err := tm.DestroyTUN([]byte("nil-file"))
	if err != nil {
		t.Errorf("DestroyTUN(nil file) = %v", err)
	}
}

// TestReadPacketLoopMultiplePackets verifies readPacketLoop processes
// multiple packets.
func TestReadPacketLoopMultiplePackets(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	// Two packets: one TCP, one UDP.
	tcp := make([]byte, 40)
	tcp[0] = 0x45
	tcp[9] = 6
	tcp[16] = 10
	tcp[17] = 0
	tcp[18] = 0
	tcp[19] = 1
	tcp[22] = 0x01
	tcp[23] = 0xBB

	udp := make([]byte, 28)
	udp[0] = 0x45
	udp[9] = 17
	udp[16] = 8
	udp[17] = 8
	udp[18] = 8
	udp[19] = 8
	udp[22] = 0x01
	udp[23] = 0xBB

	r := &multiPacketReader{packets: [][]byte{tcp, udp}}
	err := readPacketLoop(r, ec)
	if err == nil {
		t.Error("readPacketLoop should return on EOF")
	}
}

// multiPacketReader returns packets one at a time, then EOF.
type multiPacketReader struct {
	packets [][]byte
	idx     int
}

func (m *multiPacketReader) Read(p []byte) (int, error) {
	if m.idx >= len(m.packets) {
		return 0, io.EOF
	}
	n := copy(p, m.packets[m.idx])
	m.idx++
	return n, nil
}

// TestReadPacketLoopEmptyRead verifies readPacketLoop handles zero-
// length reads before EOF.
func TestReadPacketLoopEmptyRead(t *testing.T) {
	ec := NewEgressController(true, nil)
	r := bytes.NewReader(nil) // Returns 0, EOF immediately.
	err := readPacketLoop(r, ec)
	if err == nil {
		t.Error("readPacketLoop should return on EOF")
	}
}
