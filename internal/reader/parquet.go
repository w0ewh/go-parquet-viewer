package reader

import (
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/xitongsys/parquet-go-source/local"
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
	Name string
	Type string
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
