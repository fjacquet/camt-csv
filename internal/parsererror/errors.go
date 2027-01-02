// Package parsererror provides custom error types for the camt-csv application.
// These error types offer structured error information with context, making it easier
// to handle different types of failures in parsing, validation, and categorization operations.
//
// The package follows Go error handling best practices by implementing the error interface
// and providing Unwrap methods for error inspection using errors.Is and errors.As.
package parsererror

import "fmt"

// ParseError represents an error that occurred during the parsing of financial data.
// It provides structured information about which parser failed, what field was being
// processed, the problematic value, and the underlying error.
//
// This error type is used when a parser encounters data that cannot be processed
// according to the expected format or business rules.
type ParseError struct {
	Parser string // Name of the parser that encountered the error (e.g., "CAMT", "PDF", "Revolut")
	Field  string // Name of the field being parsed when the error occurred
	Value  string // The actual value that caused the parsing to fail
	Err    error  // The underlying error that caused the parsing failure
}

// Error returns a formatted error message that includes the parser name, field, value, and underlying error.
// This implements the error interface.
func (e *ParseError) Error() string {
	return fmt.Sprintf("%s: failed to parse %s='%s': %v",
		e.Parser, e.Field, e.Value, e.Err)
}

// Unwrap returns the underlying error, enabling error inspection with errors.Is and errors.As.
// This follows Go 1.13+ error wrapping conventions.
func (e *ParseError) Unwrap() error {
	return e.Err
}
