package stats

import (
	"testing"
)

func TestToStatsValueAllTypes(t *testing.T) {
	tests := []struct {
		name  string
		value any
	}{
		{"int", int(42)},
		{"int8", int8(8)},
		{"int16", int16(16)},
		{"int32", int32(32)},
		{"int64", int64(64)},
		{"uint8", uint8(8)},
		{"uint16", uint16(16)},
		{"uint32", uint32(32)},
		{"uint64", uint64(64)},
		{"float32", float32(3.14)},
		{"float64", float64(2.71)},
		{"bool", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sv := toStatsValue(tt.value)
			if sv == nil {
				t.Fatalf("toStatsValue(%T) returned nil", tt.value)
			}
			if sv.Value == nil {
				t.Fatalf("toStatsValue(%T) has nil Value", tt.value)
			}
		})
	}
}

func TestToStatsValueUnknownType(t *testing.T) {
	sv := toStatsValue("string value")
	if sv != nil {
		t.Error("expected nil for unsupported type")
	}
}

func TestToStatsValueNilSkippedInBatch(t *testing.T) {
	defer Reset()
	mu.Lock()
	entries = append(entries, entry{name: []byte("bad"), value: "unsupported"})
	entries = append(entries, entry{name: []byte("good"), value: int64(42)})
	mu.Unlock()
	Flush()
	batches := DrainFlushChannel()
	if len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(batches))
	}
	if len(batches[0]) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(batches[0]))
	}
}
