package bankparser

import (
	"cmp"
	"errors"
	"fmt"
	"time"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/go-bankfiles/statement"
)

// The formats that the library names a PDF after.
const (
	visecaPDF  = "viseca-pdf"
	rekaPDF    = "reka"
	genericPDF = "pdf-generic"
)

const rekaName = "Reka"

// NewPDF creates the adapter of PDF statements. Which bank wrote a file, the
// whole of it says.
func NewPDF(logger logging.Logger) *Adapter {
	a := New(logger, "pdf", nil)
	a.byDocument = func(format string) (Converter, func(statement.Statement)) {
		switch format {
		case visecaPDF:
			return VisecaPDF, nil
		case rekaPDF:
			return a.reka, a.logAccount("Account of the Reka statement")
		default:
			return GenericPDF, nil
		}
	}
	return a
}

// explainPDF says what can be done about a PDF that the library refuses.
func explainPDF(err error) error {
	var advice string
	switch {
	case errors.Is(err, statement.ErrEncrypted):
		advice = "the PDF needs a password: save a copy without one and convert it"
	case errors.Is(err, statement.ErrUnreliable):
		advice = "the text of the PDF cannot be read reliably, as that of a scan: download the statement from the bank again, or use another export"
	case errors.Is(err, statement.ErrTooLarge):
		advice = "the PDF is beyond what is read (10 MB, 50 pages, 5,000 rows): split it"
	case errors.Is(err, statement.ErrUnknownDocument):
		advice = "no payment was found in this file: it is no PDF statement that can be read"
	default:
		return err
	}
	return fmt.Errorf("%s: %w", advice, err)
}

// VisecaPDF converts a row of the monthly statement of a Viseca card.
func VisecaPDF(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	return pdfRow(row, row.OperatedOn, func(b *models.TransactionBuilder) *models.TransactionBuilder {
		b = b.WithFees(row.Fee)
		if row.OriginalAmount != nil {
			b = b.WithOriginalAmount(row.OriginalAmount.Abs(), row.OriginalCurrency)
		}
		if row.Rate != nil {
			b = b.WithExchangeRate(*row.Rate)
		}
		return b
	})
}

// reka converts a row of the statement of a Reka account, which has no identifier.
func (a *Adapter) reka(s statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	row.Bank.Name = cmp.Or(row.Bank.Name, rekaName)
	return pdfRow(row, row.BookedOn, func(b *models.TransactionBuilder) *models.TransactionBuilder {
		return b.WithID("").WithIBAN(s.Account).WithStatus("BOOK")
	})
}

// GenericPDF converts a row of the statement of a bank that is not known.
func GenericPDF(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	return pdfRow(row, row.BookedOn, func(b *models.TransactionBuilder) *models.TransactionBuilder { return b })
}

// pdfRow is what the rows of every PDF share. A row without a value date has that
// of the payment.
func pdfRow(row statement.Row, on string, rest func(*models.TransactionBuilder) *models.TransactionBuilder) ([]models.Transaction, string, error) {
	if row.Amount.IsZero() {
		return nil, "amount zero", nil
	}
	date, err := time.Parse(time.DateOnly, on)
	if err != nil {
		return nil, "", err
	}
	builder := models.NewTransactionBuilder().
		WithDatetime(date).
		WithValueDate(cmp.Or(row.ValueOn, on)).
		WithDescription(row.Text).
		WithAmount(row.Amount, row.Currency).
		WithPartyName(row.Bank.Name)
	if row.Amount.IsNegative() {
		builder = builder.AsDebit().WithPayee(row.Bank.Name, "")
	} else {
		builder = builder.AsCredit().WithPayer(row.Bank.Name, "")
	}
	tx, err := rest(builder).Build()
	if err != nil {
		return nil, "", err
	}
	return []models.Transaction{tx}, "", nil
}
