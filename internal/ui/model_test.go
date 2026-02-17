package ui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseColumnFilter_Valid(t *testing.T) {
	filter, ok := parseColumnFilter("name:John")
	assert.True(t, ok)
	assert.Equal(t, "name", filter.Column)
	assert.Equal(t, "John", filter.Value)
}

func TestParseColumnFilter_WithSpaces(t *testing.T) {
	filter, ok := parseColumnFilter("  city : London  ")
	assert.True(t, ok)
	assert.Equal(t, "city", filter.Column)
	assert.Equal(t, "London", filter.Value)
}

func TestParseColumnFilter_WithColonInValue(t *testing.T) {
	filter, ok := parseColumnFilter("url:http://example.com")
	assert.True(t, ok)
	assert.Equal(t, "url", filter.Column)
	assert.Equal(t, "http://example.com", filter.Value)
}

func TestParseColumnFilter_Invalid(t *testing.T) {
	_, ok := parseColumnFilter("invalid")
	assert.False(t, ok)
}

func TestParseColumnFilter_Empty(t *testing.T) {
	_, ok := parseColumnFilter("")
	assert.False(t, ok)
}

func TestParseColumnFilter_OnlyColon(t *testing.T) {
	_, ok := parseColumnFilter(":")
	assert.True(t, ok) // Valid but empty column and value
}

func TestInputMode_Constants(t *testing.T) {
	assert.Equal(t, inputMode(0), inputNone)
	assert.Equal(t, inputMode(1), inputSearch)
	assert.Equal(t, inputMode(2), inputFilter)
}

func TestViewMode_Constants(t *testing.T) {
	assert.Equal(t, viewMode(0), schemaView)
	assert.Equal(t, viewMode(1), dataView)
}

func TestColumnFilter_Struct(t *testing.T) {
	filter := columnFilter{
		Column: "age",
		Value:  "30",
	}

	assert.Equal(t, "age", filter.Column)
	assert.Equal(t, "30", filter.Value)
}
