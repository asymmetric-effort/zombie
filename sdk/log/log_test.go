package log

import (
	"testing"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

func TestEmergency(t *testing.T) {
	defer Reset()
	Emergency([]byte("system down"), map[string][]byte{"host": []byte("h1")})
	if RecordCount() != 1 {
		t.Fatalf("expected 1 record, got %d", RecordCount())
	}
}

func TestAlert(t *testing.T) {
	defer Reset()
	Alert([]byte("disk full"), nil)
	if RecordCount() != 1 {
		t.Fatalf("expected 1 record, got %d", RecordCount())
	}
}

func TestCritical(t *testing.T) {
	defer Reset()
	Critical([]byte("database down"), nil)
	if RecordCount() != 1 {
		t.Fatalf("expected 1 record, got %d", RecordCount())
	}
}

func TestError(t *testing.T) {
	defer Reset()
	Error([]byte("failed to connect"), nil)
	if RecordCount() != 1 {
		t.Fatalf("expected 1 record, got %d", RecordCount())
	}
}

func TestWarning(t *testing.T) {
	defer Reset()
	Warning([]byte("slow query"), nil)
	if RecordCount() != 1 {
		t.Fatalf("expected 1 record, got %d", RecordCount())
	}
}

func TestNotice(t *testing.T) {
	defer Reset()
	Notice([]byte("user logged in"), nil)
	if RecordCount() != 1 {
		t.Fatalf("expected 1 record, got %d", RecordCount())
	}
}

func TestInformational(t *testing.T) {
	defer Reset()
	Informational([]byte("request processed"), nil)
	if RecordCount() != 1 {
		t.Fatalf("expected 1 record, got %d", RecordCount())
	}
}

func TestDebug(t *testing.T) {
	defer Reset()
	Debug([]byte("entering function"), nil)
	if RecordCount() != 1 {
		t.Fatalf("expected 1 record, got %d", RecordCount())
	}
}

func TestAllSeverities(t *testing.T) {
	defer Reset()

	Emergency([]byte("0"), nil)
	Alert([]byte("1"), nil)
	Critical([]byte("2"), nil)
	Error([]byte("3"), nil)
	Warning([]byte("4"), nil)
	Notice([]byte("5"), nil)
	Informational([]byte("6"), nil)
	Debug([]byte("7"), nil)

	if RecordCount() != 8 {
		t.Fatalf("expected 8 records, got %d", RecordCount())
	}
}

func TestStructuredData(t *testing.T) {
	defer Reset()

	data := map[string][]byte{
		"user_id": []byte("12345"),
		"action":  []byte("login"),
	}
	Informational([]byte("user action"), data)

	Flush()
	batches := DrainFlushChannel()
	if len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(batches))
	}
	if len(batches[0]) != 1 {
		t.Fatalf("expected 1 record in batch, got %d", len(batches[0]))
	}

	record := batches[0][0]
	if string(record.Message) != "user action" {
		t.Errorf("expected 'user action', got %q", record.Message)
	}
	if record.Severity != logpb.Severity_SEVERITY_INFORMATIONAL {
		t.Errorf("expected INFORMATIONAL, got %v", record.Severity)
	}
	if string(record.StructuredData["user_id"]) != "12345" {
		t.Errorf("expected user_id 12345, got %q", record.StructuredData["user_id"])
	}
	if record.TimestampUnixNano == 0 {
		t.Error("expected non-zero timestamp")
	}
}

func TestNilData(t *testing.T) {
	defer Reset()
	Informational([]byte("no data"), nil)

	Flush()
	batches := DrainFlushChannel()
	if len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(batches))
	}
	record := batches[0][0]
	if len(record.StructuredData) != 0 {
		t.Errorf("expected empty structured data, got %v", record.StructuredData)
	}
}

func TestFlush(t *testing.T) {
	defer Reset()

	Error([]byte("err1"), nil)
	Error([]byte("err2"), nil)

	Flush()

	if RecordCount() != 0 {
		t.Error("records should be cleared after Flush")
	}

	batches := DrainFlushChannel()
	if len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(batches))
	}
	if len(batches[0]) != 2 {
		t.Fatalf("expected 2 records, got %d", len(batches[0]))
	}
}

func TestFlushEmpty(t *testing.T) {
	defer Reset()

	Flush() // Should not panic or send anything.

	batches := DrainFlushChannel()
	if len(batches) != 0 {
		t.Errorf("expected 0 batches, got %d", len(batches))
	}
}

func TestReset(t *testing.T) {
	Error([]byte("test"), nil)
	Reset()
	if RecordCount() != 0 {
		t.Error("expected 0 records after Reset")
	}
}

func TestFlushAndWaitBlocks(t *testing.T) {
	defer Reset()

	Error([]byte("blocking test"), nil)

	done := make(chan struct{})
	go func() {
		FlushAndWait()
		close(done)
	}()

	// FlushAndWait should block until someone reads from flushCh.
	batch := <-flushCh
	if len(batch) != 1 {
		t.Errorf("expected 1 record, got %d", len(batch))
	}
	if string(batch[0].Message) != "blocking test" {
		t.Errorf("unexpected message: %s", batch[0].Message)
	}

	// Now FlushAndWait should complete.
	<-done
}

func TestFlushAndWaitEmpty(t *testing.T) {
	defer Reset()
	// FlushAndWait with no records should return immediately.
	FlushAndWait()
}
