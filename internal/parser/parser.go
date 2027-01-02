package parser

import (
	"context"
	"io"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
)

// Rejection is a row of a file that could not be read. Reason never holds the
// content of the file.
type Rejection struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// Parsed is what a file holds: its transactions, and the rows that could not be
// read.
type Parsed struct {
	Transactions []models.Transaction
	Rejected     []Rejection
}

// WarnRejected names each row of file that could not be read.
func WarnRejected(logger logging.Logger, file string, rejected []Rejection) {
	for _, r := range rejected {
		logger.Warn("Row not read",
			logging.Field{Key: "file", Value: file},
			logging.Field{Key: "line", Value: r.Line},
			logging.Field{Key: "reason", Value: r.Reason})
	}
}

// Transactions wraps the result of a reader that rejects no row.
func Transactions(transactions []models.Transaction, err error) (Parsed, error) {
	return Parsed{Transactions: transactions}, err
}

// Parser defines the core parsing capability.
// This interface follows the Interface Segregation Principle by containing only
// the essential parsing method that all parsers must implement.
type Parser interface {
	// Parse reads data from the provided io.Reader and returns its transactions and
	// the rows it could not read. An error never comes with transactions.
	// It is responsible for understanding the specific input format (e.g., CAMT XML, PDF, CSV)
	// and transforming it into the standardized Transaction structure.
	// Implementations should return custom error types (e.g., InvalidFormatError, DataExtractionError)
	// for specific parsing failures.
	//
	// Parameters:
	//   - ctx: Context for cancellation and timeout control
	//   - r: Reader containing the data to parse
	Parse(ctx context.Context, r io.Reader) (Parsed, error)
}

// Validator defines format validation capability.
// Not all parsers need validation, so this is separated from the core Parser interface.
type Validator interface {
	// ValidateFormat checks if the given file path contains data in the expected format.
	// Returns true if the format is valid, false otherwise, along with any error encountered.
	ValidateFormat(filePath string) (bool, error)
}

// LoggerConfigurable defines the ability to configure logging.
// This allows parsers to accept logger instances for structured logging.
type LoggerConfigurable interface {
	// SetLogger configures the logger instance for the parser.
	// Parsers should use this logger for all logging operations.
	SetLogger(logger logging.Logger)
}

// CategorizerConfigurable defines the ability to configure categorization.
// This allows parsers to accept categorizer instances for transaction categorization.
type CategorizerConfigurable interface {
	// SetCategorizer configures the categorizer instance for the parser.
	// Parsers should use this categorizer for transaction categorization.
	SetCategorizer(categorizer models.TransactionCategorizer)
}

// FullParser combines all parser capabilities into a single interface.
// Use this interface when you need a parser with all available features.
// Individual interfaces should be used when only specific capabilities are required.
//
// Directory processing is not part of this interface: it is provided by
// batch.BatchProcessor, which composes a FullParser with a formatter and
// produces a run manifest.
type FullParser interface {
	Parser
	Validator
	LoggerConfigurable
	CategorizerConfigurable
}
