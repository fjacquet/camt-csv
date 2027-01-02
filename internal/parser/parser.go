package parser

import (
	"context"
	"io"

	"github.com/shopspring/decimal"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
)

// Rejection is a row of a file that could not be read. Reason never holds the
// content of the file.
type Rejection struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// Gap is a total or a balance that a file prints and its rows do not give.
type Gap struct {
	Line     int             `json:"line"`
	Printed  decimal.Decimal `json:"printed"`
	Read     decimal.Decimal `json:"read"`
	Gap      decimal.Decimal `json:"gap"` // Printed less Read
	Currency string          `json:"currency"`
}

// Parsed is what a file holds: its transactions, the rows that could not be
// read, and what the file says of the whole.
type Parsed struct {
	Transactions []models.Transaction
	Rejected     []Rejection
	Gaps         []Gap
	Unproven     bool // no total of the file holds the rows: a person must check them
	Guessed      bool // of a bank that is not known: its reading is a guess
}

// issuesURL is where a guess that went wrong is told.
const issuesURL = "https://github.com/fjacquet/go-bankfiles/issues"

// WarnUnproven says why the rows of file are not proven.
func WarnUnproven(logger logging.Logger, file string, parsed Parsed) {
	at := logging.Field{Key: "file", Value: file}
	for _, g := range parsed.Gaps {
		logger.Warn("A total of the file does not agree with its rows", at,
			logging.Field{Key: "line", Value: g.Line},
			logging.Field{Key: "printed", Value: g.Printed.StringFixed(2)},
			logging.Field{Key: "read", Value: g.Read.StringFixed(2)},
			logging.Field{Key: "gap", Value: g.Gap.StringFixed(2)},
			logging.Field{Key: "currency", Value: g.Currency})
	}
	switch {
	case parsed.Guessed:
		logger.Warn("The bank of this file is not known, its reading is a guess: compare the CSV with the statement. "+
			"Open an issue on "+issuesURL+" with the name of the bank and what went wrong. Never attach a real statement.", at)
	case parsed.Unproven && len(parsed.Gaps) == 0:
		logger.Warn("Nothing printed in the file proves its rows: compare the CSV with the statement", at)
	}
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
