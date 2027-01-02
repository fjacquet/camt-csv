package bankparser

import (
	"fmt"

	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/go-bankfiles/statement"
)

// Crypto converts a row of the export of a Revolut crypto account. Coins put at
// stake or taken back stay the owner's: those rows are left out.
func Crypto(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	kind, symbol := row.Security.Kind, row.Security.Symbol
	if kind == "stake" || kind == "unstake" {
		return nil, "staking", nil
	}
	// The value, without the fees that row.Amount holds.
	value := row.Amount.Add(row.Fee).Abs()
	worthless := kind != "reward" && value.IsZero()
	if worthless && row.Fee.IsZero() {
		return nil, "amount zero", nil
	}
	date, err := dateOf(row)
	if err != nil {
		return nil, "", err
	}

	party := "Revolut Crypto - " + symbol
	builder := models.NewTransactionBuilder().
		WithDatetime(date).
		WithValueDatetime(date).
		WithPartyName(party).
		WithType(row.Bank.Type).
		WithFund(symbol).
		WithInvestment(symbol).
		WithDescription(fmt.Sprintf("%s %s (%s %s)", row.Bank.Type, symbol, row.Bank.Quantity, symbol))
	switch {
	case worthless:
		// The fee alone, as money out. Fees stays empty, or it would count twice.
		builder = builder.WithAmount(row.Fee, row.Currency).AsDebit().WithPayee(party, "")
	case kind == "reward":
		// A reward has no money: its amount is the coins received.
		builder = builder.WithAmount(row.Security.Quantity, symbol).AsCredit().WithPayer(party, "")
	case kind == "buy":
		builder = builder.WithAmount(value, row.Currency).WithFees(row.Fee).AsDebit().WithPayee(party, "")
	case kind == "sell":
		// Money in, with the fees that were taken from it.
		builder = builder.WithAmount(value, row.Currency).WithFees(row.Fee).AsCredit().WithPayer(party, "")
	}

	tx, err := builder.Build()
	if err != nil {
		return nil, "", err
	}
	return []models.Transaction{tx}, "", nil
}
