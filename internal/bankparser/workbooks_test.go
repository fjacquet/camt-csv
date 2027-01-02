package bankparser

import (
	"testing"

	"fjacquet/camt-csv/internal/logging"

	"github.com/fjacquet/go-bankfiles/statement"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Invented data only.

func TestCreditAgricoleRow(t *testing.T) {
	account := statement.Statement{Account: "60000004321"}
	row := statement.Row{BookedOn: "2026-03-04", Currency: "EUR", Payee: "Verger Invente", Text: "Achat invente"}
	for amount, want := range map[string]string{"-7.15": "DBIT", "7.15": "CRDT"} {
		row.Amount = decimal.RequireFromString(amount)

		txs, _, err := CreditAgricole(account, row)

		require.NoError(t, err)
		require.Len(t, txs, 1)
		tx := txs[0]
		assert.Equal(t, amount, tx.Amount.String())
		assert.Equal(t, want, tx.CreditDebit)
		assert.Equal(t, "60000004321", tx.IBAN)
		assert.Equal(t, "Verger Invente", tx.PartyName)
		assert.Equal(t, "Achat invente", tx.Description)
		assert.Equal(t, "BOOK", tx.Status)
		assert.Equal(t, "2026-03-04", tx.Date.Format("2006-01-02"))
		assert.Empty(t, tx.Number)
		assert.Empty(t, tx.BookkeepingNumber)
		if want == "DBIT" {
			assert.Equal(t, "Verger Invente", tx.Payee)
		} else {
			assert.Equal(t, "Verger Invente", tx.Payer)
		}
	}
}

func TestLendosphereRow(t *testing.T) {
	row := statement.Row{BookedOn: "2026-03-04", Amount: decimal.RequireFromString("3.20"), Currency: "EUR",
		Payee: "Lendosphere", Text: "Projet invente"}
	for kind, category := range map[string]string{"deposit": "Transferts", "interest": "Revenus Financiers"} {
		row.Bank.Type = kind

		txs, _, err := Lendosphere(statement.Statement{}, row)

		require.NoError(t, err)
		require.Len(t, txs, 1)
		assert.Equal(t, category, txs[0].Category)
		assert.Equal(t, "lendosphere", txs[0].AccountKey)
		assert.Equal(t, "Lendosphere", txs[0].Payer)
		assert.Equal(t, "CRDT", txs[0].CreditDebit)
		assert.Empty(t, txs[0].Number)
	}
}

func TestCreditAgricoleLeavesOutZero(t *testing.T) {
	txs, why, err := CreditAgricole(statement.Statement{}, statement.Row{BookedOn: "2026-03-04", Currency: "EUR"})

	require.NoError(t, err)
	assert.Empty(t, txs)
	assert.Equal(t, "amount zero", why)
}

// A balance that the file does not give is not logged as zero.
func TestCreditAgricoleLogsTheBalancesItHas(t *testing.T) {
	logger := logging.NewMockLogger()
	balance := decimal.RequireFromString("12.5")

	// The row of amount zero is not written, and not counted.
	NewCreditAgricole(logger).account(statement.Statement{Account: "60000004321", Closing: &balance,
		Rows: []statement.Row{{Amount: balance}, {}}})

	entries := logger.GetEntriesByLevel("INFO")
	require.Len(t, entries, 1)
	assert.Equal(t, []logging.Field{
		{Key: "account", Value: "60000004321"},
		{Key: "transactions", Value: 1},
		{Key: "closing_balance", Value: "12.50"},
	}, entries[0].Fields)
}
