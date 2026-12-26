package internal

import (
	"testing"
)

func TestCfgWireRequestMarshalUnmarshal(t *testing.T) {
	req := &CfgWireRequest{
		Op:      int32(CfgOpGet),
		Key:     []byte("my.key"),
		Value:   []byte("my.value"),
		Encrypt: true,
	}

	data := req.Marshal()
	got, err := UnmarshalCfgWireRequest(data)
	if err != nil {
		t.Fatalf("UnmarshalCfgWireRequest error: %v", err)
	}
	if got.Op != req.Op {
		t.Errorf("Op: expected %d, got %d", req.Op, got.Op)
	}
	if string(got.Key) != string(req.Key) {
		t.Errorf("Key: expected %q, got %q", req.Key, got.Key)
	}
	if string(got.Value) != string(req.Value) {
		t.Errorf("Value: expected %q, got %q", req.Value, got.Value)
	}
	if got.Encrypt != req.Encrypt {
		t.Errorf("Encrypt: expected %v, got %v", req.Encrypt, got.Encrypt)
	}
}

func TestCfgWireRequestEmptyFields(t *testing.T) {
	req := &CfgWireRequest{
		Op: int32(CfgOpList),
	}
	data := req.Marshal()
	got, err := UnmarshalCfgWireRequest(data)
	if err != nil {
		t.Fatalf("UnmarshalCfgWireRequest error: %v", err)
	}
	if got.Op != req.Op {
		t.Errorf("Op: expected %d, got %d", req.Op, got.Op)
	}
	if len(got.Key) != 0 {
		t.Errorf("expected empty key, got %q", got.Key)
	}
	if len(got.Value) != 0 {
		t.Errorf("expected empty value, got %q", got.Value)
	}
	if got.Encrypt {
		t.Error("expected Encrypt=false")
	}
}

func TestCfgWireRequestUnmarshalTooShort(t *testing.T) {
	_, err := UnmarshalCfgWireRequest([]byte{1, 2})
	if err == nil {
		t.Fatal("expected error on short data")
	}
}

func TestCfgWireResponseMarshalUnmarshal(t *testing.T) {
	resp := &CfgWireResponse{
		Ok:    true,
		Value: []byte("result"),
		Keys:  [][]byte{[]byte("key1"), []byte("key2")},
		Error: nil,
	}

	data := resp.Marshal()
	var got CfgWireResponse
	if err := got.Unmarshal(data); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if !got.Ok {
		t.Error("expected Ok=true")
	}
	if string(got.Value) != "result" {
		t.Errorf("Value: expected 'result', got %q", got.Value)
	}
	if len(got.Keys) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(got.Keys))
	}
	if string(got.Keys[0]) != "key1" {
		t.Errorf("Keys[0]: expected 'key1', got %q", got.Keys[0])
	}
	if string(got.Keys[1]) != "key2" {
		t.Errorf("Keys[1]: expected 'key2', got %q", got.Keys[1])
	}
}

func TestCfgWireResponseError(t *testing.T) {
	resp := &CfgWireResponse{
		Ok:    false,
		Error: []byte("not found"),
	}
	data := resp.Marshal()
	var got CfgWireResponse
	if err := got.Unmarshal(data); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if got.Ok {
		t.Error("expected Ok=false")
	}
	if string(got.Error) != "not found" {
		t.Errorf("Error: expected 'not found', got %q", got.Error)
	}
}

func TestCfgWireResponseUnmarshalEmpty(t *testing.T) {
	var resp CfgWireResponse
	err := resp.Unmarshal([]byte{})
	if err == nil {
		t.Fatal("expected error on empty data")
	}
}

func TestCfgWireResponseUnmarshalTruncated(t *testing.T) {
	var resp CfgWireResponse
	// Ok byte only, missing rest.
	err := resp.Unmarshal([]byte{1})
	if err == nil {
		t.Fatal("expected error on truncated data")
	}
}

func TestCfgRoundTripNoSocket(t *testing.T) {
	// No ActiveConn set, should return error.
	ActiveConn = nil
	req := &CfgWireRequest{Op: int32(CfgOpGet), Key: []byte("test")}
	_, err := CfgRoundTrip(req)
	if err == nil {
		t.Fatal("expected error when no cfg socket")
	}
	if err != ErrCfgSocketIO {
		t.Errorf("expected ErrCfgSocketIO, got %v", err)
	}
}

func TestCfgRoundTripOverSocket(t *testing.T) {
	a, b := socketPair(t)
	defer a.Close()
	defer b.Close()

	// Set up ActiveConn with a cfg socket.
	ActiveConn = &Conn{CfgConn: a}

	// Simulate a server responding on the other end.
	done := make(chan error, 1)
	go func() {
		// Read the request.
		reqData, err := ReadFrame(b)
		if err != nil {
			done <- err
			return
		}
		req, err := UnmarshalCfgWireRequest(reqData)
		if err != nil {
			done <- err
			return
		}
		// Respond based on the request.
		resp := &CfgWireResponse{
			Ok:    true,
			Value: append([]byte("val:"), req.Key...),
		}
		if err := WriteFrame(b, resp.Marshal()); err != nil {
			done <- err
			return
		}
		done <- nil
	}()

	req := &CfgWireRequest{Op: int32(CfgOpGet), Key: []byte("my.key")}
	resp, err := CfgRoundTrip(req)
	if err != nil {
		t.Fatalf("CfgRoundTrip error: %v", err)
	}
	if !resp.Ok {
		t.Fatal("expected Ok=true")
	}
	if string(resp.Value) != "val:my.key" {
		t.Errorf("expected 'val:my.key', got %q", resp.Value)
	}

	if err := <-done; err != nil {
		t.Fatalf("server error: %v", err)
	}

	// Clean up.
	ActiveConn = nil
}
