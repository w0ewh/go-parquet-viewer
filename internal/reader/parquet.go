package reader

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/xitongsys/parquet-go-source/local"
	"github.com/xitongsys/parquet-go/parquet"
	"github.com/xitongsys/parquet-go/reader"
	"github.com/xitongsys/parquet-go/source"
)

// ParquetReader wraps parquet file reading functionality
type ParquetReader struct {
	filePath   string
	fileReader source.ParquetFile
	reader     *reader.ParquetReader
	NumRows    int64
	NumColumns int
	Schema     []SchemaField
}

// SchemaField represents a field in the parquet schema
type SchemaField struct {
	Name          string
	Type          string // Physical type (e.g., "INT64", "BYTE_ARRAY")
	ConvertedType string // Logical type (e.g., "TIMESTAMP_MILLIS", "DATE")
	IsTimestamp   bool   // True if this is a timestamp column
	IsDate        bool   // True if this is a date column
}

// NewParquetReader creates a new parquet reader
func NewParquetReader(filePath string) (*ParquetReader, error) {
	fr, err := local.NewLocalFileReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}

	pr, err := reader.NewParquetReader(fr, nil, 4)
	if err != nil {
		fr.Close()
		return nil, fmt.Errorf("failed to create parquet reader: %w", err)
	}

	// Extract schema information
	schema := extractSchema(pr)

	return &ParquetReader{
		filePath:   filePath,
		fileReader: fr,
		reader:     pr,
		NumRows:    pr.GetNumRows(),
		NumColumns: len(schema),
		Schema:     schema,
	}, nil
}

// extractSchema extracts schema fields from the parquet reader
func extractSchema(pr *reader.ParquetReader) []SchemaField {
	schemaHandler := pr.SchemaHandler
	fields := []SchemaField{}

	for _, item := range schemaHandler.SchemaElements {
		if item.GetNumChildren() == 0 { // Leaf nodes only
			field := SchemaField{
				Name: item.GetName(),
				Type: item.GetType().String(),
			}

			// Detect date/time columns using ConvertedType (legacy)
			if item.IsSetConvertedType() {
				ct := item.GetConvertedType()
				field.ConvertedType = ct.String()

				switch ct {
				case parquet.ConvertedType_TIMESTAMP_MILLIS,
					parquet.ConvertedType_TIMESTAMP_MICROS:
					field.IsTimestamp = true
				case parquet.ConvertedType_DATE:
					field.IsDate = true
				}
			}

			// Detect date/time columns using LogicalType (modern)
			if lt := item.GetLogicalType(); lt != nil {
				if lt.IsSetTIMESTAMP() {
					field.IsTimestamp = true
					if field.ConvertedType == "" {
						field.ConvertedType = "TIMESTAMP"
					}
				} else if lt.IsSetDATE() {
					field.IsDate = true
					if field.ConvertedType == "" {
						field.ConvertedType = "DATE"
					}
				} else if lt.IsSetTIME() {
					field.IsTimestamp = true
					if field.ConvertedType == "" {
						field.ConvertedType = "TIME"
					}
				}
			}

			// INT96 is legacy Hive/Spark timestamp format
			if item.GetType() == parquet.Type_INT96 {
				field.IsTimestamp = true
				if field.ConvertedType == "" {
					field.ConvertedType = "INT96_TIMESTAMP"
				}
			}

			fields = append(fields, field)
		}
	}

	return fields
}

// ReadRows reads a chunk of rows starting from offset
func (pr *ParquetReader) ReadRows(offset, limit int64) ([]map[string]any, error) {
	if offset >= pr.NumRows {
		return []map[string]any{}, nil
	}

	// Calculate actual number of rows to read
	remaining := pr.NumRows - offset
	if limit > remaining {
		limit = remaining
	}

	// Create a fresh reader for this read operation to ensure we start from the beginning
	fr, err := local.NewLocalFileReader(pr.filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer fr.Close()

	tempReader, err := reader.NewParquetReader(fr, nil, 4)
	if err != nil {
		return nil, fmt.Errorf("failed to create parquet reader: %w", err)
	}
	defer tempReader.ReadStop()

	// Read all rows up to offset + limit (ReadByNumber reads from the beginning)
	totalToRead := int(offset + limit)
	interfaces, err := tempReader.ReadByNumber(totalToRead)
	if err != nil {
		return nil, fmt.Errorf("error reading rows: %w", err)
	}

	// Only process the rows from offset onwards
	startIdx := int(offset)
	if startIdx >= len(interfaces) {
		return []map[string]any{}, nil
	}

	rows := make([]map[string]any, 0, len(interfaces)-startIdx)
	for _, iface := range interfaces[startIdx:] {
		rowMap := make(map[string]any)

		// Use reflection to convert struct to map
		if iface != nil {
			val := reflect.ValueOf(iface)
			typ := val.Type()

			// Iterate through struct fields
			for j := 0; j < val.NumField(); j++ {
				field := typ.Field(j)
				fieldValue := val.Field(j)

				// Get the parquet field name from the struct tag
				parquetTag := field.Tag.Get("parquet")
				fieldName := field.Name

				// Parse the parquet tag to get the name
				if parquetTag != "" {
					parts := strings.SplitSeq(parquetTag, ",")
					for part := range parts {
						part = strings.TrimSpace(part)
						if after, ok := strings.CutPrefix(part, "name="); ok {
							fieldName = after
							break
						}
					}
				}

				// Dereference pointers to get actual values
				actualValue := fieldValue
				for actualValue.Kind() == reflect.Ptr {
					if actualValue.IsNil() {
						actualValue = reflect.Value{}
						break
					}
					actualValue = actualValue.Elem()
				}

				// Get the interface value
				var value any
				if actualValue.IsValid() {
					value = actualValue.Interface()
					// Convert byte arrays to strings
					if byteSlice, ok := value.([]byte); ok {
						value = string(byteSlice)
					}
				} else {
					value = nil
				}

				rowMap[fieldName] = value
			}
		}

		rows = append(rows, rowMap)
	}

	return rows, nil
}

// ReadAllRows reads all rows from the parquet file into memory
func (pr *ParquetReader) ReadAllRows() ([]map[string]any, error) {
	return pr.ReadRows(0, pr.NumRows)
}

// FormatValue formats a value based on its schema field type
// Handles date/time conversion to UTC format
func FormatValue(field SchemaField, value any) string {
	if value == nil {
		return ""
	}

	// Handle timestamps
	if field.IsTimestamp {
		switch field.ConvertedType {
		case "TIMESTAMP_MILLIS":
			if v, ok := value.(int64); ok {
				sec := v / 1000
				nsec := (v % 1000) * 1000000
				return time.Unix(sec, nsec).UTC().Format(time.RFC3339)
			}
		case "TIMESTAMP_MICROS":
			if v, ok := value.(int64); ok {
				sec := v / 1000000
				nsec := (v % 1000000) * 1000
				return time.Unix(sec, nsec).UTC().Format(time.RFC3339)
			}
		case "INT96_TIMESTAMP":
			// INT96: 12 bytes = 8 bytes nanoseconds of day + 4 bytes Julian day number
			if bytes, ok := value.([]byte); ok && len(bytes) == 12 {
				// Convert bytes to nanoseconds and Julian day
				nanos := int64(bytes[0]) | int64(bytes[1])<<8 | int64(bytes[2])<<16 |
					int64(bytes[3])<<24 | int64(bytes[4])<<32 | int64(bytes[5])<<40 |
					int64(bytes[6])<<48 | int64(bytes[7])<<56
				julianDay := int64(bytes[8]) | int64(bytes[9])<<8 |
					int64(bytes[10])<<16 | int64(bytes[11])<<24

				// Convert Julian day to Unix timestamp (Jan 1, 1970 = Julian day 2440588)
				unixDay := julianDay - 2440588
				unixSec := unixDay * 86400
				unixNsec := nanos

				return time.Unix(unixSec, unixNsec).UTC().Format(time.RFC3339)
			}
		case "TIME", "TIME_MILLIS":
			if v, ok := value.(int32); ok {
				// Time in milliseconds since midnight
				sec := int64(v) / 1000
				nsec := (int64(v) % 1000) * 1000000
				return time.Unix(sec, nsec).UTC().Format("15:04:05.000")
			}
		case "TIME_MICROS":
			if v, ok := value.(int64); ok {
				// Time in microseconds since midnight
				sec := v / 1000000
				nsec := (v % 1000000) * 1000
				return time.Unix(sec, nsec).UTC().Format("15:04:05.000000")
			}
		case "TIMESTAMP":
			// Generic timestamp - try int64 first
			if v, ok := value.(int64); ok {
				// Assume milliseconds if > year 3000 in seconds
				if v > 32503680000 {
					sec := v / 1000
					nsec := (v % 1000) * 1000000
					return time.Unix(sec, nsec).UTC().Format(time.RFC3339)
				}
				return time.Unix(v, 0).UTC().Format(time.RFC3339)
			}
		}
	}

	// Handle dates
	if field.IsDate {
		if v, ok := value.(int32); ok {
			// Date is days since Unix epoch
			unixSec := int64(v) * 86400
			return time.Unix(unixSec, 0).UTC().Format("2006-01-02")
		}
	}

	// Default formatting
	return fmt.Sprintf("%v", value)
}

// Close closes the parquet reader and file
func (pr *ParquetReader) Close() error {
	pr.reader.ReadStop()
	return pr.fileReader.Close()
}

// GetFileInfo returns basic file information
func (pr *ParquetReader) GetFileInfo() (string, error) {
	fileInfo, err := os.Stat(pr.filePath)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("File: %s | Size: %d bytes | Rows: %d | Columns: %d",
		fileInfo.Name(), fileInfo.Size(), pr.NumRows, pr.NumColumns), nil
}
