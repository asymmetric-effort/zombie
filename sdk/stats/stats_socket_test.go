package stats

import (
	"net"
	"testing"

	statspb "github.com/asymmetric-effort/zombie/proto/stats"
	"github.com/asymmetric-effort/zombie/sdk/internal"
	"google.golang.org/protobuf/proto"
)

func TestFlushToStatsSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{StatsConn: client}
	defer func() { internal.ActiveConn = nil }()
	k := CreateKey[int64]([]byte("latency"))
	k.Emit(42)
	k.Emit(100)
	done := make(chan struct{})
	var msg statspb.StatsMessage
	go func() {
		defer close(done)
		data, err := internal.ReadFrame(server)
		if err != nil {
			t.Errorf("ReadFrame error: %v", err)
			return
		}
		if err := proto.Unmarshal(data, &msg); err != nil {
			t.Errorf("proto.Unmarshal error: %v", err)
		}
	}()
	Flush()
	<-done
	if !msg.Healthy {
		t.Error("expected Healthy=true")
	}
	if len(msg.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(msg.Entries))
	}
	if msg.Entries[0].Value.GetInt64Value() != 42 {
		t.Errorf("expected 42, got %d", msg.Entries[0].Value.GetInt64Value())
	}
}

func TestFlushAndWaitToStatsSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{StatsConn: client}
	defer func() { internal.ActiveConn = nil }()
	k := CreateKey[float64]([]byte("ratio"))
	k.Emit(3.14)
	done := make(chan struct{})
	var msg statspb.StatsMessage
	go func() {
		defer close(done)
		data, err := internal.ReadFrame(server)
		if err != nil {
			t.Errorf("ReadFrame error: %v", err)
			return
		}
		if err := proto.Unmarshal(data, &msg); err != nil {
			t.Errorf("proto.Unmarshal error: %v", err)
		}
	}()
	FlushAndWait()
	<-done
	if len(msg.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(msg.Entries))
	}
	if msg.Entries[0].Value.GetDoubleValue() != 3.14 {
		t.Errorf("expected 3.14, got %f", msg.Entries[0].Value.GetDoubleValue())
	}
}

func TestFlushBoolTypeSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{StatsConn: client}
	defer func() { internal.ActiveConn = nil }()
	k := CreateKey[bool]([]byte("ready"))
	k.Emit(true)
	done := make(chan struct{})
	var msg statspb.StatsMessage
	go func() {
		defer close(done)
		data, _ := internal.ReadFrame(server)
		_ = proto.Unmarshal(data, &msg)
	}()
	Flush()
	<-done
	if !msg.Entries[0].Value.GetBoolValue() {
		t.Error("expected bool=true")
	}
}

func TestFlushInt32TypeSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{StatsConn: client}
	defer func() { internal.ActiveConn = nil }()
	k := CreateKey[int32]([]byte("count"))
	k.Emit(99)
	done := make(chan struct{})
	var msg statspb.StatsMessage
	go func() {
		defer close(done)
		data, _ := internal.ReadFrame(server)
		_ = proto.Unmarshal(data, &msg)
	}()
	Flush()
	<-done
	if msg.Entries[0].Value.GetInt32Value() != 99 {
		t.Errorf("expected 99, got %d", msg.Entries[0].Value.GetInt32Value())
	}
}

func TestFlushUint32TypeSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{StatsConn: client}
	defer func() { internal.ActiveConn = nil }()
	k := CreateKey[uint32]([]byte("size"))
	k.Emit(500)
	done := make(chan struct{})
	var msg statspb.StatsMessage
	go func() {
		defer close(done)
		data, _ := internal.ReadFrame(server)
		_ = proto.Unmarshal(data, &msg)
	}()
	Flush()
	<-done
	if msg.Entries[0].Value.GetUint32Value() != 500 {
		t.Errorf("expected 500, got %d", msg.Entries[0].Value.GetUint32Value())
	}
}

func TestFlushUint64TypeSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{StatsConn: client}
	defer func() { internal.ActiveConn = nil }()
	k := CreateKey[uint64]([]byte("bytes"))
	k.Emit(123456789)
	done := make(chan struct{})
	var msg statspb.StatsMessage
	go func() {
		defer close(done)
		data, _ := internal.ReadFrame(server)
		_ = proto.Unmarshal(data, &msg)
	}()
	Flush()
	<-done
	if msg.Entries[0].Value.GetUint64Value() != 123456789 {
		t.Errorf("expected 123456789, got %d", msg.Entries[0].Value.GetUint64Value())
	}
}

func TestFlushFloat32TypeSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{StatsConn: client}
	defer func() { internal.ActiveConn = nil }()
	k := CreateKey[float32]([]byte("temperature"))
	k.Emit(72.5)
	done := make(chan struct{})
	var msg statspb.StatsMessage
	go func() {
		defer close(done)
		data, _ := internal.ReadFrame(server)
		_ = proto.Unmarshal(data, &msg)
	}()
	Flush()
	<-done
	if msg.Entries[0].Value.GetFloatValue() != 72.5 {
		t.Errorf("expected 72.5, got %f", msg.Entries[0].Value.GetFloatValue())
	}
}

func TestFlushEmptyWithStatsSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{StatsConn: client}
	defer func() { internal.ActiveConn = nil }()
	Flush()
	FlushAndWait()
}
