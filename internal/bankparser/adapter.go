// Package bankparser reads bank files with go-bankfiles and turns their rows into
// transactions. Reading belongs to the library; what camt-csv chooses is here.
package bankparser

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"fjacquet/camt-csv/internal/common"
	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"

	"github.com/fjacquet/go-bankfiles/statement"
)

// detectionBytes is how much of a file the library needs to name its format.
const detectionBytes = 4096

// mappedBytes is the largest file that the library reads.
const mappedBytes = 10 << 20

// Converter turns one row into transactions. leftOut says why a row is
// deliberately not written, and is "" for a row that is. An error is a fault of
// the converter, and never quotes the row.
type Converter func(statement.Statement, statement.Row) (txs []models.Transaction, leftOut string, err error)

// Adapter implements parser.FullParser for a format that the library reads.
type Adapter struct {
	parser.BaseParser
	format        string // as the library names it
	toTransaction Converter
	// partyName is what the categorizer is given of a transaction.
	partyName func(models.Transaction) string
	// mapping is set for a CSV that the library reads through a column mapping:
	// it gives the mapping of the file, or refuses it.
	mapping func(data []byte) (*statement.Mapping, bool)
	// workbook is set for an XLSX: the library names them all "xlsx", and only
	// the whole file says which bank it is of.
	workbook bool
	// byDocument is set for a PDF: the library names the format after the bank
	// of the document, whose rows each have their converter, and account below.
	byDocument func(format string) (Converter, func(statement.Statement))
	// account, when set, is told of each account of the file.
	account func(statement.Statement)
}

// New creates the adapter of one format of the library.
func New(logger logging.Logger, format string, toTransaction Converter) *Adapter {
	return &Adapter{
		BaseParser:    parser.NewBaseParser(logger),
		format:        format,
		toTransaction: toTransaction,
		partyName:     common.DefaultPartyName,
	}
}

// Parse reads r and returns its transactions, categorized and in the order of the
// file, and the rows that could not be read.
func (a *Adapter) Parse(ctx context.Context, r io.Reader) (parser.Parsed, error) {
	var mapping *statement.Mapping
	if a.mapping != nil {
		// One byte past the bound of the library, so that it refuses a longer file.
		data, err := io.ReadAll(io.LimitReader(r, mappedBytes+1))
		if err != nil {
			return parser.Parsed{}, err
		}
		var ok bool
		if mapping, ok = a.mapping(data); !ok {
			return parser.Parsed{}, parser.ErrFormatNotRecognized
		}
		r = bytes.NewReader(data)
	}
	format := a.format
	if a.workbook {
		format = "xlsx"
	}
	result, err := statement.Parse(ctx, format, r, mapping)
	// A workbook of another bank, or a file that is no workbook of a bank.
	if a.workbook && (errors.Is(err, statement.ErrUnknownDocument) || err == nil && result.Format != a.format) {
		return parser.Parsed{}, parser.ErrFormatNotRecognized
	}
	if err != nil {
		if a.byDocument != nil {
			err = explainPDF(err)
		}
		return parser.Parsed{}, err
	}
	toTransaction, account := a.toTransaction, a.account
	if a.byDocument != nil {
		toTransaction, account = a.byDocument(result.Format)
	}

	type converted struct {
		line int
		txs  []models.Transaction
	}
	var rows []converted
	leftOut := map[string]int{}
	for _, s := range result.Statements {
		if account != nil {
			account(s)
		}
		for _, joined := range s.Rows {
			for _, row := range apart(joined) {
				txs, why, err := toTransaction(s, row)
				if err != nil {
					return parser.Parsed{}, fmt.Errorf("line %d: %w", row.Line, err)
				}
				if why != "" {
					leftOut[why]++
				}
				rows = append(rows, converted{row.Line, txs})
			}
		}
	}
	// The library groups the rows by account and currency.
	slices.SortStableFunc(rows, func(x, y converted) int { return cmp.Compare(x.line, y.line) })

	transactions := []models.Transaction{}
	for _, row := range rows {
		transactions = append(transactions, row.txs...)
	}
	for _, why := range slices.Sorted(maps.Keys(leftOut)) {
		a.GetLogger().Info("Rows left out",
			logging.Field{Key: "reason", Value: why},
			logging.Field{Key: "count", Value: leftOut[why]})
	}

	transactions, err = common.ProcessTransactionsWithPartyName(ctx, transactions,
		a.GetLogger(), a.GetCategorizer(), a.format, a.partyName)
	if err != nil {
		return parser.Parsed{}, err
	}

	parsed := parser.Parsed{Transactions: transactions}
	for _, rejected := range result.Rejected {
		parsed.Rejected = append(parsed.Rejected, parser.Rejection{Line: rejected.Line, Reason: rejected.Reason})
	}
	parsed.Unproven = result.Unproven
	parsed.Guessed = result.Format == genericPDF
	for _, c := range result.Checks {
		if !c.Printed.Equal(c.Read) {
			parsed.Gaps = append(parsed.Gaps, parser.Gap{
				Line: c.Line, Printed: c.Printed, Read: c.Read, Gap: c.Printed.Sub(c.Read), Currency: c.Currency})
		}
	}
	return parsed, nil
}

// ValidateFormat reports whether the file is of the adapter's format: its first
// bytes say it, but for a workbook, which is read whole.
func (a *Adapter) ValidateFormat(file string) (bool, error) {
	f, err := os.Open(file) // #nosec G304 -- CLI tool requires user-provided file paths
	if err != nil {
		return false, err
	}
	defer func() {
		if err := f.Close(); err != nil {
			a.GetLogger().WithError(err).Warn("Failed to close file during format validation",
				logging.Field{Key: "file", Value: file})
		}
	}()

	head, err := io.ReadAll(io.LimitReader(f, detectionBytes))
	if err != nil {
		return false, err
	}
	format, _ := statement.Detect(head)
	if a.workbook {
		if format != "xlsx" {
			return false, nil
		}
		result, err := statement.Parse(context.Background(), format, io.MultiReader(bytes.NewReader(head), f), nil)
		// Said to who asked for this format; any other error is a file of another kind.
		if errors.Is(err, statement.ErrTooLarge) {
			return false, err
		}
		return err == nil && result.Format == a.format, nil
	}
	if format != a.format || a.mapping == nil {
		return format == a.format, nil
	}
	_, ok := a.mapping(head)
	return ok, nil
}
