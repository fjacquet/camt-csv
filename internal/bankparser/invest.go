package bankparser

import (
	"fmt"
	"time"

	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/go-bankfiles/statement"
	"github.com/shopspring/decimal"
)

// Invest converts a row of the export of a Revolut investment account.
func Invest(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	if row.Amount.IsZero() {
		return nil, "amount zero", nil
	}
	date, err := investInstant(row)
	if err != nil {
		return nil, "", err
	}

	// The library names a ticker for a trade or a dividend only.
	ticker := row.Security.Symbol
	party := "Revolut Investment"
	if ticker != "" {
		party += " - " + ticker
	}
	rate := decimal.NewFromInt(1)
	if row.Bank.Rate != nil {
		rate = *row.Bank.Rate
	}

	builder := models.NewTransactionBuilder().
		WithDatetime(date).
		WithValueDatetime(date).
		WithInvestment(ticker).
		WithFund(ticker).
		// After WithInvestment: Build copies a Type into an empty Investment.
		WithType(row.Bank.Type).
		WithOriginalAmount(decimal.Zero, row.Currency).
		WithExchangeRate(rate).
		WithPartyName(party).
		WithAmount(row.Amount, row.Currency)
	if row.Amount.IsNegative() {
		builder = builder.AsDebit().WithPayee(party, "")
	} else {
		builder = builder.AsCredit().WithPayer(party, "")
	}

	switch {
	case row.Security.Kind == "buy":
		builder = builder.WithNumberOfShares(row.Security.Quantity).
			WithDescription(fmt.Sprintf("Buy %s shares of %s", row.Bank.Quantity, ticker))
		if row.Bank.Price != nil {
			builder = builder.WithTaxInfo(*row.Bank.Price, decimal.Zero, decimal.Zero)
		}
	case row.Security.Kind == "sell":
		builder = builder.WithNumberOfShares(row.Security.Quantity).
			WithDescription(fmt.Sprintf("Sold %s shares of %s", row.Bank.Quantity, ticker))
	case row.Security.Kind == "dividend":
		builder = builder.WithDescription("Dividend from " + ticker)
	case row.Bank.Type == "CUSTODY_FEE":
		builder = builder.WithFees(row.Amount.Neg()).WithDescription("Custody fee for " + ticker)
	case row.Bank.Type == "CASH TOP-UP":
		builder = builder.WithDescription("Cash top-up to investment account")
	default:
		builder = builder.WithDescription(fmt.Sprintf("%s transaction for %s", row.Bank.Type, ticker))
	}

	tx, err := builder.Build()
	if err != nil {
		return nil, "", err
	}
	return []models.Transaction{tx}, "", nil
}

// investInstant is when the row happened, in UTC as the file writes it: the
// library gives it on the clock of Zurich. Its day is that of row.OperatedOn.
func investInstant(row statement.Row) (time.Time, error) {
	zurich, err := time.LoadLocation("Europe/Zurich") // embedded by the library
	if err != nil {
		return time.Time{}, err
	}
	at, err := time.ParseInLocation(atLayout, row.At, zurich)
	return at.UTC(), err
}
