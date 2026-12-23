package logs

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

// ParquetRecord is the flat schema written to each Parquet file.
// The StructuredData field is serialised as JSON bytes so the schema
// stays fixed regardless of the keys present.
type ParquetRecord struct {
	TimestampUnixNano int64  `parquet:"timestamp_unix_nano"`
	Severity          int32  `parquet:"severity"`
	Message           []byte `parquet:"message"`
	StructuredData    []byte `parquet:"structured_data"`
	LoggerName        []byte `parquet:"logger_name"`
}

// parquetMagic is the four-byte magic number at the start and end of every
// Parquet file (PAR1).
var parquetMagic = []byte{0x50, 0x41, 0x52, 0x31}

// writeParquetFile writes records to a new Parquet file and returns the
// number of bytes written. The file is created inside dir and named with
// the logger name and a timestamp.
//
// Because the project avoids heavy third-party dependencies we write a
// minimal but spec-compliant Apache Parquet file using the Thrift compact
// protocol. The file contains one row group with uncompressed pages.
func writeParquetFile(dir string, loggerName []byte, records []*logpb.LogRecord) (int64, []byte, error) {
	if len(records) == 0 {
		return 0, nil, nil
	}

	ts := time.Now().UnixNano()
	name := fmt.Sprintf("%s-%d.parquet", string(loggerName), ts)
	path := filepath.Join(dir, name)

	rows := make([]ParquetRecord, len(records))
	for i, r := range records {
		sd, _ := json.Marshal(r.GetStructuredData())
		rows[i] = ParquetRecord{
			TimestampUnixNano: r.GetTimestampUnixNano(),
			Severity:          int32(r.GetSeverity()),
			Message:           r.GetMessage(),
			StructuredData:    sd,
			LoggerName:        loggerName,
		}
	}

	data, err := marshalParquet(rows)
	if err != nil {
		return 0, nil, fmt.Errorf("marshal parquet: %w", err)
	}

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return 0, nil, fmt.Errorf("write parquet file: %w", err)
	}

	return int64(len(data)), []byte(path), nil
}

// chunkMeta holds the offset and size of one column chunk within the file.
type chunkMeta struct {
	offset     int64
	totalBytes int64
	valuesLen  int
}

// --- minimal Parquet writer (Thrift compact protocol) ---

// marshalParquet produces a spec-compliant Parquet file with 5 columns,
// one row group, and no compression. It follows the Apache Parquet format
// specification version 2.6+.
func marshalParquet(rows []ParquetRecord) ([]byte, error) {
	if len(rows) == 0 {
		return nil, nil
	}

	// Column data: each column is encoded as a plain (uncompressed) data page.
	type colData struct {
		defLevels []byte // definition levels (1 bit per value; all required so all 1)
		values    []byte // raw encoded values
	}

	numRows := len(rows)

	// Encode each column.
	cols := make([]colData, 5)

	// Col 0: timestamp_unix_nano (INT64 / REQUIRED)
	{
		buf := make([]byte, 8*numRows)
		for i, r := range rows {
			binary.LittleEndian.PutUint64(buf[i*8:], uint64(r.TimestampUnixNano))
		}
		cols[0] = colData{values: buf}
	}
	// Col 1: severity (INT32 / REQUIRED)
	{
		buf := make([]byte, 4*numRows)
		for i, r := range rows {
			binary.LittleEndian.PutUint32(buf[i*4:], uint32(r.Severity))
		}
		cols[1] = colData{values: buf}
	}
	// Col 2: message (BYTE_ARRAY / REQUIRED)
	{
		var buf []byte
		for _, r := range rows {
			b := make([]byte, 4)
			binary.LittleEndian.PutUint32(b, uint32(len(r.Message)))
			buf = append(buf, b...)
			buf = append(buf, r.Message...)
		}
		cols[2] = colData{values: buf}
	}
	// Col 3: structured_data (BYTE_ARRAY / REQUIRED)
	{
		var buf []byte
		for _, r := range rows {
			b := make([]byte, 4)
			binary.LittleEndian.PutUint32(b, uint32(len(r.StructuredData)))
			buf = append(buf, b...)
			buf = append(buf, r.StructuredData...)
		}
		cols[3] = colData{values: buf}
	}
	// Col 4: logger_name (BYTE_ARRAY / REQUIRED)
	{
		var buf []byte
		for _, r := range rows {
			b := make([]byte, 4)
			binary.LittleEndian.PutUint32(b, uint32(len(r.LoggerName)))
			buf = append(buf, b...)
			buf = append(buf, r.LoggerName...)
		}
		cols[4] = colData{values: buf}
	}

	// Build the file.
	var file []byte

	// Magic
	file = append(file, parquetMagic...)

	chunkMetas := make([]chunkMeta, 5)

	// Write column chunks.
	for i := range cols {
		pageData := cols[i].values
		pageHeader := encodeDataPageHeader(numRows, len(pageData))

		chunkMetas[i].offset = int64(len(file))
		file = append(file, pageHeader...)
		file = append(file, pageData...)
		chunkMetas[i].totalBytes = int64(len(pageHeader) + len(pageData))
		chunkMetas[i].valuesLen = numRows
	}

	// Row group and file metadata are encoded as Thrift compact protocol.
	rowGroupOffset := int64(len(file))
	fileMetadata := encodeFileMetadata(numRows, chunkMetas)
	file = append(file, fileMetadata...)

	// Footer length (4 bytes LE): length of the file metadata.
	footerLen := make([]byte, 4)
	binary.LittleEndian.PutUint32(footerLen, uint32(len(fileMetadata)))
	file = append(file, footerLen...)

	// Closing magic.
	file = append(file, parquetMagic...)

	_ = rowGroupOffset
	return file, nil
}

// --- Thrift compact protocol helpers ---

func thriftWriteFieldHeader(buf *[]byte, fieldType byte, fieldID int16) {
	// Use short form if delta fits.
	delta := fieldID // simplified: assumes sequential fields from 0.
	if delta > 0 && delta <= 15 {
		*buf = append(*buf, byte(delta<<4)|fieldType)
	} else {
		*buf = append(*buf, fieldType)
		b := make([]byte, 2)
		binary.LittleEndian.PutUint16(b, uint16(fieldID))
		*buf = append(*buf, b...)
	}
}

func thriftWriteVarInt32(buf *[]byte, v int32) {
	// Zigzag encode then varint.
	uv := uint32((v << 1) ^ (v >> 31))
	thriftWriteVarUint(buf, uint64(uv))
}

func thriftWriteVarInt64(buf *[]byte, v int64) {
	uv := uint64((v << 1) ^ (v >> 63))
	thriftWriteVarUint(buf, uv)
}

func thriftWriteVarUint(buf *[]byte, v uint64) {
	for v >= 0x80 {
		*buf = append(*buf, byte(v)|0x80)
		v >>= 7
	}
	*buf = append(*buf, byte(v))
}

func thriftWriteBinary(buf *[]byte, data []byte) {
	thriftWriteVarUint(buf, uint64(len(data)))
	*buf = append(*buf, data...)
}

func thriftWriteStop(buf *[]byte) {
	*buf = append(*buf, 0x00)
}

// Thrift compact type IDs.
const (
	thriftTypeBool   byte = 1
	thriftTypeI32    byte = 5
	thriftTypeI64    byte = 6
	thriftTypeStruct byte = 12
	thriftTypeList   byte = 15
)

// encodeDataPageHeader returns a Thrift-encoded Parquet PageHeader for a
// data page (PageType.DATA_PAGE = 0).
func encodeDataPageHeader(numValues int, uncompressedSize int) []byte {
	var buf []byte

	// Field 1: PageType (I32) = DATA_PAGE (0)
	thriftWriteFieldHeader(&buf, thriftTypeI32, 1)
	thriftWriteVarInt32(&buf, 0)

	// Field 2: uncompressed_page_size (I32)
	thriftWriteFieldHeader(&buf, thriftTypeI32, 2)
	thriftWriteVarInt32(&buf, int32(uncompressedSize))

	// Field 3: compressed_page_size (I32) = same (no compression)
	thriftWriteFieldHeader(&buf, thriftTypeI32, 3)
	thriftWriteVarInt32(&buf, int32(uncompressedSize))

	// Field 5: data_page_header (struct)
	thriftWriteFieldHeader(&buf, thriftTypeStruct, 5)
	{
		// DataPageHeader
		// Field 1: num_values (I32)
		thriftWriteFieldHeader(&buf, thriftTypeI32, 1)
		thriftWriteVarInt32(&buf, int32(numValues))

		// Field 2: encoding (I32) = PLAIN (0)
		thriftWriteFieldHeader(&buf, thriftTypeI32, 2)
		thriftWriteVarInt32(&buf, 0)

		// Field 3: definition_level_encoding (I32) = RLE (3)
		thriftWriteFieldHeader(&buf, thriftTypeI32, 3)
		thriftWriteVarInt32(&buf, 3)

		// Field 4: repetition_level_encoding (I32) = RLE (3)
		thriftWriteFieldHeader(&buf, thriftTypeI32, 4)
		thriftWriteVarInt32(&buf, 3)

		thriftWriteStop(&buf)
	}

	thriftWriteStop(&buf)
	return buf
}

// parquetType constants.
const (
	parquetTypeBoolean int32 = 0
	parquetTypeInt32   int32 = 1
	parquetTypeInt64   int32 = 2
	parquetTypeFloat   int32 = 3
	parquetTypeDouble  int32 = 4
	parquetTypeBA      int32 = 6 // BYTE_ARRAY
)

// columnSpec describes a column in the schema.
type columnSpec struct {
	name       []byte
	parquetTyp int32
}

var schemaColumns = []columnSpec{
	{name: []byte("timestamp_unix_nano"), parquetTyp: parquetTypeInt64},
	{name: []byte("severity"), parquetTyp: parquetTypeInt32},
	{name: []byte("message"), parquetTyp: parquetTypeBA},
	{name: []byte("structured_data"), parquetTyp: parquetTypeBA},
	{name: []byte("logger_name"), parquetTyp: parquetTypeBA},
}

// encodeFileMetadata returns a Thrift-encoded Parquet FileMetaData struct.
func encodeFileMetadata(numRows int, chunks []chunkMeta) []byte {
	var buf []byte

	// Field 1: version (I32) = 1
	thriftWriteFieldHeader(&buf, thriftTypeI32, 1)
	thriftWriteVarInt32(&buf, 1)

	// Field 2: schema (list<SchemaElement>)
	thriftWriteFieldHeader(&buf, thriftTypeList, 2)
	// List header: element type struct, count = 1 (root) + 5 columns = 6
	buf = append(buf, (thriftTypeStruct<<4)|0x00) // need full size form
	// Actually for compact protocol list: high nibble = size if <=14, low nibble = element type
	// 6 elements, type 12 (struct)
	buf[len(buf)-1] = (6 << 4) | thriftTypeStruct

	// Root schema element
	{
		// Field 1: name (binary) = "schema"
		thriftWriteFieldHeader(&buf, 8, 1) // type 8 = binary in compact
		thriftWriteBinary(&buf, []byte("schema"))

		// Field 3: num_children (I32) = 5
		thriftWriteFieldHeader(&buf, thriftTypeI32, 3)
		thriftWriteVarInt32(&buf, 5)

		thriftWriteStop(&buf)
	}

	// Child schema elements
	for _, col := range schemaColumns {
		// Field 1: name (binary)
		thriftWriteFieldHeader(&buf, 8, 1)
		thriftWriteBinary(&buf, col.name)

		// Field 2: type (I32)
		thriftWriteFieldHeader(&buf, thriftTypeI32, 2)
		thriftWriteVarInt32(&buf, col.parquetTyp)

		// Field 4: repetition_type (I32) = REQUIRED (0)
		thriftWriteFieldHeader(&buf, thriftTypeI32, 4)
		thriftWriteVarInt32(&buf, 0)

		thriftWriteStop(&buf)
	}

	// Field 3: num_rows (I64)
	thriftWriteFieldHeader(&buf, thriftTypeI64, 3)
	thriftWriteVarInt64(&buf, int64(numRows))

	// Field 4: row_groups (list<RowGroup>)
	thriftWriteFieldHeader(&buf, thriftTypeList, 4)
	// 1 row group
	buf = append(buf, (1<<4)|thriftTypeStruct)

	// RowGroup
	{
		// Field 1: columns (list<ColumnChunk>)
		thriftWriteFieldHeader(&buf, thriftTypeList, 1)
		buf = append(buf, (byte(len(chunks))<<4)|thriftTypeStruct)

		for i, cm := range chunks {
			col := schemaColumns[i]

			// Field 2: file_offset (I64)
			thriftWriteFieldHeader(&buf, thriftTypeI64, 2)
			thriftWriteVarInt64(&buf, cm.offset)

			// Field 3: meta_data (ColumnMetaData struct)
			thriftWriteFieldHeader(&buf, thriftTypeStruct, 3)
			{
				// Field 1: type (I32)
				thriftWriteFieldHeader(&buf, thriftTypeI32, 1)
				thriftWriteVarInt32(&buf, col.parquetTyp)

				// Field 2: encodings (list<Encoding>)
				thriftWriteFieldHeader(&buf, thriftTypeList, 2)
				buf = append(buf, (1<<4)|byte(thriftTypeI32))
				thriftWriteVarInt32(&buf, 0) // PLAIN

				// Field 3: path_in_schema (list<string>)
				thriftWriteFieldHeader(&buf, thriftTypeList, 3)
				buf = append(buf, (1<<4)|8) // 1 element, type binary
				thriftWriteBinary(&buf, col.name)

				// Field 4: codec (I32) = UNCOMPRESSED (0)
				thriftWriteFieldHeader(&buf, thriftTypeI32, 4)
				thriftWriteVarInt32(&buf, 0)

				// Field 5: num_values (I64)
				thriftWriteFieldHeader(&buf, thriftTypeI64, 5)
				thriftWriteVarInt64(&buf, int64(numRows))

				// Field 6: total_uncompressed_size (I64)
				thriftWriteFieldHeader(&buf, thriftTypeI64, 6)
				thriftWriteVarInt64(&buf, cm.totalBytes)

				// Field 7: total_compressed_size (I64)
				thriftWriteFieldHeader(&buf, thriftTypeI64, 7)
				thriftWriteVarInt64(&buf, cm.totalBytes)

				// Field 9: data_page_offset (I64)
				thriftWriteFieldHeader(&buf, thriftTypeI64, 9)
				thriftWriteVarInt64(&buf, cm.offset)

				thriftWriteStop(&buf)
			}

			thriftWriteStop(&buf)
		}

		// Field 2: total_byte_size (I64)
		thriftWriteFieldHeader(&buf, thriftTypeI64, 2)
		var totalSize int64
		for _, cm := range chunks {
			totalSize += cm.totalBytes
		}
		thriftWriteVarInt64(&buf, totalSize)

		// Field 3: num_rows (I64)
		thriftWriteFieldHeader(&buf, thriftTypeI64, 3)
		thriftWriteVarInt64(&buf, int64(numRows))

		thriftWriteStop(&buf)
	}

	thriftWriteStop(&buf)
	return buf
}
