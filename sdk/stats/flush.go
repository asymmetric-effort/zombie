package stats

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

	// Non-blocking send: drop if the channel is full.
	select {
	case flushCh <- batch:
	default:
		// Channel full — entries are dropped.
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

	// Blocking send: wait until the consumer reads the batch.
	flushCh <- batch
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
