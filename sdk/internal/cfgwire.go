package internal

import (
	"encoding/binary"
	"errors"
)

// CfgOp identifies the operation type in a cfg socket request/response.
type CfgOp int32

const (
	// CfgOpGet requests a configuration value by key.
	CfgOpGet CfgOp = 1
	// CfgOpSet stores a configuration value.
	CfgOpSet CfgOp = 2
	// CfgOpDelete removes a configuration value.
	CfgOpDelete CfgOp = 3
	// CfgOpList lists all configuration key names.
	CfgOpList CfgOp = 4
	// CfgOpSecretGet retrieves a secret by name.
	CfgOpSecretGet CfgOp = 5
	// CfgOpSecretSet stores a secret.
	CfgOpSecretSet CfgOp = 6
	// CfgOpSecretList lists all secret names.
	CfgOpSecretList CfgOp = 7
)

// ErrMalformedCfgResponse is returned when a cfg socket response cannot be parsed.
var ErrMalformedCfgResponse = errors.New("malformed cfg wire message")

// ErrCfgSocketIO is returned when a cfg socket operation fails.
var ErrCfgSocketIO = errors.New("cfg socket I/O error")

// CfgWireRequest is the wire format for requests over the cfg socket.
// Wire format: [1 byte op] [2 byte key_len] [key] [2 byte val_len] [val] [1 byte flags]
type CfgWireRequest struct {
	Op      int32
	Key     []byte
	Value   []byte
	Encrypt bool
}

// Marshal serialises a cfg wire request to bytes.
func (r *CfgWireRequest) Marshal() []byte {
	// op(1) + keyLen(2) + key + valLen(2) + val + flags(1)
	size := 1 + 2 + len(r.Key) + 2 + len(r.Value) + 1
	buf := make([]byte, size)
	pos := 0

	buf[pos] = byte(r.Op)
	pos++

	binary.BigEndian.PutUint16(buf[pos:], uint16(len(r.Key)))
	pos += 2
	copy(buf[pos:], r.Key)
	pos += len(r.Key)

	binary.BigEndian.PutUint16(buf[pos:], uint16(len(r.Value)))
	pos += 2
	copy(buf[pos:], r.Value)
	pos += len(r.Value)

	if r.Encrypt {
		buf[pos] = 1
	}
	return buf
}

// UnmarshalCfgWireRequest deserialises a cfg wire request from bytes.
func UnmarshalCfgWireRequest(data []byte) (*CfgWireRequest, error) {
	if len(data) < 6 {
		return nil, ErrMalformedCfgResponse
	}
	r := &CfgWireRequest{}
	pos := 0

	r.Op = int32(data[pos])
	pos++

	keyLen := int(binary.BigEndian.Uint16(data[pos:]))
	pos += 2
	if pos+keyLen > len(data) {
		return nil, ErrMalformedCfgResponse
	}
	if keyLen > 0 {
		r.Key = make([]byte, keyLen)
		copy(r.Key, data[pos:pos+keyLen])
	}
	pos += keyLen

	if pos+2 > len(data) {
		return nil, ErrMalformedCfgResponse
	}
	valLen := int(binary.BigEndian.Uint16(data[pos:]))
	pos += 2
	if pos+valLen > len(data) {
		return nil, ErrMalformedCfgResponse
	}
	if valLen > 0 {
		r.Value = make([]byte, valLen)
		copy(r.Value, data[pos:pos+valLen])
	}
	pos += valLen

	if pos < len(data) {
		r.Encrypt = data[pos] == 1
	}
	return r, nil
}

// CfgWireResponse is the wire format for responses over the cfg socket.
// Wire format: [1 byte ok] [2 byte val_len] [val] [2 byte err_len] [err] [2 byte nkeys] [2 byte key_len, key]...
type CfgWireResponse struct {
	Ok    bool
	Value []byte
	Keys  [][]byte
	Error []byte
}

// Unmarshal deserialises a cfg wire response from bytes.
func (r *CfgWireResponse) Unmarshal(data []byte) error {
	if len(data) < 1 {
		return ErrMalformedCfgResponse
	}
	pos := 0

	r.Ok = data[pos] == 1
	pos++

	if pos+2 > len(data) {
		return ErrMalformedCfgResponse
	}
	valLen := int(binary.BigEndian.Uint16(data[pos:]))
	pos += 2
	if pos+valLen > len(data) {
		return ErrMalformedCfgResponse
	}
	if valLen > 0 {
		r.Value = make([]byte, valLen)
		copy(r.Value, data[pos:pos+valLen])
	}
	pos += valLen

	if pos+2 > len(data) {
		return ErrMalformedCfgResponse
	}
	errLen := int(binary.BigEndian.Uint16(data[pos:]))
	pos += 2
	if pos+errLen > len(data) {
		return ErrMalformedCfgResponse
	}
	if errLen > 0 {
		r.Error = make([]byte, errLen)
		copy(r.Error, data[pos:pos+errLen])
	}
	pos += errLen

	if pos+2 > len(data) {
		return ErrMalformedCfgResponse
	}
	nKeys := int(binary.BigEndian.Uint16(data[pos:]))
	pos += 2
	r.Keys = make([][]byte, 0, nKeys)
	for i := 0; i < nKeys; i++ {
		if pos+2 > len(data) {
			return ErrMalformedCfgResponse
		}
		kLen := int(binary.BigEndian.Uint16(data[pos:]))
		pos += 2
		if pos+kLen > len(data) {
			return ErrMalformedCfgResponse
		}
		k := make([]byte, kLen)
		copy(k, data[pos:pos+kLen])
		r.Keys = append(r.Keys, k)
		pos += kLen
	}
	return nil
}

// Marshal serialises a cfg wire response to bytes.
func (r *CfgWireResponse) Marshal() []byte {
	// ok(1) + valLen(2) + val + errLen(2) + err + nkeys(2) + keys...
	size := 1 + 2 + len(r.Value) + 2 + len(r.Error) + 2
	for _, k := range r.Keys {
		size += 2 + len(k)
	}
	buf := make([]byte, size)
	pos := 0

	if r.Ok {
		buf[pos] = 1
	}
	pos++

	binary.BigEndian.PutUint16(buf[pos:], uint16(len(r.Value)))
	pos += 2
	copy(buf[pos:], r.Value)
	pos += len(r.Value)

	binary.BigEndian.PutUint16(buf[pos:], uint16(len(r.Error)))
	pos += 2
	copy(buf[pos:], r.Error)
	pos += len(r.Error)

	binary.BigEndian.PutUint16(buf[pos:], uint16(len(r.Keys)))
	pos += 2
	for _, k := range r.Keys {
		binary.BigEndian.PutUint16(buf[pos:], uint16(len(k)))
		pos += 2
		copy(buf[pos:], k)
		pos += len(k)
	}
	return buf
}

// CfgRoundTrip sends a request on the cfg socket and reads the response.
func CfgRoundTrip(req *CfgWireRequest) (*CfgWireResponse, error) {
	conn := ActiveConn
	if conn == nil || conn.CfgConn == nil {
		return nil, ErrCfgSocketIO
	}

	conn.CfgMu.Lock()
	defer conn.CfgMu.Unlock()

	data := req.Marshal()
	if err := WriteFrame(conn.CfgConn, data); err != nil {
		return nil, ErrCfgSocketIO
	}

	respData, err := ReadFrame(conn.CfgConn)
	if err != nil {
		return nil, ErrCfgSocketIO
	}

	var resp CfgWireResponse
	if err := resp.Unmarshal(respData); err != nil {
		return nil, ErrCfgSocketIO
	}
	return &resp, nil
}
