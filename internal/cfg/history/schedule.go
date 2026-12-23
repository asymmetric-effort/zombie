package history

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ScheduleType classifies schedule records.
type ScheduleType int

const (
	// ScheduleGrant is a schedule grant record.
	ScheduleGrant ScheduleType = iota

	// ScheduleStart is a schedule start record.
	ScheduleStart

	// ScheduleRetry is a schedule retry record.
	ScheduleRetry

	// ScheduleResult is a schedule result record.
	ScheduleResult
)

// ScheduleRecord represents a schedule record. Schedule records are exempt
// from all change locks.
type ScheduleRecord struct {
	// Type is the kind of schedule record.
	Type ScheduleType

	// FunctionID identifies the function.
	FunctionID [16]byte

	// Timestamp is when the record was created.
	Timestamp time.Time

	// Data holds additional record-specific data.
	Data []byte
}

// ScheduleStore stores schedule records on disk. These records are exempt
// from all change locks.
type ScheduleStore struct {
	mu      sync.Mutex
	path    []byte
	records []ScheduleRecord
}

// NewScheduleStore creates a schedule store at the given directory path.
// Existing records are loaded from disk.
func NewScheduleStore(path []byte) (*ScheduleStore, error) {
	s := &ScheduleStore{
		path: copyBytes(path),
	}
	if err := os.MkdirAll(string(path), 0o700); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// Append adds a schedule record and persists it to disk.
func (s *ScheduleStore) Append(r ScheduleRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.records = append(s.records, r)
	return s.persist()
}

// All returns all schedule records.
func (s *ScheduleStore) All() []ScheduleRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]ScheduleRecord, len(s.records))
	for i, r := range s.records {
		out[i] = r
		out[i].Data = copyBytes(r.Data)
	}
	return out
}

// Len returns the number of schedule records.
func (s *ScheduleStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.records)
}

// persist writes all records to disk. Caller must hold s.mu.
func (s *ScheduleStore) persist() error {
	var buf []byte
	for _, r := range s.records {
		buf = append(buf, encodeScheduleRecord(r)...)
	}
	return os.WriteFile(filepath.Join(string(s.path), "schedule.dat"), buf, 0o600)
}

// load reads records from disk. Caller must hold s.mu.
func (s *ScheduleStore) load() error {
	data, err := os.ReadFile(filepath.Join(string(s.path), "schedule.dat"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for len(data) > 0 {
		r, rest, parseErr := decodeScheduleRecord(data)
		if parseErr != nil {
			return parseErr
		}
		s.records = append(s.records, r)
		data = rest
	}
	return nil
}

// encodeScheduleRecord encodes a schedule record.
// Format: [1-byte type][16-byte functionID][8-byte timestamp][4-byte data len][data].
func encodeScheduleRecord(r ScheduleRecord) []byte {
	buf := make([]byte, 1+16+8+4+len(r.Data))
	buf[0] = byte(r.Type)
	copy(buf[1:17], r.FunctionID[:])
	binary.BigEndian.PutUint64(buf[17:25], uint64(r.Timestamp.UnixNano()))
	binary.BigEndian.PutUint32(buf[25:29], uint32(len(r.Data)))
	copy(buf[29:], r.Data)
	return buf
}

// decodeScheduleRecord decodes one schedule record from data.
func decodeScheduleRecord(data []byte) (ScheduleRecord, []byte, error) {
	if len(data) < 29 {
		return ScheduleRecord{}, nil, os.ErrInvalid
	}

	var r ScheduleRecord
	r.Type = ScheduleType(data[0])
	copy(r.FunctionID[:], data[1:17])
	r.Timestamp = time.Unix(0, int64(binary.BigEndian.Uint64(data[17:25])))
	dataLen := binary.BigEndian.Uint32(data[25:29])

	if uint32(len(data)-29) < dataLen {
		return ScheduleRecord{}, nil, os.ErrInvalid
	}
	r.Data = copyBytes(data[29 : 29+dataLen])
	return r, data[29+dataLen:], nil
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
