package zombied

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"sync"

	framepb "github.com/asymmetric-effort/zombie/proto/frame"
	"google.golang.org/protobuf/proto"
)

// Frame header constants.
const (
	// frameLenSize is the size of the length prefix (4 bytes, big-endian).
	frameLenSize = 4

	// maxFramePayload is the maximum payload size per frame (64 KiB).
	maxFramePayload = 64 * 1024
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

	// ChunkTotal is the total number of chunks in this message.
	ChunkTotal uint32

	// FinalChunk indicates this is the last frame of the message.
	FinalChunk bool

	// Type indicates whether this is a request or response frame.
	Type framepb.FrameType

	// Payload is the frame data.
	Payload []byte
}

// Flags is kept for backward compatibility with tests. Use FinalChunk instead.
var flagFinal byte = 0x01

// IsFinal reports whether this is the last frame of the message.
func (f *Frame) IsFinal() bool {
	return f.FinalChunk
}

// toProto converts the internal Frame to a protobuf Frame.
func (f *Frame) toProto() *framepb.Frame {
	return &framepb.Frame{
		Type:          f.Type,
		MessageId:     f.MessageID[:],
		Data:          f.Payload,
		ChunkSequence: f.Sequence,
		ChunkTotal:    f.ChunkTotal,
		FinalChunk:    f.FinalChunk,
	}
}

// frameFromProto converts a protobuf Frame to the internal Frame.
func frameFromProto(pb *framepb.Frame) *Frame {
	f := &Frame{
		Sequence:   pb.ChunkSequence,
		ChunkTotal: pb.ChunkTotal,
		FinalChunk: pb.FinalChunk,
		Type:       pb.Type,
		Payload:    pb.Data,
	}
	if len(pb.MessageId) >= 16 {
		copy(f.MessageID[:], pb.MessageId[:16])
	} else if len(pb.MessageId) > 0 {
		copy(f.MessageID[:], pb.MessageId)
	}
	return f
}

// WriteFrame writes a frame to w in the wire format used by both zombied
// and the SDK: 4 bytes big-endian length prefix, then protobuf-encoded
// frame.Frame bytes.
func WriteFrame(w io.Writer, f *Frame) error {
	if len(f.Payload) > maxFramePayload {
		return ErrFrameTooLarge
	}

	pb := f.toProto()
	data, err := proto.Marshal(pb)
	if err != nil {
		return err
	}

	lenBuf := make([]byte, frameLenSize)
	binary.BigEndian.PutUint32(lenBuf, uint32(len(data)))

	if _, err := w.Write(lenBuf); err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	return nil
}

// ReadFrame reads a frame from r in the wire format: 4 bytes big-endian
// length prefix, then protobuf-encoded frame.Frame bytes.
func ReadFrame(r io.Reader) (*Frame, error) {
	lenBuf := make([]byte, frameLenSize)
	if _, err := io.ReadFull(r, lenBuf); err != nil {
		return nil, err
	}

	length := binary.BigEndian.Uint32(lenBuf)
	if length > maxFramePayload+1024 { // allow some overhead for protobuf encoding
		return nil, ErrFrameTooLarge
	}

	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}

	var pb framepb.Frame
	if err := proto.Unmarshal(data, &pb); err != nil {
		return nil, ErrInvalidFrame
	}

	return frameFromProto(&pb), nil
}

// ChunkMessage splits a message into frames of at most maxFramePayload bytes.
func ChunkMessage(messageID [16]byte, data []byte) []*Frame {
	if len(data) == 0 {
		return []*Frame{{
			MessageID:  messageID,
			Sequence:   0,
			ChunkTotal: 1,
			FinalChunk: true,
			Type:       framepb.FrameType_FRAME_TYPE_REQUEST,
		}}
	}

	total := uint32((len(data) + maxFramePayload - 1) / maxFramePayload)
	var frames []*Frame
	seq := uint32(0)
	for len(data) > 0 {
		chunk := data
		if len(chunk) > maxFramePayload {
			chunk = data[:maxFramePayload]
		}
		data = data[len(chunk):]

		f := &Frame{
			MessageID:  messageID,
			Sequence:   seq,
			ChunkTotal: total,
			FinalChunk: len(data) == 0,
			Type:       framepb.FrameType_FRAME_TYPE_REQUEST,
			Payload:    append([]byte(nil), chunk...),
		}
		frames = append(frames, f)
		seq++
	}
	return frames
}

// GenerateMessageID creates a new random 16-byte message ID.
func GenerateMessageID() [16]byte {
	var id [16]byte
	_, _ = rand.Read(id[:])
	return id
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

// Register records a connection for a message ID.
func (m *MappingTable) Register(id [16]byte, w io.Writer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[id] = &mappingEntry{Writer: w}
}

// Remove retrieves and removes the connection for a message ID.
func (m *MappingTable) Remove(id [16]byte) (io.Writer, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[id]
	if !ok {
		return nil, false
	}
	delete(m.entries, id)
	return entry.Writer, true
}

// Count returns the number of entries in the mapping table.
func (m *MappingTable) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}

// Lookup retrieves the connection for a message ID without removing it.
func (m *MappingTable) Lookup(id [16]byte) (io.Writer, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[id]
	if !ok {
		return nil, false
	}
	return entry.Writer, true
}
