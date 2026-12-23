package stats

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	pb "github.com/asymmetric-effort/zombie/proto/stats"
)

func TestReadWriteMessage(t *testing.T) {
	msg := &pb.StatsMessage{
		Healthy:   true,
		Heartbeat: 42,
		Entries: []*pb.StatsEntry{
			{
				Key:   []byte("cpu"),
				Value: &pb.StatsValue{Value: &pb.StatsValue_DoubleValue{DoubleValue: 0.75}},
			},
		},
	}
	var buf bytes.Buffer
	if err := writeMessage(&buf, msg); err != nil {
		t.Fatalf("writeMessage: %v", err)
	}
	got, err := readMessage(&buf)
	if err != nil {
		t.Fatalf("readMessage: %v", err)
	}
	if !got.GetHealthy() {
		t.Error("expected healthy=true")
	}
	if got.GetHeartbeat() != 42 {
		t.Errorf("expected heartbeat=42, got %d", got.GetHeartbeat())
	}
	if len(got.GetEntries()) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(got.GetEntries()))
	}
	if string(got.GetEntries()[0].GetKey()) != "cpu" {
		t.Errorf("expected key=cpu, got %s", got.GetEntries()[0].GetKey())
	}
}

func TestReadMessageTooLarge(t *testing.T) {
	var buf bytes.Buffer
	// Write a length that exceeds the 1 MiB limit.
	lenBuf := []byte{0x00, 0x20, 0x00, 0x00} // 2 MiB
	buf.Write(lenBuf)
	_, err := readMessage(&buf)
	if err == nil {
		t.Fatal("expected error for oversized message")
	}
}

func TestListenerAcceptsAndDecodes(t *testing.T) {
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}

	sockPath := filepath.Join(tmpDir, "test.sock")
	router := NewRouter([]byte(dataDir))
	defer router.Close()

	sockets := []SocketConfig{
		{
			Path:      []byte(sockPath),
			Namespace: []byte("test-service"),
			RateLimit: 1000,
		},
	}
	listener := NewListener(sockets, router)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- listener.Start(ctx)
	}()

	// Wait for socket to appear.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(sockPath); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Connect and send a message.
	conn, err := net.Dial("unix", sockPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close() }()

	msg := &pb.StatsMessage{
		Healthy:   true,
		Heartbeat: 1,
		Entries: []*pb.StatsEntry{
			{
				Key:   []byte("mem"),
				Value: &pb.StatsValue{Value: &pb.StatsValue_Uint64Value{Uint64Value: 1024}},
			},
		},
	}
	if err := writeMessage(conn, msg); err != nil {
		t.Fatalf("writeMessage: %v", err)
	}

	// Give the listener time to process.
	time.Sleep(100 * time.Millisecond)

	if router.Received() < 1 {
		t.Errorf("expected at least 1 received message, got %d", router.Received())
	}

	listener.Stop()
}

func TestListenerMultipleSockets(t *testing.T) {
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}

	sock1 := filepath.Join(tmpDir, "svc1.sock")
	sock2 := filepath.Join(tmpDir, "svc2.sock")
	router := NewRouter([]byte(dataDir))
	defer router.Close()

	sockets := []SocketConfig{
		{Path: []byte(sock1), Namespace: []byte("svc1"), RateLimit: 1000},
		{Path: []byte(sock2), Namespace: []byte("svc2"), RateLimit: 1000},
	}
	listener := NewListener(sockets, router)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() { _ = listener.Start(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, err1 := os.Stat(sock1)
		_, err2 := os.Stat(sock2)
		if err1 == nil && err2 == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Send to both sockets.
	for _, sockPath := range []string{sock1, sock2} {
		conn, err := net.Dial("unix", sockPath)
		if err != nil {
			t.Fatalf("dial %s: %v", sockPath, err)
		}
		msg := &pb.StatsMessage{Healthy: true, Heartbeat: 1}
		if err := writeMessage(conn, msg); err != nil {
			t.Fatalf("writeMessage: %v", err)
		}
		_ = conn.Close()
	}

	time.Sleep(100 * time.Millisecond)

	if router.Received() < 2 {
		t.Errorf("expected at least 2 received messages, got %d", router.Received())
	}
	if router.NamespaceCount() < 2 {
		t.Errorf("expected at least 2 namespaces, got %d", router.NamespaceCount())
	}

	listener.Stop()
}
