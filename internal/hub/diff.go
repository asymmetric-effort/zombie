package hub

import (
	"bytes"
	"compress/zlib"
	"io"
)

// ComputeDiff produces a compressed binary diff between base and target.
// The diff uses XOR so that applying the diff to base reproduces target.
// The result is zlib-compressed. If base is nil or empty, the full target
// is compressed and returned.
func ComputeDiff(base, target []byte) ([]byte, error) {
	raw := xorDiff(base, target)
	return zlibCompress(raw)
}

// ApplyDiff decompresses a diff produced by ComputeDiff and XORs it with
// base to recover the target binary.
func ApplyDiff(base, compressedDiff []byte) ([]byte, error) {
	raw, err := zlibDecompress(compressedDiff)
	if err != nil {
		return nil, err
	}
	return xorApply(base, raw), nil
}

// CompressFull compresses a full binary using zlib.
func CompressFull(data []byte) ([]byte, error) {
	return zlibCompress(data)
}

// DecompressFull decompresses data compressed by CompressFull.
func DecompressFull(data []byte) ([]byte, error) {
	return zlibDecompress(data)
}

// xorDiff computes a byte-wise XOR diff. The output length is
// max(len(base), len(target)). Missing bytes in the shorter slice are
// treated as zero (which means those positions are simply copied).
func xorDiff(base, target []byte) []byte {
	n := len(target)
	if len(base) > n {
		n = len(base)
	}
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		var b, tgt byte
		if i < len(base) {
			b = base[i]
		}
		if i < len(target) {
			tgt = target[i]
		}
		out[i] = b ^ tgt
	}
	return out
}

// xorApply applies an XOR diff to a base to recover the target.
func xorApply(base, diff []byte) []byte {
	n := len(diff)
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		var b byte
		if i < len(base) {
			b = base[i]
		}
		out[i] = b ^ diff[i]
	}
	return out
}

// zlibCompress compresses data using zlib best compression.
// zlib.NewWriterLevel never returns an error for a valid level constant,
// bytes.Buffer Write never returns an error, and Close only flushes to
// the buffer which also never errors.
func zlibCompress(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	w, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	_, _ = w.Write(data)
	_ = w.Close()
	return buf.Bytes(), nil
}

// zlibDecompress decompresses zlib-compressed data.
func zlibDecompress(data []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}
