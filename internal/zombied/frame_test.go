package zombied

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// TestWriteReadFrame verifies round-trip frame serialization.
func TestWriteReadFrame(t *testing.T) {
	msgID := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	f := &Frame{
		MessageID: msgID,
		Sequence:  42,
		Flags:     flagFinal,
		Payload:   []byte("hello world"),
	}

	var buf bytes.Buffer
	if err := WriteFrame(&buf, f); err != nil {
		t.Fatalf("WriteFrame() = %v", err)
	}

	got, err := ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame() = %v", err)
	}

	if got.MessageID != msgID {
		t.Errorf("MessageID = %v, want %v", got.MessageID, msgID)
	}
	if got.Sequence != 42 {
		t.Errorf("Sequence = %d, want 42", got.Sequence)
	}
	if got.Flags != flagFinal {
		t.Errorf("Flags = %d, want %d", got.Flags, flagFinal)
	}
	if !bytes.Equal(got.Payload, []byte("hello world")) {
		t.Errorf("Payload = %q, want %q", got.Payload, "hello world")
	}
}

// TestWriteFrameTooLarge verifies that oversized payloads are rejected.
func TestWriteFrameTooLarge(t *testing.T) {
	f := &Frame{
		Payload: make([]byte, maxFramePayload+1),
	}
	var buf bytes.Buffer
	err := WriteFrame(&buf, f)
	if !errors.Is(err, ErrFrameTooLarge) {
		t.Errorf("WriteFrame() = %v, want ErrFrameTooLarge", err)
	}
}

// TestReadFrameEmpty verifies ReadFrame on an empty reader.
func TestReadFrameEmpty(t *testing.T) {
	var buf bytes.Buffer
	_, err := ReadFrame(&buf)
	if err == nil {
		t.Error("ReadFrame() on empty reader should return error")
	}
}

// TestFrameIsFinal verifies the IsFinal method.
func TestFrameIsFinal(t *testing.T) {
	f := &Frame{Flags: flagFinal}
	if !f.IsFinal() {
		t.Error("IsFinal() = false, want true")
	}

	f2 := &Frame{Flags: 0}
	if f2.IsFinal() {
		t.Error("IsFinal() = true, want false")
	}
}

// TestWriteReadEmptyPayload verifies frames with no payload.
func TestWriteReadEmptyPayload(t *testing.T) {
	f := &Frame{
		MessageID: [16]byte{1},
		Sequence:  0,
		Flags:     flagFinal,
	}
	var buf bytes.Buffer
	if err := WriteFrame(&buf, f); err != nil {
		t.Fatalf("WriteFrame() = %v", err)
	}
	got, err := ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame() = %v", err)
	}
	if len(got.Payload) != 0 {
		t.Errorf("Payload length = %d, want 0", len(got.Payload))
	}
}

// TestChunkMessageSmall verifies chunking of a message smaller than one frame.
func TestChunkMessageSmall(t *testing.T) {
	msgID := [16]byte{1}
	data := []byte("small message")
	frames := ChunkMessage(msgID, data)

	if len(frames) != 1 {
		t.Fatalf("ChunkMessage() produced %d frames, want 1", len(frames))
	}
	if !frames[0].IsFinal() {
		t.Error("single frame should be final")
	}
	if !bytes.Equal(frames[0].Payload, data) {
		t.Errorf("Payload = %q, want %q", frames[0].Payload, data)
	}
}

// TestChunkMessageEmpty verifies chunking of an empty message.
func TestChunkMessageEmpty(t *testing.T) {
	msgID := [16]byte{2}
	frames := ChunkMessage(msgID, nil)

	if len(frames) != 1 {
		t.Fatalf("ChunkMessage(nil) produced %d frames, want 1", len(frames))
	}
	if !frames[0].IsFinal() {
		t.Error("empty frame should be final")
	}
}

// TestChunkMessageLarge verifies chunking of a message larger than one frame.
func TestChunkMessageLarge(t *testing.T) {
	msgID := [16]byte{3}
	data := make([]byte, maxFramePayload*2+100)
	for i := range data {
		data[i] = byte(i % 256)
	}
	frames := ChunkMessage(msgID, data)

	if len(frames) != 3 {
		t.Fatalf("ChunkMessage() produced %d frames, want 3", len(frames))
	}

	// First two should not be final.
	if frames[0].IsFinal() {
		t.Error("frame 0 should not be final")
	}
	if frames[1].IsFinal() {
		t.Error("frame 1 should not be final")
	}
	// Last should be final.
	if !frames[2].IsFinal() {
		t.Error("frame 2 should be final")
	}

	// Verify sequence numbers.
	for i, f := range frames {
		if f.Sequence != uint32(i) {
			t.Errorf("frame %d Sequence = %d, want %d", i, f.Sequence, i)
		}
	}

	// Reassemble and verify.
	var reassembled []byte
	for _, f := range frames {
		reassembled = append(reassembled, f.Payload...)
	}
	if !bytes.Equal(reassembled, data) {
		t.Error("reassembled data does not match original")
	}
}

// TestMappingTableRegisterRemove verifies basic mapping table operations.
func TestMappingTableRegisterRemove(t *testing.T) {
	mt := NewMappingTable()
	id := [16]byte{1, 2, 3}
	var buf bytes.Buffer

	mt.Register(id, &buf)
	if mt.Count() != 1 {
		t.Errorf("Count() = %d, want 1", mt.Count())
	}

	w, ok := mt.Remove(id)
	if !ok {
		t.Error("Remove() returned false")
	}
	if w != &buf {
		t.Error("Remove() returned wrong writer")
	}
	if mt.Count() != 0 {
		t.Errorf("Count() = %d after remove, want 0", mt.Count())
	}
}

// TestMappingTableRemoveNotFound verifies removing a non-existent ID.
func TestMappingTableRemoveNotFound(t *testing.T) {
	mt := NewMappingTable()
	_, ok := mt.Remove([16]byte{99})
	if ok {
		t.Error("Remove() should return false for non-existent ID")
	}
}

// TestMappingTableLookup verifies Lookup without removing.
func TestMappingTableLookup(t *testing.T) {
	mt := NewMappingTable()
	id := [16]byte{4, 5, 6}
	var buf bytes.Buffer

	mt.Register(id, &buf)
	w, ok := mt.Lookup(id)
	if !ok || w != &buf {
		t.Error("Lookup() failed")
	}
	// Should still be there.
	if mt.Count() != 1 {
		t.Errorf("Count() = %d after Lookup, want 1", mt.Count())
	}
}

// TestMappingTableLookupNotFound verifies Lookup of a non-existent ID.
func TestMappingTableLookupNotFound(t *testing.T) {
	mt := NewMappingTable()
	_, ok := mt.Lookup([16]byte{99})
	if ok {
		t.Error("Lookup() should return false for non-existent ID")
	}
}

// TestMappingTableResponseFrames verifies adding and retrieving response frames.
func TestMappingTableResponseFrames(t *testing.T) {
	mt := NewMappingTable()
	id := [16]byte{7, 8, 9}
	mt.Register(id, io.Discard)

	f1 := &Frame{MessageID: id, Sequence: 0, Payload: []byte("chunk1")}
	f2 := &Frame{MessageID: id, Sequence: 1, Payload: []byte("chunk2"), Flags: flagFinal}

	if err := mt.AddResponseFrame(f1); err != nil {
		t.Fatalf("AddResponseFrame(f1) = %v", err)
	}
	if err := mt.AddResponseFrame(f2); err != nil {
		t.Fatalf("AddResponseFrame(f2) = %v", err)
	}

	frames, err := mt.ResponseFrames(id)
	if err != nil {
		t.Fatalf("ResponseFrames() = %v", err)
	}
	if len(frames) != 2 {
		t.Fatalf("ResponseFrames() returned %d frames, want 2", len(frames))
	}
}

// TestMappingTableResponseFramesNotFound verifies error for non-existent message.
func TestMappingTableResponseFramesNotFound(t *testing.T) {
	mt := NewMappingTable()
	_, err := mt.ResponseFrames([16]byte{99})
	if !errors.Is(err, ErrMessageNotFound) {
		t.Errorf("ResponseFrames() = %v, want ErrMessageNotFound", err)
	}
}

// TestAddResponseFrameNotFound verifies adding a frame for non-existent message.
func TestAddResponseFrameNotFound(t *testing.T) {
	mt := NewMappingTable()
	f := &Frame{MessageID: [16]byte{99}}
	err := mt.AddResponseFrame(f)
	if !errors.Is(err, ErrMessageNotFound) {
		t.Errorf("AddResponseFrame() = %v, want ErrMessageNotFound", err)
	}
}

// TestGenerateMessageID verifies that message IDs are unique.
func TestGenerateMessageID(t *testing.T) {
	id1, err := GenerateMessageID()
	if err != nil {
		t.Fatalf("GenerateMessageID() = %v", err)
	}
	id2, err := GenerateMessageID()
	if err != nil {
		t.Fatalf("GenerateMessageID() = %v", err)
	}
	if id1 == id2 {
		t.Error("two generated message IDs should not be equal")
	}
}

// TestMultipleFrameRoundTrip verifies writing and reading multiple frames.
func TestMultipleFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	msgID := [16]byte{10}

	for i := uint32(0); i < 5; i++ {
		f := &Frame{
			MessageID: msgID,
			Sequence:  i,
			Payload:   []byte{byte(i)},
		}
		if i == 4 {
			f.Flags = flagFinal
		}
		if err := WriteFrame(&buf, f); err != nil {
			t.Fatalf("WriteFrame(%d) = %v", i, err)
		}
	}

	for i := uint32(0); i < 5; i++ {
		f, err := ReadFrame(&buf)
		if err != nil {
			t.Fatalf("ReadFrame(%d) = %v", i, err)
		}
		if f.Sequence != i {
			t.Errorf("frame %d Sequence = %d", i, f.Sequence)
		}
		if i == 4 && !f.IsFinal() {
			t.Error("last frame should be final")
		}
	}
}
