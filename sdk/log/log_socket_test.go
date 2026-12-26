package log

import (
	"net"
	"testing"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
	"github.com/asymmetric-effort/zombie/sdk/internal"
	"google.golang.org/protobuf/proto"
)

func TestFlushToSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{LogsConn: client}
	defer func() { internal.ActiveConn = nil }()
	Error([]byte("socket error"), map[string][]byte{"key": []byte("val")})
	Warning([]byte("socket warning"), nil)
	done := make(chan struct{})
	var wrapper logpb.LogWrapper
	go func() {
		defer close(done)
		data, err := internal.ReadFrame(server)
		if err != nil {
			t.Errorf("ReadFrame error: %v", err)
			return
		}
		if err := proto.Unmarshal(data, &wrapper); err != nil {
			t.Errorf("proto.Unmarshal error: %v", err)
		}
	}()
	Flush()
	<-done
	if len(wrapper.Records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(wrapper.Records))
	}
	if string(wrapper.Records[0].Message) != "socket error" {
		t.Errorf("expected 'socket error', got %q", wrapper.Records[0].Message)
	}
	if RecordCount() != 0 {
		t.Error("expected 0 records after Flush")
	}
}

func TestFlushAndWaitToSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{LogsConn: client}
	defer func() { internal.ActiveConn = nil }()
	Debug([]byte("debug msg"), nil)
	done := make(chan struct{})
	var wrapper logpb.LogWrapper
	go func() {
		defer close(done)
		data, err := internal.ReadFrame(server)
		if err != nil {
			t.Errorf("ReadFrame error: %v", err)
			return
		}
		if err := proto.Unmarshal(data, &wrapper); err != nil {
			t.Errorf("proto.Unmarshal error: %v", err)
		}
	}()
	FlushAndWait()
	<-done
	if len(wrapper.Records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(wrapper.Records))
	}
}

func TestFlushEmptyWithSocket(t *testing.T) {
	defer Reset()
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{LogsConn: client}
	defer func() { internal.ActiveConn = nil }()
	Flush()
	FlushAndWait()
}
