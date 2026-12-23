package stats

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	pb "github.com/asymmetric-effort/zombie/proto/stats"
	"github.com/parquet-go/parquet-go"
)

// StatsRecord is the schema for one row in a Parquet file. It supports all
// typed values from the StatsValue oneof.
type StatsRecord struct {
	Timestamp   int64   `parquet:"timestamp,snappy"`
	Namespace   string  `parquet:"namespace,snappy,dict"`
	Key         string  `parquet:"key,snappy,dict"`
	Healthy     bool    `parquet:"healthy"`
	Heartbeat   uint64  `parquet:"heartbeat"`
	ValueType   string  `parquet:"value_type,snappy,dict"`
	Int32Value  int32   `parquet:"int32_value"`
	Int64Value  int64   `parquet:"int64_value"`
	Uint32Value uint32  `parquet:"uint32_value"`
	Uint64Value uint64  `parquet:"uint64_value"`
	FloatValue  float32 `parquet:"float_value"`
	DoubleValue float64 `parquet:"double_value"`
	BoolValue   bool    `parquet:"bool_value"`
}

const maxRowsPerFile = 10000

// ParquetWriter writes stats records for a single namespace to Parquet files.
type ParquetWriter struct {
	mu           sync.Mutex
	namespace    []byte
	dataDir      []byte
	writer       *parquet.GenericWriter[StatsRecord]
	file         *os.File
	currentRows  int
	filesWritten atomic.Int64
	bytesWritten atomic.Int64
}

// NewParquetWriter creates a ParquetWriter for the given namespace under dataDir.
func NewParquetWriter(dataDir []byte, namespace []byte) (*ParquetWriter, error) {
	nsDir := filepath.Join(string(dataDir), string(namespace))
	if err := os.MkdirAll(nsDir, 0o700); err != nil {
		return nil, fmt.Errorf("stats: create namespace dir: %w", err)
	}
	pw := &ParquetWriter{
		namespace: namespace,
		dataDir:   dataDir,
	}
	if err := pw.rotateFile(); err != nil {
		return nil, err
	}
	return pw, nil
}

// Write converts a StatsMessage to records and writes them to the current
// Parquet file. If the file exceeds maxRowsPerFile, it is rotated.
func (pw *ParquetWriter) Write(msg *pb.StatsMessage) error {
	pw.mu.Lock()
	defer pw.mu.Unlock()

	now := time.Now().UnixNano()
	ns := string(pw.namespace)

	records := messageToRecords(msg, now, ns)
	if len(records) == 0 {
		// Even if there are no entries, record the health/heartbeat.
		records = []StatsRecord{{
			Timestamp: now,
			Namespace: ns,
			Healthy:   msg.GetHealthy(),
			Heartbeat: msg.GetHeartbeat(),
			ValueType: "none",
		}}
	}

	for _, rec := range records {
		if _, err := pw.writer.Write([]StatsRecord{rec}); err != nil {
			return fmt.Errorf("stats: parquet write: %w", err)
		}
		pw.currentRows++
	}

	if pw.currentRows >= maxRowsPerFile {
		return pw.rotateFile()
	}
	return nil
}

// Flush flushes the current writer to disk.
func (pw *ParquetWriter) Flush() error {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	if pw.writer != nil {
		return pw.writer.Flush()
	}
	return nil
}

// Close closes the current writer and its underlying file.
func (pw *ParquetWriter) Close() error {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	return pw.closeWriter()
}

// FilesWritten returns the number of Parquet files completed.
func (pw *ParquetWriter) FilesWritten() int64 {
	return pw.filesWritten.Load()
}

// BytesWritten returns the total bytes written across all files.
func (pw *ParquetWriter) BytesWritten() int64 {
	return pw.bytesWritten.Load()
}

func (pw *ParquetWriter) closeWriter() error {
	if pw.writer != nil {
		if err := pw.writer.Close(); err != nil {
			return err
		}
		pw.writer = nil
	}
	if pw.file != nil {
		info, _ := pw.file.Stat()
		if info != nil {
			pw.bytesWritten.Add(info.Size())
		}
		if err := pw.file.Close(); err != nil {
			return err
		}
		pw.filesWritten.Add(1)
		pw.file = nil
	}
	return nil
}

func (pw *ParquetWriter) rotateFile() error {
	if err := pw.closeWriter(); err != nil {
		return err
	}
	nsDir := filepath.Join(string(pw.dataDir), string(pw.namespace))
	filename := fmt.Sprintf("stats-%d.parquet", time.Now().UnixNano())
	path := filepath.Join(nsDir, filename)
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("stats: create parquet file: %w", err)
	}
	pw.file = f
	pw.writer = parquet.NewGenericWriter[StatsRecord](f)
	pw.currentRows = 0
	return nil
}

func messageToRecords(msg *pb.StatsMessage, timestamp int64, namespace string) []StatsRecord {
	entries := msg.GetEntries()
	records := make([]StatsRecord, 0, len(entries))
	for _, entry := range entries {
		rec := StatsRecord{
			Timestamp: timestamp,
			Namespace: namespace,
			Key:       string(entry.GetKey()),
			Healthy:   msg.GetHealthy(),
			Heartbeat: msg.GetHeartbeat(),
		}
		if v := entry.GetValue(); v != nil {
			switch val := v.GetValue().(type) {
			case *pb.StatsValue_Int32Value:
				rec.ValueType = "int32"
				rec.Int32Value = val.Int32Value
			case *pb.StatsValue_Int64Value:
				rec.ValueType = "int64"
				rec.Int64Value = val.Int64Value
			case *pb.StatsValue_Uint32Value:
				rec.ValueType = "uint32"
				rec.Uint32Value = val.Uint32Value
			case *pb.StatsValue_Uint64Value:
				rec.ValueType = "uint64"
				rec.Uint64Value = val.Uint64Value
			case *pb.StatsValue_FloatValue:
				rec.ValueType = "float"
				rec.FloatValue = val.FloatValue
			case *pb.StatsValue_DoubleValue:
				rec.ValueType = "double"
				rec.DoubleValue = val.DoubleValue
			case *pb.StatsValue_BoolValue:
				rec.ValueType = "bool"
				rec.BoolValue = val.BoolValue
			default:
				rec.ValueType = "unknown"
			}
		}
		records = append(records, rec)
	}
	return records
}
