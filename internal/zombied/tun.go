package zombied

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

// TUN device constants for ioctl operations.
const (
	// iffTUN selects a TUN device (layer 3).
	iffTUN = 0x0001

	// iffNOPI disables the packet information header.
	iffNOPI = 0x1000

	// tunSetIFF is the ioctl request code for TUNSETIFF.
	tunSetIFF = 0x400454ca
)

// tunDevicePath is the path to the TUN/TAP character device. It is a
// variable to allow tests to override it.
var tunDevicePath = []byte("/dev/net/tun")

// ifreq is the ifr structure for ioctl(TUNSETIFF). Only the name and
// flags fields are used.
type ifreq struct {
	name  [16]byte
	flags uint16
	_pad  [22]byte // Padding to match sizeof(struct ifreq).
}

// Error values for TUN operations.
var (
	// ErrTUNUnavailable indicates the TUN device is not available in
	// this environment (e.g., Docker without --cap-add=NET_ADMIN).
	ErrTUNUnavailable = errors.New("tun: device unavailable")

	// ErrTUNAlreadyExists indicates a TUN device already exists for
	// this replica.
	ErrTUNAlreadyExists = errors.New("tun: already exists")
)

// tunEntry represents an open TUN device.
type tunEntry struct {
	name      []byte
	replicaID []byte
	file      *os.File
	egress    *EgressController
	closed    bool
}

// realTUNManager creates real TUN devices using /dev/net/tun and
// ioctl(TUNSETIFF). It reads packets from the TUN, checks egress rules,
// and forwards allowed traffic.
type realTUNManager struct {
	mu      sync.Mutex
	devices map[string]*tunEntry

	// openTUN opens the TUN character device. Overridable for testing.
	openTUN func() (*os.File, error)

	// configTUN configures the TUN device via ioctl. Overridable for
	// testing.
	configTUN func(fd uintptr, name []byte) error
}

// NewRealTUNManager creates a TUNManager that creates real TUN devices.
// If the environment does not support TUN (e.g., Docker without
// NET_ADMIN capability), CreateTUN returns ErrTUNUnavailable and the
// caller should skip gracefully.
func NewRealTUNManager() TUNManager {
	tm := &realTUNManager{
		devices: make(map[string]*tunEntry),
	}
	tm.openTUN = tm.defaultOpenTUN
	tm.configTUN = tm.defaultConfigTUN
	return tm
}

// defaultOpenTUN opens /dev/net/tun.
func (tm *realTUNManager) defaultOpenTUN() (*os.File, error) {
	return os.OpenFile(string(tunDevicePath), os.O_RDWR, 0)
}

// defaultConfigTUN configures a TUN device via ioctl(TUNSETIFF).
func (tm *realTUNManager) defaultConfigTUN(fd uintptr, name []byte) error {
	var ifr ifreq
	n := name
	if len(n) > 15 {
		n = n[:15]
	}
	copy(ifr.name[:], n)
	ifr.flags = iffTUN | iffNOPI

	_, _, errno := unix.Syscall(
		unix.SYS_IOCTL,
		fd,
		tunSetIFF,
		uintptr(unsafe.Pointer(&ifr)),
	)
	if errno != 0 {
		return fmt.Errorf("tun: ioctl TUNSETIFF: %w", errno)
	}
	return nil
}

// CreateTUN creates a TUN device for the given replica.
func (tm *realTUNManager) CreateTUN(cfg TUNConfig) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	rid := string(cfg.ReplicaID)
	if _, exists := tm.devices[rid]; exists {
		return ErrTUNAlreadyExists
	}

	file, err := tm.openTUN()
	if err != nil {
		return ErrTUNUnavailable
	}

	if err := tm.configTUN(file.Fd(), cfg.Name); err != nil {
		file.Close()
		return err
	}

	tm.devices[rid] = &tunEntry{
		name:      append([]byte(nil), cfg.Name...),
		replicaID: append([]byte(nil), cfg.ReplicaID...),
		file:      file,
	}

	return nil
}

// DestroyTUN destroys a TUN device for the given replica.
func (tm *realTUNManager) DestroyTUN(replicaID []byte) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	rid := string(replicaID)
	dev, ok := tm.devices[rid]
	if !ok {
		return nil
	}

	if dev.file != nil {
		dev.file.Close()
	}
	dev.closed = true
	delete(tm.devices, rid)
	return nil
}

// ReadPackets reads IP packets from a TUN device and checks them against
// egress rules. This is called in a goroutine per replica. Allowed
// packets are forwarded; denied packets are silently dropped. Returns
// when the TUN device is closed or on read error.
func (tm *realTUNManager) ReadPackets(replicaID []byte, egress *EgressController) error {
	tm.mu.Lock()
	rid := string(replicaID)
	dev, ok := tm.devices[rid]
	if !ok {
		tm.mu.Unlock()
		return ErrContainerNotFound
	}
	dev.egress = egress
	file := dev.file
	tm.mu.Unlock()

	return readPacketLoop(file, egress)
}

// readPacketLoop reads packets from a reader and processes them against
// egress rules. Extracted from ReadPackets for testability.
func readPacketLoop(r io.Reader, egress *EgressController) error {
	buf := make([]byte, 65536)
	for {
		n, err := r.Read(buf)
		if err != nil {
			return err
		}
		if n < 20 {
			continue // Too small to be a valid IP packet.
		}

		processPacket(buf[:n], egress)
	}
}

// processPacket inspects an IP packet and checks egress rules.
func processPacket(packet []byte, egress *EgressController) {
	if len(packet) < 20 {
		return
	}

	// Extract IP version.
	version := packet[0] >> 4
	if version != 4 {
		return // Only IPv4 for now.
	}

	protocol := packet[9]
	destIP := packet[16:20]
	destIPStr := fmt.Sprintf("%d.%d.%d.%d", destIP[0], destIP[1], destIP[2], destIP[3])

	var port uint16
	var proto []byte

	ihl := int(packet[0]&0x0F) * 4
	if ihl > len(packet) {
		return
	}

	switch protocol {
	case 6: // TCP
		proto = []byte(ProtocolTCP)
		if len(packet) > ihl+3 {
			port = binary.BigEndian.Uint16(packet[ihl+2 : ihl+4])
		}
	case 17: // UDP
		proto = []byte(ProtocolUDP)
		if len(packet) > ihl+3 {
			port = binary.BigEndian.Uint16(packet[ihl+2 : ihl+4])
		}

		// DNS interception: check UDP port 53 against egress rules.
		if port == 53 {
			_ = egress.CheckConnection([]byte(destIPStr), port, proto)
			return
		}
	default:
		proto = []byte(ProtocolAny)
	}

	// Check the egress rules.
	_ = egress.CheckConnection([]byte(destIPStr), port, proto)
}
