package bankparser

import (
	"context"
	"strings"
	"testing"
	"time"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const revolutHeader = "Type,Product,Started Date,Completed Date,Description,Amount,Fee,Currency,State,Balance\n"

// revolutRow is a made-up completed row.
func revolutRow(kind, product, description, amount, fee string) string {
	return kind + "," + product + ",2031-07-08 13:14:15,2031-07-09 16:17:18," + description + "," +
		amount + "," + fee + ",CHF,COMPLETED,\n"
}

func readRevolut(t *testing.T, rows ...string) []models.Transaction {
	t.Helper()
	parsed, err := New(logging.NewMockLogger(), "revolut", Revolut).
		Parse(context.Background(), strings.NewReader(revolutHeader+strings.Join(rows, "")))
	require.NoError(t, err)
	require.Empty(t, parsed.Rejected)
	return parsed.Transactions
}

func TestRevolutRow(t *testing.T) {
	txs := readRevolut(t, revolutRow("CARD_PAYMENT", "Current", "Kappa Kiosk", "-7.35", "0.00"))
	require.Len(t, txs, 1)
	tx := txs[0]

	assert.Equal(t, time.Date(2031, 7, 9, 0, 0, 0, 0, time.UTC), tx.Date)
	assert.Equal(t, time.Date(2031, 7, 8, 13, 14, 15, 0, time.UTC), tx.ValueDate)
	assert.Equal(t, "-7.35", tx.Amount.String())
	assert.Equal(t, "CHF", tx.Currency)
	assert.Equal(t, models.TransactionTypeDebit, tx.CreditDebit)
	assert.Equal(t, models.StatusCompleted, tx.Status)
	assert.Equal(t, "CARD_PAYMENT", tx.Type)
	assert.Equal(t, "CARD_PAYMENT", tx.Investment)
	assert.Equal(t, "CURRENT", tx.Product)
	for _, name := range []string{tx.Description, tx.Name, tx.PartyName, tx.Payee} {
		assert.Equal(t, "Kappa Kiosk", name)
	}
	assert.Empty(t, tx.BookkeepingNumber)
	assert.Equal(t, "revolut-chf", tx.AccountKey)
}

// The fee is part of what left the account, also where the amount is zero and
// the money is in the fee alone.
func TestRevolutFeeIsInTheAmount(t *testing.T) {
	txs := readRevolut(t,
		revolutRow("CARD_PAYMENT", "Current", "a", "-31.20", "0.45"),
		revolutRow("TOPUP", "Current", "b", "88.00", "0.30"),
		revolutRow("FEE", "Current", "c", "0.00", "7.77"),
		revolutRow("FEE_REFUND", "Current", "d", "0.00", "-6.66"))
	require.Len(t, txs, 4)

	for i, want := range []string{"-31.65", "87.7", "-7.77", "6.66"} {
		assert.Equal(t, want, txs[i].Amount.String())
		assert.True(t, txs[i].Fees.IsZero(), "reporting the fee twice double-counts it")
	}
}

// Never a guess: a row is not written without the fee that cannot be read.
func TestRevolutUnreadableFeeRejectsTheRow(t *testing.T) {
	parsed, err := New(logging.NewMockLogger(), "revolut", Revolut).Parse(context.Background(),
		strings.NewReader(revolutHeader+revolutRow("CARD_PAYMENT", "Current", "a", "-3.00", "?")))
	require.NoError(t, err)

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "amount"}}, parsed.Rejected)
}

func TestRevolutRowsLeftOut(t *testing.T) {
	pending := "CARD_PAYMENT,Current,2031-07-08 13:14:15,,Later,-3.00,0.00,CHF,PENDING,\n"
	assert.Empty(t, readRevolut(t, pending,
		strings.Replace(revolutRow("CARD_PAYMENT", "Current", "No", "-3.00", "0.00"), "COMPLETED", "DECLINED", 1),
		revolutRow("CARD_PAYMENT", "Current", "Check", "0.00", "0.00")))
}

// Money is never dropped for want of a name.
func TestRevolutRowWithoutDescriptionIsWritten(t *testing.T) {
	txs := readRevolut(t, revolutRow("CARD_PAYMENT", "Current", "", "-4.44", "0.00"))
	require.Len(t, txs, 1)

	assert.Empty(t, txs[0].Description)
	assert.Equal(t, "-4.44", txs[0].Amount.String())
}

func TestRevolutExchange(t *testing.T) {
	txs := readRevolut(t, revolutRow("EXCHANGE", "Current", "Exchanged to SEK", "-61.00", "0.25"))
	require.Len(t, txs, 1)

	assert.Equal(t, "61.25", txs[0].OriginalAmount.String())
	assert.Equal(t, "CHF", txs[0].OriginalCurrency)
}

func TestRevolutPocketWords(t *testing.T) {
	const out, in = "Transfert to CHF Vacances", "Transferred To CHF Vacances"
	for _, c := range []struct{ kind, product, description, amount, want string }{
		{"TRANSFER", "Current", "To CHF Vacances", "-8.00", out},
		{"TRANSFER", "Savings", "To CHF Vacances", "8.00", in},
		{"TRANSFER", "Current", "Auto To CHF Vacances daily", "-8.00", out},
		{"TRANSFER", "Deposit", "To CHF Vacances", "-8.00", out},
		{"TRANSFER", "Deposit", "To CHF Vacances", "8.00", in},
		{"TRANSFER", "Deposit", "Auto To CHF Vacances daily", "8.00", "Auto To CHF Vacances daily"},
		{"CARD_PAYMENT", "Current", "To CHF Vacances", "-8.00", "To CHF Vacances"},
	} {
		txs := readRevolut(t, revolutRow(c.kind, c.product, c.description, c.amount, "0.00"))
		require.Len(t, txs, 1)
		tx := txs[0]

		party := tx.Payee
		if !tx.DebitFlag {
			party = tx.Payer
		}
		for _, got := range []string{tx.Description, tx.Name, tx.PartyName, party} {
			assert.Equal(t, c.want, got, "%s %s %s %s", c.kind, c.product, c.description, c.amount)
		}
	}
}

// Revolut exports one file per currency and product, named by a random hash, so
// the sub-account can only come from the rows themselves.
func TestRevolutAccountKey(t *testing.T) {
	txs := readRevolut(t,
		revolutRow("TOPUP", "Current", "a", "1.00", "0.00"),
		revolutRow("TOPUP", "Savings", "b", "1.00", "0.00"),
		strings.Replace(revolutRow("TOPUP", "Current", "c", "1.00", "0.00"), ",CHF,", ",SEK,", 1))
	require.Len(t, txs, 3)

	assert.Equal(t, []string{"revolut-chf", "revolut-chf-savings", "revolut-sek"},
		[]string{txs[0].AccountKey, txs[1].AccountKey, txs[2].AccountKey})
}
