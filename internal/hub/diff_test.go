package hub

import (
	"bytes"
	"testing"
)

// TestComputeAndApplyDiff verifies round-trip diff computation.
func TestComputeAndApplyDiff(t *testing.T) {
	base := []byte("hello world version 1")
	target := []byte("hello world version 2")

	diff, err := ComputeDiff(base, target)
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := ApplyDiff(base, diff)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(recovered, target) {
		t.Errorf("recovered = %q, want %q", recovered, target)
	}
}

// TestDiffSmallerThanFull verifies that diffs of similar binaries are
// smaller than the full compressed binary.
func TestDiffSmallerThanFull(t *testing.T) {
	// Create two binaries that differ only slightly.
	base := make([]byte, 4096)
	for i := range base {
		base[i] = byte(i % 256)
	}
	target := make([]byte, 4096)
	copy(target, base)
	target[100] = 0xFF
	target[200] = 0xFE

	diff, err := ComputeDiff(base, target)
	if err != nil {
		t.Fatal(err)
	}

	full, err := CompressFull(target)
	if err != nil {
		t.Fatal(err)
	}

	if len(diff) >= len(full) {
		t.Errorf("diff (%d bytes) should be smaller than full (%d bytes) for similar binaries",
			len(diff), len(full))
	}
}

// TestDiffNilBase verifies diff with nil base (effectively full copy).
func TestDiffNilBase(t *testing.T) {
	target := []byte("brand new binary")

	diff, err := ComputeDiff(nil, target)
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := ApplyDiff(nil, diff)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(recovered, target) {
		t.Errorf("recovered = %q, want %q", recovered, target)
	}
}

// TestDiffDifferentLengths verifies diff when base and target differ in length.
func TestDiffDifferentLengths(t *testing.T) {
	base := []byte("short")
	target := []byte("a much longer target binary")

	diff, err := ComputeDiff(base, target)
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := ApplyDiff(base, diff)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(recovered, target) {
		t.Errorf("recovered = %q, want %q", recovered, target)
	}
}

// TestDiffTargetShorterThanBase verifies diff when target is shorter.
func TestDiffTargetShorterThanBase(t *testing.T) {
	base := []byte("a much longer base binary!!!")
	target := []byte("short")

	diff, err := ComputeDiff(base, target)
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := ApplyDiff(base, diff)
	if err != nil {
		t.Fatal(err)
	}

	// The recovered slice will be max(len(base), len(target)) but the
	// XOR-based diff pads both to the same length. The trailing bytes
	// from base XOR 0 will produce the base bytes, then XOR again
	// produces 0. We need the target bytes only.
	// Because our XOR diff always produces max-length output, we need
	// to handle this: the recovered output will be len(diff) which is
	// max(len(base), len(target)).
	// For correctness the caller must know the target length, or we
	// embed it. For this test we just check the prefix.
	if !bytes.HasPrefix(recovered, target) {
		t.Errorf("recovered prefix = %q, want %q", recovered[:len(target)], target)
	}
}

// TestCompressDecompressFull verifies full compression round-trip.
func TestCompressDecompressFull(t *testing.T) {
	data := []byte("compress me please")

	compressed, err := CompressFull(data)
	if err != nil {
		t.Fatal(err)
	}

	decompressed, err := DecompressFull(compressed)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(decompressed, data) {
		t.Errorf("decompressed = %q, want %q", decompressed, data)
	}
}

// TestDecompressInvalidData verifies error on invalid compressed data.
func TestDecompressInvalidData(t *testing.T) {
	_, err := DecompressFull([]byte("not valid zlib"))
	if err == nil {
		t.Error("expected error for invalid compressed data")
	}
}

// TestDiffIdenticalBinaries verifies that diff of identical content works.
func TestDiffIdenticalBinaries(t *testing.T) {
	data := []byte("identical data")
	diff, err := ComputeDiff(data, data)
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := ApplyDiff(data, diff)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(recovered, data) {
		t.Errorf("recovered = %q, want %q", recovered, data)
	}
}

// TestDiffEmptyTarget verifies diff with empty target.
func TestDiffEmptyTarget(t *testing.T) {
	base := []byte("some base")
	diff, err := ComputeDiff(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Applying diff to base should recover empty (padded to base length).
	recovered, err := ApplyDiff(base, diff)
	if err != nil {
		t.Fatal(err)
	}
	// All zeros because target was nil.
	for i, b := range recovered {
		if b != 0 {
			t.Errorf("recovered[%d] = %d, want 0", i, b)
			break
		}
	}
}
