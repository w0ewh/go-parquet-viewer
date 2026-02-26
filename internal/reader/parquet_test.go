package reader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/xitongsys/parquet-go/parquet"
)

const testParquetFile = "../../data/example.parquet"

func TestNewParquetReader_Success(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)

	if pr != nil {
		defer pr.Close()

		assert.Equal(t, testParquetFile, pr.filePath)
		assert.NotNil(t, pr.fileReader)
		assert.NotNil(t, pr.reader)
		assert.Greater(t, pr.NumRows, int64(0), "should have at least one row")
		assert.Greater(t, pr.NumColumns, 0, "should have at least one column")
		assert.NotEmpty(t, pr.Schema, "schema should not be empty")
	}
}

func TestNewParquetReader_FileNotFound(t *testing.T) {
	pr, err := NewParquetReader("nonexistent.parquet")
	assert.Error(t, err)
	assert.Nil(t, pr)
	assert.Contains(t, err.Error(), "failed to open file")
}

func TestNewParquetReader_InvalidFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "invalid-*.parquet")
	assert.NoError(t, err)
	defer os.Remove(tmpFile.Name())

	_, err = tmpFile.WriteString("This is not a valid parquet file")
	assert.NoError(t, err)
	tmpFile.Close()

	pr, err := NewParquetReader(tmpFile.Name())
	assert.Error(t, err)
	assert.Nil(t, pr)
	assert.Contains(t, err.Error(), "failed to create parquet reader")
}

func TestParquetReader_ReadRows_Normal(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	limit := min(pr.NumRows, int64(5))

	rows, err := pr.ReadRows(0, limit)
	assert.NoError(t, err)
	assert.Equal(t, int(limit), len(rows))

	for i, row := range rows {
		assert.NotNil(t, row, "row %d should not be nil", i)
		assert.NotEmpty(t, row, "row %d should not be empty", i)
	}
}

func TestParquetReader_ReadRows_WithOffset(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	if pr.NumRows < 2 {
		t.Skip("Test requires at least 2 rows")
	}

	rows, err := pr.ReadRows(1, 2)
	assert.NoError(t, err)

	expectedRows := int64(2)
	if pr.NumRows < 3 {
		expectedRows = pr.NumRows - 1
	}

	assert.Equal(t, int(expectedRows), len(rows))
}

func TestParquetReader_ReadRows_OffsetExceedsNumRows(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	rows, err := pr.ReadRows(pr.NumRows+100, 10)
	assert.NoError(t, err)
	assert.Empty(t, rows)
}

func TestParquetReader_ReadRows_LimitExceedsRemaining(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	if pr.NumRows < 2 {
		t.Skip("Test requires at least 2 rows")
	}

	offset := pr.NumRows - 1
	rows, err := pr.ReadRows(offset, 100)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(rows), "should only read remaining rows")
}

func TestParquetReader_ReadRows_ZeroLimit(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	rows, err := pr.ReadRows(0, 0)
	assert.NoError(t, err)
	assert.Empty(t, rows)
}

func TestParquetReader_Close(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)

	err = pr.Close()
	assert.NoError(t, err)
}

func TestParquetReader_GetFileInfo(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	info, err := pr.GetFileInfo()
	assert.NoError(t, err)
	assert.NotEmpty(t, info)

	assert.Contains(t, info, "File:")
	assert.Contains(t, info, "Size:")
	assert.Contains(t, info, "Rows:")
	assert.Contains(t, info, "Columns:")
	assert.Contains(t, info, "example.parquet")
}

func TestParquetReader_GetFileInfo_AfterFileDeleted(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "temp.parquet")

	input, err := os.ReadFile(testParquetFile)
	assert.NoError(t, err)
	err = os.WriteFile(tmpFile, input, 0644)
	assert.NoError(t, err)

	pr, err := NewParquetReader(tmpFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	err = os.Remove(tmpFile)
	assert.NoError(t, err)

	info, err := pr.GetFileInfo()
	assert.Error(t, err)
	assert.Empty(t, info)
}

func TestParquetReader_Schema(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	assert.NotEmpty(t, pr.Schema, "schema should not be empty")

	for i, field := range pr.Schema {
		assert.NotEmpty(t, field.Name, "field %d should have a name", i)
		assert.NotEmpty(t, field.Type, "field %d should have a type", i)
	}

	assert.Equal(t, pr.NumColumns, len(pr.Schema))
}

func TestParquetReader_MultipleReads(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	if pr.NumRows < 4 {
		t.Skip("Test requires at least 4 rows")
	}

	rows1, err := pr.ReadRows(0, 2)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(rows1))

	rows2, err := pr.ReadRows(2, 2)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(rows2))

	assert.NotNil(t, rows1[0])
	assert.NotNil(t, rows2[0])
}

func TestSchemaField(t *testing.T) {
	field := SchemaField{
		Name: "test_field",
		Type: parquet.Type_INT32,
	}

	assert.Equal(t, "test_field", field.Name)
	assert.Equal(t, parquet.Type_INT32, field.Type)
}

func TestFormatValue_TimestampMillis(t *testing.T) {
	field := SchemaField{
		Name:          "timestamp",
		Type:          parquet.Type_INT64,
		ConvertedType: ConvertedType_TIMESTAMP_MILLIS,
	}

	// 1609459200000 = 2021-01-01T00:00:00Z in milliseconds
	value := int64(1609459200000)
	formatted := FormatValue(field, value)

	assert.Equal(t, "2021-01-01T00:00:00Z", formatted)
}

func TestFormatValue_TimestampMicros(t *testing.T) {
	field := SchemaField{
		Name:          "timestamp",
		Type:          parquet.Type_INT64,
		ConvertedType: ConvertedType_TIMESTAMP_MICROS,
	}

	// 1609459200000000 = 2021-01-01T00:00:00Z in microseconds
	value := int64(1609459200000000)
	formatted := FormatValue(field, value)

	assert.Equal(t, "2021-01-01T00:00:00Z", formatted)
}

func TestFormatValue_Date(t *testing.T) {
	field := SchemaField{
		Name:          "date",
		Type:          parquet.Type_INT32,
		ConvertedType: ConvertedType_DATE,
	}

	// 18628 = 2021-01-01 (days since epoch)
	value := int32(18628)
	formatted := FormatValue(field, value)

	assert.Equal(t, "2021-01-01", formatted)
}

func TestFormatValue_PlainValues(t *testing.T) {
	field := SchemaField{
		Name: "name",
		Type: parquet.Type_BYTE_ARRAY,
	}

	value := "test string"
	formatted := FormatValue(field, value)

	assert.Equal(t, "test string", formatted)
}

func TestFormatValue_NilValue(t *testing.T) {
	field := SchemaField{
		Name: "test",
		Type: parquet.Type_INT32,
	}

	formatted := FormatValue(field, nil)
	assert.Equal(t, "", formatted)
}

func TestReadAllRows(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	allRows, err := pr.ReadAllRows()
	assert.NoError(t, err)
	assert.Equal(t, int(pr.NumRows), len(allRows))

	// Verify each row has data
	for i, row := range allRows {
		assert.NotNil(t, row, "row %d should not be nil", i)
		assert.NotEmpty(t, row, "row %d should not be empty", i)
	}
}

func TestSchemaField_WithConvertedType(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	// Verify schema fields have the necessary metadata
	for i, field := range pr.Schema {
		assert.NotEmpty(t, field.Name, "field %d should have a name", i)
		assert.NotEmpty(t, field.Type, "field %d should have a type", i)
		// ConvertedType may be empty for plain types
	}
}

func TestParquetReader_ReadRows_Diagnostic(t *testing.T) {
	pr, err := NewParquetReader(testParquetFile)
	assert.NoError(t, err)
	assert.NotNil(t, pr)
	defer pr.Close()

	t.Logf("Total rows in file: %d", pr.NumRows)

	// Read first 5 rows
	rows1, err := pr.ReadRows(0, 5)
	assert.NoError(t, err)
	t.Logf("First read (0, 5): returned %d rows", len(rows1))
	for i, row := range rows1 {
		t.Logf("  Row %d: %+v", i, row)
	}

	// Read next 5 rows
	rows2, err := pr.ReadRows(5, 5)
	assert.NoError(t, err)
	t.Logf("Second read (5, 5): returned %d rows", len(rows2))
	for i, row := range rows2 {
		t.Logf("  Row %d: %+v", i+5, row)
	}

	// Read all rows
	allRows, err := pr.ReadRows(0, pr.NumRows)
	assert.NoError(t, err)
	t.Logf("All rows (0, %d): returned %d rows", pr.NumRows, len(allRows))
}
