package creditagricoleparser

import (
	"context"
	"io"
	"os"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"
	"fjacquet/camt-csv/internal/xlsx"
)

// Adapter implements the parser.FullParser interface for the XLSX export of Crédit Agricole.
type Adapter struct {
	parser.BaseParser
}

// NewAdapter creates a new adapter for the creditagricoleparser.
func NewAdapter(logger logging.Logger) *Adapter {
	return &Adapter{BaseParser: parser.NewBaseParser(logger)}
}

// Parse reads the workbook and returns its transactions.
func (a *Adapter) Parse(ctx context.Context, r io.Reader) ([]models.Transaction, error) {
	return Parse(ctx, r, a.GetLogger(), a.GetCategorizer())
}

// ValidateFormat checks if a file is an XLSX export of Crédit Agricole.
func (a *Adapter) ValidateFormat(file string) (bool, error) {
	f, err := os.Open(file) // #nosec G304 -- CLI tool requires user-provided file paths
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()

	rows, err := xlsx.Rows(f)
	if err != nil {
		return false, nil // another kind of file
	}
	return recognized(rows), nil
}
