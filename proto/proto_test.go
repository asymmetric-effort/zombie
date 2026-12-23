package proto_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/asymmetric-effort/zombie/proto/cfg"
	"github.com/asymmetric-effort/zombie/proto/cron"
	"github.com/asymmetric-effort/zombie/proto/edge"
	"github.com/asymmetric-effort/zombie/proto/frame"
	"github.com/asymmetric-effort/zombie/proto/function"
	"github.com/asymmetric-effort/zombie/proto/hub"
	"github.com/asymmetric-effort/zombie/proto/log"
	"github.com/asymmetric-effort/zombie/proto/stats"
)

// TestFrameRoundTrip verifies that a Frame message survives marshal/unmarshal.
func TestFrameRoundTrip(t *testing.T) {
	original := &frame.Frame{
		Type:          frame.FrameType_FRAME_TYPE_REQUEST,
		MessageId:     []byte("msg-001"),
		Data:          []byte("hello"),
		ChunkSequence: 0,
		ChunkTotal:    1,
		FinalChunk:    true,
	}
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatalf("marshal Frame: %v", err)
	}
	decoded := &frame.Frame{}
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal Frame: %v", err)
	}
	if decoded.GetType() != original.GetType() {
		t.Errorf("type mismatch: got %v, want %v", decoded.GetType(), original.GetType())
	}
	if string(decoded.GetData()) != string(original.GetData()) {
		t.Errorf("data mismatch")
	}
}

// TestLogRoundTrip verifies that a LogWrapper message survives marshal/unmarshal.
func TestLogRoundTrip(t *testing.T) {
	original := &log.LogWrapper{
		LoggerName: []byte("test-logger"),
		Records: []*log.LogRecord{
			{
				TimestampUnixNano: 1234567890,
				Severity:          log.Severity_SEVERITY_ERROR,
				Message:           []byte("something failed"),
			},
		},
	}
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatalf("marshal LogWrapper: %v", err)
	}
	decoded := &log.LogWrapper{}
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal LogWrapper: %v", err)
	}
	if len(decoded.GetRecords()) != 1 {
		t.Fatalf("expected 1 record, got %d", len(decoded.GetRecords()))
	}
	if decoded.GetRecords()[0].GetSeverity() != log.Severity_SEVERITY_ERROR {
		t.Errorf("severity mismatch")
	}
}

// TestStatsRoundTrip verifies that a StatsMessage survives marshal/unmarshal.
func TestStatsRoundTrip(t *testing.T) {
	original := &stats.StatsMessage{
		Healthy:   true,
		Heartbeat: 42,
		Entries: []*stats.StatsEntry{
			{
				Key:   []byte("cpu"),
				Value: &stats.StatsValue{Value: &stats.StatsValue_FloatValue{FloatValue: 0.75}},
			},
		},
	}
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatalf("marshal StatsMessage: %v", err)
	}
	decoded := &stats.StatsMessage{}
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal StatsMessage: %v", err)
	}
	if !decoded.GetHealthy() {
		t.Errorf("healthy mismatch")
	}
}

// TestEdgeRoundTrip verifies that a ForwardRequest message survives marshal/unmarshal.
func TestEdgeRoundTrip(t *testing.T) {
	original := &edge.ForwardRequest{
		FunctionId: []byte("func-001"),
		MessageId:  []byte("msg-001"),
		Payload:    []byte("request-data"),
	}
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatalf("marshal ForwardRequest: %v", err)
	}
	decoded := &edge.ForwardRequest{}
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal ForwardRequest: %v", err)
	}
	if string(decoded.GetPayload()) != "request-data" {
		t.Errorf("payload mismatch")
	}
}

// TestCronRoundTrip verifies that a ClaimRequest message survives marshal/unmarshal.
func TestCronRoundTrip(t *testing.T) {
	original := &cron.ClaimRequest{
		FunctionId:            []byte("func-001"),
		ScheduledTimeUnixNano: 9999999999,
		RequestingHostId:      []byte("host-001"),
	}
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatalf("marshal ClaimRequest: %v", err)
	}
	decoded := &cron.ClaimRequest{}
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal ClaimRequest: %v", err)
	}
	if decoded.GetScheduledTimeUnixNano() != 9999999999 {
		t.Errorf("scheduled time mismatch")
	}
}

// TestCfgRoundTrip verifies that a CompareRequest message survives marshal/unmarshal.
func TestCfgRoundTrip(t *testing.T) {
	original := &cfg.CompareRequest{
		TreeId:   []byte("config-tree"),
		RootHash: []byte("abc123"),
		Nodes: []*cfg.MerkleNode{
			{Path: []uint32{0, 1}, Hash: []byte("node-hash")},
		},
	}
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatalf("marshal CompareRequest: %v", err)
	}
	decoded := &cfg.CompareRequest{}
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal CompareRequest: %v", err)
	}
	if len(decoded.GetNodes()) != 1 {
		t.Fatalf("expected 1 node, got %d", len(decoded.GetNodes()))
	}
}

// TestHubRoundTrip verifies that a BinaryInfo message survives marshal/unmarshal.
func TestHubRoundTrip(t *testing.T) {
	original := &hub.BinaryInfo{
		FunctionId:  []byte("func-001"),
		Hash:        []byte("binary-hash"),
		FileName:    []byte("handler"),
		LogicalName: []byte("my-function"),
	}
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatalf("marshal BinaryInfo: %v", err)
	}
	decoded := &hub.BinaryInfo{}
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal BinaryInfo: %v", err)
	}
	if string(decoded.GetLogicalName()) != "my-function" {
		t.Errorf("logical name mismatch")
	}
}

// TestFunctionRoundTrip verifies that FunctionRequest, FunctionResponse, and
// FunctionError messages survive marshal/unmarshal.
func TestFunctionRoundTrip(t *testing.T) {
	req := &function.FunctionRequest{
		FunctionName: []byte("compute"),
		Payload:      []byte("input-data"),
	}
	data, err := proto.Marshal(req)
	if err != nil {
		t.Fatalf("marshal FunctionRequest: %v", err)
	}
	decodedReq := &function.FunctionRequest{}
	if err := proto.Unmarshal(data, decodedReq); err != nil {
		t.Fatalf("unmarshal FunctionRequest: %v", err)
	}
	if string(decodedReq.GetFunctionName()) != "compute" {
		t.Errorf("function name mismatch")
	}

	resp := &function.FunctionResponse{
		Payload: []byte("output-data"),
	}
	data, err = proto.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal FunctionResponse: %v", err)
	}
	decodedResp := &function.FunctionResponse{}
	if err := proto.Unmarshal(data, decodedResp); err != nil {
		t.Fatalf("unmarshal FunctionResponse: %v", err)
	}
	if string(decodedResp.GetPayload()) != "output-data" {
		t.Errorf("response payload mismatch")
	}

	funcErr := &function.FunctionError{
		Code:    5,
		Message: "not found",
		Details: []byte("extra-info"),
	}
	data, err = proto.Marshal(funcErr)
	if err != nil {
		t.Fatalf("marshal FunctionError: %v", err)
	}
	decodedErr := &function.FunctionError{}
	if err := proto.Unmarshal(data, decodedErr); err != nil {
		t.Fatalf("unmarshal FunctionError: %v", err)
	}
	if decodedErr.GetCode() != 5 {
		t.Errorf("error code mismatch")
	}
	if decodedErr.GetMessage() != "not found" {
		t.Errorf("error message mismatch")
	}
}
