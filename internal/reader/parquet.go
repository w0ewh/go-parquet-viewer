package reader

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/xitongsys/parquet-go-source/local"
	"github.com/xitongsys/parquet-go/parquet"
	"github.com/xitongsys/parquet-go/reader"
	"github.com/xitongsys/parquet-go/source"
)

type ConvertedType string

const (
	ConvertedType_TIMESTAMP        ConvertedType = "TIMESTAMP"
	ConvertedType_TIMESTAMP_MILLIS ConvertedType = "TIMESTAMP_MILLIS"
	ConvertedType_TIMESTAMP_MICROS ConvertedType = "TIMESTAMP_MICROS"
	ConvertedType_DATE             ConvertedType = "DATE"
	ConvertedType_TIME             ConvertedType = "TIME"
	ConvertedType_TIME_MILLIS      ConvertedType = "TIME_MILLIS"
	ConvertedType_TIME_MICROS      ConvertedType = "TIME_MICROS"
	ConvertedType_INT96_TIMESTAMP  ConvertedType = "INT96_TIMESTAMP"
)

// ParquetReader wraps parquet file reading functionality
type ParquetReader struct {
	filePath   string
	fileReader source.ParquetFile
	reader     *reader.ParquetReader
	NumRows    int64
	NumColumns int
	Schema     []SchemaField
	schemaMap  map[string]SchemaField // Map of internal column names to schema fields for quick lookup
}

// SchemaField represents a field in the parquet schema
type SchemaField struct {
	Name          string        // Display name (decoded, e.g. "Trip ID")
	InName        string        // Internal/encoded name used as map key (e.g. "Trip32ID")
	Type          parquet.Type  // Physical type (e.g., "INT64", "BYTE_ARRAY")
	ConvertedType ConvertedType // Logical type (e.g., "TIMESTAMP_MILLIS", "DATE")
}

// decodeColumnName reverses parquet-go's StringToVariableName encoding:
// digit sequences surrounded by non-digit characters are replaced with the
// corresponding ASCII character when they map to a printable non-alphanumeric char.
// e.g. "Trip32ID" → "Trip ID", "A45B" → "A-B".
func decodeColumnName(name string) string {
	var result strings.Builder
	i := 0
	for i < len(name) {
		if name[i] >= '0' && name[i] <= '9' {
			// Collect the full digit run
			j := i
			for j < len(name) && name[j] >= '0' && name[j] <= '9' {
				j++
			}
			digits := name[i:j]
			// Only decode when the run is preceded AND followed by a non-digit
			// character (i.e. it's embedded, not a trailing/leading numeric literal).
			precededByNonDigit := i > 0
			followedByNonDigit := j < len(name)
			if precededByNonDigit && followedByNonDigit {
				code, err := strconv.Atoi(digits)
				if err == nil && code >= 32 && code <= 126 {
					c := byte(code)
					isAlphanumOrUnderscore := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
						(c >= '0' && c <= '9') || c == '_'
					if !isAlphanumOrUnderscore {
						result.WriteByte(c)
						i = j
						continue
					}
				}
			}
			result.WriteString(digits)
			i = j
		} else {
			result.WriteByte(name[i])
			i++
		}
	}
	return result.String()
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
	schema, schemaMap := extractSchema(pr)

	return &ParquetReader{
		filePath:   filePath,
		fileReader: fr,
		reader:     pr,
		NumRows:    pr.GetNumRows(),
		NumColumns: len(schema),
		Schema:     schema,
		schemaMap:  schemaMap,
	}, nil
}

// extractSchema extracts schema fields from the parquet reader
func extractSchema(pr *reader.ParquetReader) ([]SchemaField, map[string]SchemaField) {
	schemaHandler := pr.SchemaHandler
	fields := []SchemaField{}
	schemaMap := make(map[string]SchemaField)

	for _, item := range schemaHandler.SchemaElements {
		if item.GetNumChildren() == 0 { // Leaf nodes only
			field := SchemaField{
				Name:   decodeColumnName(item.GetName()),
				InName: item.GetName(),
				Type:   item.GetType(),
			}

			// Detect date/time columns using LogicalType
			if lt := item.GetLogicalType(); lt != nil {
				if lt.IsSetTIMESTAMP() {
					switch field.Type {
					case parquet.Type_INT96:
						field.ConvertedType = ConvertedType_INT96_TIMESTAMP
					default:
						// Determine millis vs micros from the timestamp unit
						ts := lt.TIMESTAMP
						if ts != nil && ts.Unit != nil {
							if ts.Unit.IsSetMILLIS() {
								field.ConvertedType = ConvertedType_TIMESTAMP_MILLIS
							} else if ts.Unit.IsSetMICROS() {
								field.ConvertedType = ConvertedType_TIMESTAMP_MICROS
							} else {
								field.ConvertedType = ConvertedType_TIMESTAMP
							}
						} else {
							field.ConvertedType = ConvertedType_TIMESTAMP
						}
					}
				} else if lt.IsSetDATE() {
					field.ConvertedType = ConvertedType_DATE
				} else if lt.IsSetTIME() {
					field.ConvertedType = ConvertedType_TIME
				}
			}
			// Fall back to ConvertedType (legacy metadata) when LogicalType is absent
			if field.ConvertedType == "" {
				switch item.GetConvertedType() {
				case parquet.ConvertedType_TIMESTAMP_MILLIS:
					field.ConvertedType = ConvertedType_TIMESTAMP_MILLIS
				case parquet.ConvertedType_TIMESTAMP_MICROS:
					field.ConvertedType = ConvertedType_TIMESTAMP_MICROS
				case parquet.ConvertedType_DATE:
					field.ConvertedType = ConvertedType_DATE
				case parquet.ConvertedType_TIME_MILLIS:
					field.ConvertedType = ConvertedType_TIME_MILLIS
				case parquet.ConvertedType_TIME_MICROS:
					field.ConvertedType = ConvertedType_TIME_MICROS
				}

				if field.Type == parquet.Type_INT96 {
					field.ConvertedType = ConvertedType_INT96_TIMESTAMP
				}
			}

			fields = append(fields, field)
			schemaMap[field.Name] = field
		}
	}

	return fields, schemaMap
}

// ReadRows reads a chunk of rows starting from offset
func (pr *ParquetReader) ReadRows(offset, limit int64) ([]map[string]string, error) {
	if offset >= pr.NumRows {
		return []map[string]string{}, nil
	}

	// Calculate actual number of rows to read
	remaining := pr.NumRows - offset
	if limit > remaining {
		limit = remaining
	}

	// Create a fresh reader for this read operation to ensure we start from the beginning
	tempReader, err := reader.NewParquetReader(pr.fileReader, nil, 4)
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
		return []map[string]string{}, nil
	}

	rows := make([]map[string]string, 0, len(interfaces)-startIdx)
	for _, iface := range interfaces[startIdx:] {
		rowMap := make(map[string]string)

		// Use reflection to convert struct to map
		if iface != nil {
			val := reflect.ValueOf(iface)
			typ := val.Type()

			// Iterate through struct fields
			for j := 0; j < val.NumField(); j++ {
				field := typ.Field(j)
				fieldName := field.Name
				fieldValue := val.Field(j)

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

				rowMap[fieldName] = FormatValue(pr.schemaMap[fieldName], value)
			}
		}

		rows = append(rows, rowMap)
	}

	return rows, nil
}

// ReadAllRows reads all rows from the parquet file into memory
func (pr *ParquetReader) ReadAllRows() ([]map[string]string, error) {
	return pr.ReadRows(0, pr.NumRows)
}

// FormatValue formats a value based on its schema field type
// Handles date/time conversion to UTC format
func FormatValue(field SchemaField, value any) string {
	if value == nil {
		return ""
	}

	// Handle timestamps
	switch field.ConvertedType {
	case ConvertedType_TIMESTAMP_MILLIS:
		if v, ok := value.(int64); ok {
			sec := v / 1000
			nsec := (v % 1000) * 1000000
			return time.Unix(sec, nsec).UTC().Format(time.RFC3339)
		}
	case ConvertedType_TIMESTAMP_MICROS:
		if v, ok := value.(int64); ok {
			sec := v / 1000000
			nsec := (v % 1000000) * 1000
			return time.Unix(sec, nsec).UTC().Format(time.RFC3339)
		}
	case ConvertedType_INT96_TIMESTAMP:
		// INT96: 12 bytes = 8 bytes nanoseconds of day + 4 bytes Julian day number.
		// ReadRows converts []byte to string, so accept both types.
		var int96Bytes []byte
		switch v := value.(type) {
		case []byte:
			int96Bytes = v
		case string:
			int96Bytes = []byte(v)
		}
		if len(int96Bytes) == 12 {
			bytes := int96Bytes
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
	case ConvertedType_TIME:
		if v, ok := value.(int32); ok {
			// Time in milliseconds since midnight
			sec := int64(v) / 1000
			nsec := (int64(v) % 1000) * 1000000
			return time.Unix(sec, nsec).UTC().Format("15:04:05.000")
		}
	case ConvertedType_TIME_MICROS:
		if v, ok := value.(int64); ok {
			// Time in microseconds since midnight
			sec := v / 1000000
			nsec := (v % 1000000) * 1000
			return time.Unix(sec, nsec).UTC().Format("15:04:05.000000")
		}
	case ConvertedType_TIMESTAMP:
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
	case ConvertedType_DATE:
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
