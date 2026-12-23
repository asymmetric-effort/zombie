package zombied

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"sync"
)

// Frame header constants.
const (
	// frameHeaderSize is the size of the frame header: 16 bytes message ID +
	// 4 bytes sequence number + 4 bytes payload length + 1 byte flags.
	frameHeaderSize = 25

	// maxFramePayload is the maximum payload size per frame (64 KiB).
	maxFramePayload = 64 * 1024

	// flagFinal indicates this is the last frame of a message.
	flagFinal byte = 0x01
)

// Error values for frame operations.
var (
	// ErrMessageNotFound indicates the message ID was not in the mapping table.
	ErrMessageNotFound = errors.New("frame: message not found")

	// ErrFrameTooLarge indicates a frame payload exceeds maxFramePayload.
	ErrFrameTooLarge = errors.New("frame: payload too large")

	// ErrInvalidFrame indicates a malformed frame was received.
	ErrInvalidFrame = errors.New("frame: invalid frame")
)

// Frame represents a single data frame on the inbound or outbound socket.
// Large messages are divided into multiple frames (chunking).
type Frame struct {
	// MessageID is the unique identifier for this request/response pair.
	MessageID [16]byte

	// Sequence is the sequence number of this frame within the message.
	Sequence uint32

	// Flags contains frame flags (e.g., flagFinal).
	Flags byte

	// Payload is the frame data.
	Payload []byte
}

// IsFinal reports whether this is the last frame of the message.
func (f *Frame) IsFinal() bool {
	return f.Flags&flagFinal != 0
}

// WriteFrame writes a frame to w in the wire format:
// [16 bytes messageID][4 bytes sequence LE][4 bytes payload length LE][1 byte flags][payload]
func WriteFrame(w io.Writer, f *Frame) error {
	if len(f.Payload) > maxFramePayload {
		return ErrFrameTooLarge
	}

	var hdr [frameHeaderSize]byte
	copy(hdr[:16], f.MessageID[:])
	binary.LittleEndian.PutUint32(hdr[16:20], f.Sequence)
	binary.LittleEndian.PutUint32(hdr[20:24], uint32(len(f.Payload)))
	hdr[24] = f.Flags

	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(f.Payload) > 0 {
		if _, err := w.Write(f.Payload); err != nil {
			return err
		}
	}
	return nil
}

// ReadFrame reads a frame from r.
func ReadFrame(r io.Reader) (*Frame, error) {
	var hdr [frameHeaderSize]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}

	f := &Frame{
		Sequence: binary.LittleEndian.Uint32(hdr[16:20]),
		Flags:    hdr[24],
	}
	copy(f.MessageID[:], hdr[:16])

	payloadLen := binary.LittleEndian.Uint32(hdr[20:24])
	if payloadLen > maxFramePayload {
		return nil, ErrFrameTooLarge
	}

	if payloadLen > 0 {
		f.Payload = make([]byte, payloadLen)
		if _, err := io.ReadFull(r, f.Payload); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// ChunkMessage splits a message into frames of at most maxFramePayload bytes.
func ChunkMessage(messageID [16]byte, data []byte) []*Frame {
	if len(data) == 0 {
		return []*Frame{{
			MessageID: messageID,
			Sequence:  0,
			Flags:     flagFinal,
		}}
	}

	var frames []*Frame
	seq := uint32(0)
	for len(data) > 0 {
		chunk := data
		if len(chunk) > maxFramePayload {
			chunk = data[:maxFramePayload]
		}
		data = data[len(chunk):]

		f := &Frame{
			MessageID: messageID,
			Sequence:  seq,
			Payload:   append([]byte(nil), chunk...),
		}
		if len(data) == 0 {
			f.Flags = flagFinal
		}
		frames = append(frames, f)
		seq++
	}
	return frames
}

// mappingEntry tracks the connection for an in-flight request.
type mappingEntry struct {
	// Writer is the connection to write the response to.
	Writer io.Writer
	// Frames collects received response frames.
	Frames []*Frame
}

// MappingTable maps message IDs to their originating connections so
// responses can be routed back to the correct caller.
type MappingTable struct {
	mu      sync.Mutex
	entries map[[16]byte]*mappingEntry
}

// NewMappingTable creates an empty MappingTable.
func NewMappingTable() *MappingTable {
	return &MappingTable{
		entries: make(map[[16]byte]*mappingEntry),
	}
}

// Register adds a message ID to the mapping table with the given writer.
func (mt *MappingTable) Register(id [16]byte, w io.Writer) {
	mt.mu.Lock()
	defer mt.mu.Unlock()
	mt.entries[id] = &mappingEntry{Writer: w}
}

// Remove removes a message ID from the mapping table and returns the writer.
func (mt *MappingTable) Remove(id [16]byte) (io.Writer, bool) {
	mt.mu.Lock()
	defer mt.mu.Unlock()
	entry, ok := mt.entries[id]
	if !ok {
		return nil, false
	}
	delete(mt.entries, id)
	return entry.Writer, true
}

// Lookup returns the writer for a message ID without removing it.
func (mt *MappingTable) Lookup(id [16]byte) (io.Writer, bool) {
	mt.mu.Lock()
	defer mt.mu.Unlock()
	entry, ok := mt.entries[id]
	if !ok {
		return nil, false
	}
	return entry.Writer, true
}

// Count returns the number of entries in the mapping table.
func (mt *MappingTable) Count() int {
	mt.mu.Lock()
	defer mt.mu.Unlock()
	return len(mt.entries)
}

// AddResponseFrame adds a received response frame to the mapping entry.
func (mt *MappingTable) AddResponseFrame(f *Frame) error {
	mt.mu.Lock()
	defer mt.mu.Unlock()
	entry, ok := mt.entries[f.MessageID]
	if !ok {
		return ErrMessageNotFound
	}
	entry.Frames = append(entry.Frames, f)
	return nil
}

// ResponseFrames returns all collected response frames for a message.
func (mt *MappingTable) ResponseFrames(id [16]byte) ([]*Frame, error) {
	mt.mu.Lock()
	defer mt.mu.Unlock()
	entry, ok := mt.entries[id]
	if !ok {
		return nil, ErrMessageNotFound
	}
	return entry.Frames, nil
}

// GenerateMessageID generates a new random 16-byte message ID using
// crypto/rand.
func GenerateMessageID() ([16]byte, error) {
	var id [16]byte
	_, err := rand.Read(id[:])
	return id, err
}
