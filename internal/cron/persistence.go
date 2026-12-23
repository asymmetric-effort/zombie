package cron

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// PersistenceErrors returned by persistence operations.
var (
	// ErrCorruptData is returned when persisted data cannot be decoded.
	ErrCorruptData = errors.New("cron: corrupt persistence data")
)

// GrantRecord is a serializable grant record that survives restarts.
type GrantRecord struct {
	// FunctionID identifies the function.
	FunctionID [16]byte

	// ScheduledTime is the UTC time of the scheduled invocation.
	ScheduledTime time.Time

	// HolderID is the host that holds the claim.
	HolderID [16]byte

	// GranterID is the host that granted the claim.
	GranterID [16]byte

	// GrantedAt is when the grant was issued.
	GrantedAt time.Time

	// ExpiresAt is when the grant expires.
	ExpiresAt time.Time

	// State is the claim state at time of persistence.
	State ClaimState
}

// InvocationRecord is a serializable invocation record that survives restarts.
type InvocationRecord struct {
	// FunctionID identifies the function.
	FunctionID [16]byte

	// ScheduledTime is the UTC time of the scheduled invocation.
	ScheduledTime time.Time

	// HolderID is the host that ran the invocation.
	HolderID [16]byte

	// State is the invocation state (started, complete, failed).
	State ClaimState

	// RetryNumber is the retry number (0 for original).
	RetryNumber uint32

	// ExitCode is the function exit code (for complete/failed).
	ExitCode int32

	// RecordedAt is when this record was created.
	RecordedAt time.Time
}

// PersistenceStore stores grants and invocation records on disk.
// These records are exempt from change locks.
type PersistenceStore struct {
	mu          sync.Mutex
	path        []byte
	grants      []GrantRecord
	invocations []InvocationRecord
}

// NewPersistenceStore creates a persistence store at the given directory.
// Existing records are loaded from disk.
func NewPersistenceStore(path []byte) (*PersistenceStore, error) {
	ps := &PersistenceStore{
		path: copyBytes(path),
	}
	if err := os.MkdirAll(string(path), 0o700); err != nil {
		return nil, err
	}
	if err := ps.loadGrants(); err != nil {
		return nil, err
	}
	if err := ps.loadInvocations(); err != nil {
		return nil, err
	}
	return ps, nil
}

// AppendGrant persists a grant record to disk.
func (ps *PersistenceStore) AppendGrant(r GrantRecord) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	ps.grants = append(ps.grants, r)
	return ps.persistGrants()
}

// AppendInvocation persists an invocation record to disk.
func (ps *PersistenceStore) AppendInvocation(r InvocationRecord) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	ps.invocations = append(ps.invocations, r)
	return ps.persistInvocations()
}

// AllGrants returns all persisted grant records.
func (ps *PersistenceStore) AllGrants() []GrantRecord {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	out := make([]GrantRecord, len(ps.grants))
	copy(out, ps.grants)
	return out
}

// AllInvocations returns all persisted invocation records.
func (ps *PersistenceStore) AllInvocations() []InvocationRecord {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	out := make([]InvocationRecord, len(ps.invocations))
	copy(out, ps.invocations)
	return out
}

// GrantCount returns the number of persisted grant records.
func (ps *PersistenceStore) GrantCount() int {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return len(ps.grants)
}

// InvocationCount returns the number of persisted invocation records.
func (ps *PersistenceStore) InvocationCount() int {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return len(ps.invocations)
}

// persistGrants writes all grant records to disk. Caller must hold mu.
func (ps *PersistenceStore) persistGrants() error {
	var buf []byte
	for _, r := range ps.grants {
		buf = append(buf, encodeGrantRecord(r)...)
	}
	return os.WriteFile(filepath.Join(string(ps.path), "grants.dat"), buf, 0o600)
}

// persistInvocations writes all invocation records to disk. Caller must hold mu.
func (ps *PersistenceStore) persistInvocations() error {
	var buf []byte
	for _, r := range ps.invocations {
		buf = append(buf, encodeInvocationRecord(r)...)
	}
	return os.WriteFile(filepath.Join(string(ps.path), "invocations.dat"), buf, 0o600)
}

// loadGrants reads grant records from disk. Caller must hold mu.
func (ps *PersistenceStore) loadGrants() error {
	data, err := os.ReadFile(filepath.Join(string(ps.path), "grants.dat"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for len(data) > 0 {
		r, rest, parseErr := decodeGrantRecord(data)
		if parseErr != nil {
			return parseErr
		}
		ps.grants = append(ps.grants, r)
		data = rest
	}
	return nil
}

// loadInvocations reads invocation records from disk. Caller must hold mu.
func (ps *PersistenceStore) loadInvocations() error {
	data, err := os.ReadFile(filepath.Join(string(ps.path), "invocations.dat"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for len(data) > 0 {
		r, rest, parseErr := decodeInvocationRecord(data)
		if parseErr != nil {
			return parseErr
		}
		ps.invocations = append(ps.invocations, r)
		data = rest
	}
	return nil
}

// Grant record format:
// [16-byte functionID][8-byte scheduledTime][16-byte holderID][16-byte granterID]
// [8-byte grantedAt][8-byte expiresAt][1-byte state]
// Total: 73 bytes.
const grantRecordSize = 73

// encodeGrantRecord encodes a grant record to bytes.
func encodeGrantRecord(r GrantRecord) []byte {
	buf := make([]byte, grantRecordSize)
	copy(buf[0:16], r.FunctionID[:])
	binary.BigEndian.PutUint64(buf[16:24], uint64(r.ScheduledTime.UnixNano()))
	copy(buf[24:40], r.HolderID[:])
	copy(buf[40:56], r.GranterID[:])
	binary.BigEndian.PutUint64(buf[56:64], uint64(r.GrantedAt.UnixNano()))
	binary.BigEndian.PutUint64(buf[64:72], uint64(r.ExpiresAt.UnixNano()))
	buf[72] = byte(r.State)
	return buf
}

// decodeGrantRecord decodes a grant record from bytes.
func decodeGrantRecord(data []byte) (GrantRecord, []byte, error) {
	if len(data) < grantRecordSize {
		return GrantRecord{}, nil, ErrCorruptData
	}

	var r GrantRecord
	copy(r.FunctionID[:], data[0:16])
	r.ScheduledTime = time.Unix(0, int64(binary.BigEndian.Uint64(data[16:24])))
	copy(r.HolderID[:], data[24:40])
	copy(r.GranterID[:], data[40:56])
	r.GrantedAt = time.Unix(0, int64(binary.BigEndian.Uint64(data[56:64])))
	r.ExpiresAt = time.Unix(0, int64(binary.BigEndian.Uint64(data[64:72])))
	r.State = ClaimState(data[72])
	return r, data[grantRecordSize:], nil
}

// Invocation record format:
// [16-byte functionID][8-byte scheduledTime][16-byte holderID][1-byte state]
// [4-byte retryNumber][4-byte exitCode][8-byte recordedAt]
// Total: 57 bytes.
const invocationRecordSize = 57

// encodeInvocationRecord encodes an invocation record to bytes.
func encodeInvocationRecord(r InvocationRecord) []byte {
	buf := make([]byte, invocationRecordSize)
	copy(buf[0:16], r.FunctionID[:])
	binary.BigEndian.PutUint64(buf[16:24], uint64(r.ScheduledTime.UnixNano()))
	copy(buf[24:40], r.HolderID[:])
	buf[40] = byte(r.State)
	binary.BigEndian.PutUint32(buf[41:45], r.RetryNumber)
	binary.BigEndian.PutUint32(buf[45:49], uint32(r.ExitCode))
	binary.BigEndian.PutUint64(buf[49:57], uint64(r.RecordedAt.UnixNano()))
	return buf
}

// decodeInvocationRecord decodes an invocation record from bytes.
func decodeInvocationRecord(data []byte) (InvocationRecord, []byte, error) {
	if len(data) < invocationRecordSize {
		return InvocationRecord{}, nil, ErrCorruptData
	}

	var r InvocationRecord
	copy(r.FunctionID[:], data[0:16])
	r.ScheduledTime = time.Unix(0, int64(binary.BigEndian.Uint64(data[16:24])))
	copy(r.HolderID[:], data[24:40])
	r.State = ClaimState(data[40])
	r.RetryNumber = binary.BigEndian.Uint32(data[41:45])
	r.ExitCode = int32(binary.BigEndian.Uint32(data[45:49]))
	r.RecordedAt = time.Unix(0, int64(binary.BigEndian.Uint64(data[49:57])))
	return r, data[invocationRecordSize:], nil
}

// copyBytes returns a copy of the given byte slice.
func copyBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp
}
