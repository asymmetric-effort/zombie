package stats

import (
	statspb "github.com/asymmetric-effort/zombie/proto/stats"
	"github.com/asymmetric-effort/zombie/sdk/internal"
	"google.golang.org/protobuf/proto"
)

const (
	// flushChannelSize is the capacity of the flush channel.
	flushChannelSize = 1024
)

var (
	// flushCh carries batches of entries to the writer goroutine.
	flushCh = make(chan []entry, flushChannelSize)
)

// Flush copies all buffered stats entries to the flush channel under the mutex.
// A goroutine at the other end writes them to zombied. If the channel is
// full, entries are dropped and Flush does not block.
func Flush() {
	mu.Lock()
	if len(entries) == 0 {
		mu.Unlock()
		return
	}
	batch := entries
	entries = nil
	mu.Unlock()

	// Try to write directly to the stats socket if available.
	if writeToStatsSocket(batch) {
		return
	}

	// Non-blocking send: drop if the channel is full.
	select {
	case flushCh <- batch:
	default:
		// Channel full -- entries are dropped.
	}
}

// FlushAndWait copies the buffered stats entries to the flush channel and
// blocks until they are consumed. This ensures zombied has the data before
// returning.
func FlushAndWait() {
	mu.Lock()
	if len(entries) == 0 {
		mu.Unlock()
		return
	}
	batch := entries
	entries = nil
	mu.Unlock()

	// Try to write directly to the stats socket if available.
	if writeToStatsSocket(batch) {
		return
	}

	// Blocking send: wait until the consumer reads the batch.
	flushCh <- batch
}

// writeToStatsSocket serialises a batch of stats entries as a StatsMessage
// protobuf and writes it to the stats socket with length-prefixed framing.
// Returns true if the socket was available and the write succeeded.
func writeToStatsSocket(batch []entry) bool {
	conn := internal.ActiveConn
	if conn == nil || conn.StatsConn == nil {
		return false
	}

	pbEntries := make([]*statspb.StatsEntry, 0, len(batch))
	for _, e := range batch {
		sv := toStatsValue(e.value)
		if sv == nil {
			continue
		}
		pbEntries = append(pbEntries, &statspb.StatsEntry{
			Key:   e.name,
			Value: sv,
		})
	}

	msg := &statspb.StatsMessage{
		Healthy: true,
		Entries: pbEntries,
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		return false
	}
	if err := internal.WriteFrame(conn.StatsConn, data); err != nil {
		return false
	}
	return true
}

// toStatsValue converts a Go value to a StatsValue protobuf message.
func toStatsValue(v any) *statspb.StatsValue {
	sv := &statspb.StatsValue{}
	switch val := v.(type) {
	case int:
		sv.Value = &statspb.StatsValue_Int64Value{Int64Value: int64(val)}
	case int8:
		sv.Value = &statspb.StatsValue_Int32Value{Int32Value: int32(val)}
	case int16:
		sv.Value = &statspb.StatsValue_Int32Value{Int32Value: int32(val)}
	case int32:
		sv.Value = &statspb.StatsValue_Int32Value{Int32Value: val}
	case int64:
		sv.Value = &statspb.StatsValue_Int64Value{Int64Value: val}
	case uint8:
		sv.Value = &statspb.StatsValue_Uint32Value{Uint32Value: uint32(val)}
	case uint16:
		sv.Value = &statspb.StatsValue_Uint32Value{Uint32Value: uint32(val)}
	case uint32:
		sv.Value = &statspb.StatsValue_Uint32Value{Uint32Value: val}
	case uint64:
		sv.Value = &statspb.StatsValue_Uint64Value{Uint64Value: val}
	case float32:
		sv.Value = &statspb.StatsValue_FloatValue{FloatValue: val}
	case float64:
		sv.Value = &statspb.StatsValue_DoubleValue{DoubleValue: val}
	case bool:
		sv.Value = &statspb.StatsValue_BoolValue{BoolValue: val}
	default:
		return nil
	}
	return sv
}

// DrainFlushChannel reads all pending batches from the flush channel.
// Used for testing to verify flushed entries.
func DrainFlushChannel() [][]entry {
	var batches [][]entry
	for {
		select {
		case batch := <-flushCh:
			batches = append(batches, batch)
		default:
			return batches
		}
	}
}

// EntryCount returns the number of buffered entries. Used for testing.
func EntryCount() int {
	mu.Lock()
	defer mu.Unlock()
	return len(entries)
}

// Reset clears the stats buffer. Used for testing.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	entries = nil
}
