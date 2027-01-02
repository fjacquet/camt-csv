package bankparser

import (
	"time"

	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/go-bankfiles/statement"
)

// atLayout is how the library writes a time of day.
const atLayout = "2006-01-02T15:04:05"

// Viseca converts a row of the export of Viseca's One card portal.
//
// The monthly payment of the card to its issuer is left out unless keepPayments:
// the bank statement carries the same payment, and an accounting tool that books
// that debit as a transfer to the card account would credit the card twice.
func Viseca(keepPayments bool) Converter {
	return func(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
		if row.Kind == "transfer" && !keepPayments {
			return nil, "card settlement", nil
		}
		if row.Amount.IsZero() {
			return nil, "amount zero", nil
		}

		date, err := dateOf(row)
		if err != nil {
			return nil, "", err
		}

		// Anything not booked is pending: the iCompta formatter turns an unknown
		// status into "cleared".
		status := "BOOK"
		if row.Pending != "" {
			status = "PDNG"
		}

		builder := models.NewTransactionBuilder().
			// The export carries its own identifier; do not mint a UUID.
			WithID("").
			WithBookkeepingNumber(row.Ref).
			WithDatetime(date).
			WithAmount(row.Amount, row.Currency).
			WithStatus(status).
			WithDescription(row.Text).
			WithPartyName(row.Bank.Name).
			// Viseca's "merchant"/"fee" is kept as Product, not Type: Build copies
			// a set Type into Investment.
			WithProduct(row.Bank.Type)
		if row.ValueOn != "" {
			builder = builder.WithValueDate(row.ValueOn)
		}
		if row.Amount.IsNegative() {
			builder = builder.AsDebit().WithPayee(row.Bank.Name, "")
		} else {
			builder = builder.AsCredit().WithPayer(row.Bank.Name, "")
		}
		if row.OriginalAmount != nil {
			builder = builder.WithOriginalAmount(row.OriginalAmount.Abs(), row.OriginalCurrency)
		}
		if row.Rate != nil {
			builder = builder.WithExchangeRate(*row.Rate)
		}

		tx, err := builder.Build()
		if err != nil {
			return nil, "", err
		}
		return []models.Transaction{tx}, "", nil
	}
}

// dateOf is when the payment was made, with its time of day where the file gives
// one: a folder's rows are sorted by it.
func dateOf(row statement.Row) (time.Time, error) {
	if row.At != "" {
		return time.Parse(atLayout, row.At)
	}
	return time.Parse(time.DateOnly, row.OperatedOn)
}
