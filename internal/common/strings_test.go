package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitWithoutBlank(t *testing.T) {
	type testCase struct {
		name      string
		value     string
		separator string
		expected  []string
	}

	tests := []testCase{
		{name: "Empty input", value: "", separator: " ", expected: []string{}},
		{name: "Only spaces", value: "   ", separator: " ", expected: []string{}},
		{name: "Simple comma split", value: "a,b,c", separator: ",", expected: []string{"a", "b", "c"}},
		{name: "Spaces with comma", value: " a , b , c ", separator: ",", expected: []string{"a", "b", "c"}},
		{name: "Empty between commas", value: " a ,, c ", separator: ",", expected: []string{"a", "c"}},
		{name: "Pipe with empty", value: "one|two| |three|", separator: "|", expected: []string{"one", "two", "three"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual := SplitWithoutBlank(test.value, test.separator)
			assert.Equal(t, test.expected, actual)
		})
	}
}

func TestDeduplicate(t *testing.T) {
	type testCase struct {
		name     string
		input    []string
		expected []string
	}

	tests := []testCase{
		{
			name:     "No duplicates",
			input:    []string{"apple", "banana", "cherry"},
			expected: []string{"apple", "banana", "cherry"},
		},
		{
			name:     "With duplicates",
			input:    []string{"apple", "banana", "apple", "cherry", "banana"},
			expected: []string{"apple", "banana", "cherry"},
		},
		{
			name:     "All duplicates",
			input:    []string{"apple", "apple", "apple"},
			expected: []string{"apple"},
		},
		{
			name:     "Empty input",
			input:    []string{},
			expected: []string{},
		},
		{
			name:     "Case-sensitive",
			input:    []string{"apple", "Apple", "APPLE"},
			expected: []string{"apple", "Apple", "APPLE"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := Deduplicate(tc.input)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestToDf(t *testing.T) {
	type testCase struct {
		value    string
		expected string
	}

	t.Run("ToDf", func(t *testing.T) {
		tests := []testCase{
			{value: "", expected: ""},
			{value: "  ", expected: ""},
			{value: "   ľščťžýáíéňäúô ĽŠČŤŽÝÁÍÉŇÄÚÔ   ", expected: "   lsctzyaienauo LSCTZYAIENAUO   "},
		}

		for _, test := range tests {
			actual := ToDf(test.value)
			assert.Equal(t, actual, test.expected)
		}
	})
}

func TestToScDf(t *testing.T) {
	type testCase struct {
		value    string
		expected string
	}

	t.Run("ToScDf", func(t *testing.T) {
		tests := []testCase{
			{value: "", expected: ""},
			{value: "  ", expected: ""},
			{value: "   ľščťžýáíéňäúô ĽŠČŤŽÝÁÍÉŇÄÚÔ   ", expected: "lsctzyaienauo lsctzyaienauo"},
		}

		for _, test := range tests {
			actual := ToScDf(test.value)
			assert.Equal(t, actual, test.expected)
		}
	})
}
