package bankparser

import (
	"time"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/go-bankfiles/statement"
)

// NewCreditAgricole creates the adapter of the XLSX download of Crédit Agricole.
// The balances of each account are logged: whoever opens the account elsewhere
// needs the opening one.
func NewCreditAgricole(logger logging.Logger) *Adapter {
	a := New(logger, "credit-agricole", CreditAgricole)
	a.workbook = true
	a.account = a.logAccount("Account of the Crédit Agricole file")
	return a
}

// logAccount says of an account how many of its rows are written, and its
// balances.
func (a *Adapter) logAccount(message string) func(statement.Statement) {
	return func(s statement.Statement) {
		written := 0
		for _, row := range s.Rows {
			if !row.Amount.IsZero() {
				written++
			}
		}
		fields := []logging.Field{
			{Key: "account", Value: s.Account},
			{Key: "transactions", Value: written},
		}
		// A balance that the library does not give is not a zero.
		if s.Opening != nil {
			fields = append(fields, logging.Field{Key: "opening_balance", Value: s.Opening.StringFixed(2)})
		}
		if s.Closing != nil {
			fields = append(fields, logging.Field{Key: "closing_balance", Value: s.Closing.StringFixed(2)})
		}
		a.GetLogger().Info(message, fields...)
	}
}

// NewLendosphere creates the adapter of the XLSX export of Lendosphere.
func NewLendosphere(logger logging.Logger) *Adapter {
	a := New(logger, "lendosphere", Lendosphere)
	a.workbook = true
	return a
}

// CreditAgricole converts a row of the download of Crédit Agricole.
func CreditAgricole(s statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	if row.Amount.IsZero() {
		return nil, "amount zero", nil
	}
	date, err := time.Parse(time.DateOnly, row.BookedOn)
	if err != nil {
		return nil, "", err
	}
	builder := models.NewTransactionBuilder().
		// The file has no identifier; do not mint a UUID.
		WithID("").
		WithIBAN(s.Account).
		WithDatetime(date).
		WithStatus("BOOK").
		WithAmount(row.Amount, row.Currency).
		WithDescription(row.Text).
		WithPartyName(row.Payee)
	if row.Amount.IsNegative() {
		builder = builder.AsDebit().WithPayee(row.Payee, "")
	} else {
		builder = builder.AsCredit().WithPayer(row.Payee, "")
	}
	tx, err := builder.Build()
	if err != nil {
		return nil, "", err
	}
	return []models.Transaction{tx}, "", nil
}

// Lendosphere converts a row of the export of Lendosphere: money paid in or
// interest, both categorized here.
func Lendosphere(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	date, err := time.Parse(time.DateOnly, row.BookedOn)
	if err != nil {
		return nil, "", err
	}
	category := "Transferts"
	if row.Bank.Type == "interest" {
		category = "Revenus Financiers"
	}
	tx, err := models.NewTransactionBuilder().
		// The export has no identifier; do not mint a UUID.
		WithID("").
		WithAccountKey("lendosphere").
		WithDatetime(date).
		WithStatus("BOOK").
		WithAmount(row.Amount, row.Currency).
		AsCredit().
		WithPayer(row.Payee, "").
		WithPartyName(row.Payee).
		WithDescription(row.Text).
		WithCategory(category).
		Build()
	if err != nil {
		return nil, "", err
	}
	return []models.Transaction{tx}, "", nil
}
