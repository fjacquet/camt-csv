package parsererror

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseError(t *testing.T) {
	tests := []struct {
		name     string
		err      *ParseError
		expected string
	}{
		{
			name: "basic parse error",
			err: &ParseError{
				Parser: "CAMT",
				Field:  "amount",
				Value:  "invalid",
				Err:    errors.New("invalid decimal"),
			},
			expected: "CAMT: failed to parse amount='invalid': invalid decimal",
		},
		{
			name: "parse error with empty value",
			err: &ParseError{
				Parser: "PDF",
				Field:  "date",
				Value:  "",
				Err:    errors.New("empty date"),
			},
			expected: "PDF: failed to parse date='': empty date",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.err.Error())
		})
	}
}

func TestParseError_Unwrap(t *testing.T) {
	originalErr := errors.New("original error")
	parseErr := &ParseError{
		Parser: "CAMT",
		Field:  "amount",
		Value:  "invalid",
		Err:    originalErr,
	}

	assert.Equal(t, originalErr, parseErr.Unwrap())
	assert.True(t, errors.Is(parseErr, originalErr))
}

// Test error wrapping and unwrapping patterns
func TestErrorWrappingPatterns(t *testing.T) {
	t.Run("ParseError can be wrapped and unwrapped", func(t *testing.T) {
		originalErr := errors.New("original error")
		parseErr := &ParseError{
			Parser: "CAMT",
			Field:  "amount",
			Value:  "invalid",
			Err:    originalErr,
		}

		// Test direct unwrapping
		assert.Equal(t, originalErr, parseErr.Unwrap())

		// Test errors.Is
		assert.True(t, errors.Is(parseErr, originalErr))

		// Test errors.As
		var targetParseErr *ParseError
		assert.True(t, errors.As(parseErr, &targetParseErr))
		assert.Equal(t, parseErr, targetParseErr)
	})
}
