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

const (
	purchaseRow = "V-1,CARD-1,2026-03-01 07:41:09,2026-03-03 00:00:00,41.300,CHF,41.300,CHF," +
		"Alpha Bakery,,,BOOKED,ALPHA BAKERY SOMETOWN,merchant,1.000000"
	refundRow = "V-2,CARD-1,2026-03-04,2026-03-05,-63.450,CHF,-63.450,CHF," +
		"Beta Shop,,,BOOKED,BETA SHOP,merchant,1.000000"
	foreignRow = "V-3,CARD-1,2026-03-05 11:22:33,2026-03-05 00:00:00,18.400,CHF,21.000,USD," +
		"Gamma Tool,,,BOOKED,GAMMA TOOL,merchant,0.876190"
	noMerchantRow = "V-4,CARD-1,2026-03-06 09:05:00,2026-03-06 00:00:00,57.250,CHF,57.250,CHF," +
		",,,BOOKED,DELTA.EXAMPLE/BILL,fee,1.000000"
)

// settlementRow is the monthly payment of the card to its issuer, which names no card.
func settlementRow(details string) string {
	return "V-5,,2026-03-07 06:30:00,2026-03-07 00:00:00,-212.600,CHF,-212.600,CHF,,,,BOOKED," +
		details + ",merchant,1.000000"
}

func readViseca(t *testing.T, keepPayments bool, rows ...string) []models.Transaction {
	t.Helper()
	parsed, err := New(logging.NewMockLogger(), "viseca", Viseca(keepPayments)).
		Parse(context.Background(), strings.NewReader(visecaCSV(rows...)))
	require.NoError(t, err)
	require.Empty(t, parsed.Rejected)
	return parsed.Transactions
}

// Viseca writes the signs of the issuer: a purchase is positive there, and money
// out here.
func TestVisecaPurchase(t *testing.T) {
	txs := readViseca(t, false, purchaseRow)
	require.Len(t, txs, 1)
	tx := txs[0]

	assert.Equal(t, models.TransactionTypeDebit, tx.CreditDebit)
	assert.True(t, tx.DebitFlag)
	assert.Equal(t, "-41.3", tx.Amount.String())
	assert.Equal(t, "CHF", tx.Currency)
	assert.Equal(t, "V-1", tx.BookkeepingNumber)
	assert.Empty(t, tx.Number, "no random id: the file has its own")
	// The folder sort uses the time of day.
	assert.Equal(t, time.Date(2026, 3, 1, 7, 41, 9, 0, time.UTC), tx.Date)
	assert.Equal(t, time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC), tx.ValueDate)
	assert.Equal(t, "BOOK", tx.Status)
	assert.Equal(t, "merchant", tx.Product)
	assert.Empty(t, tx.Type, "Type must stay empty or Build copies it into InvestmentType")
	assert.Empty(t, tx.Investment)
	assert.Equal(t, "Alpha Bakery", tx.Name)
	assert.Equal(t, "Alpha Bakery", tx.PartyName)
	assert.Equal(t, "ALPHA BAKERY SOMETOWN", tx.Description)
}

func TestVisecaRefundIsMoneyIn(t *testing.T) {
	txs := readViseca(t, false, refundRow)
	require.Len(t, txs, 1)

	assert.Equal(t, models.TransactionTypeCredit, txs[0].CreditDebit)
	assert.False(t, txs[0].DebitFlag)
	assert.Equal(t, "63.45", txs[0].Amount.String())
}

func TestVisecaDetailsNameARowWithoutMerchant(t *testing.T) {
	txs := readViseca(t, false, noMerchantRow)
	require.Len(t, txs, 1)

	assert.Equal(t, "DELTA.EXAMPLE/BILL", txs[0].Name)
	assert.Equal(t, "DELTA.EXAMPLE/BILL", txs[0].PartyName)
}

func TestVisecaForeignCurrency(t *testing.T) {
	txs := readViseca(t, false, foreignRow, strings.NewReplacer("V-3", "V-6", "18.400", "-18.400", "21.000", "-21.000").Replace(foreignRow))
	require.Len(t, txs, 2)

	for _, tx := range txs {
		assert.Equal(t, "USD", tx.OriginalCurrency)
		assert.Equal(t, "21", tx.OriginalAmount.String(), "without its sign")
		assert.Equal(t, "0.87619", tx.ExchangeRate.String())
	}
}

// A pending row must not import as settled: the iCompta formatter reads an
// unknown status as cleared.
func TestVisecaUnbookedRowIsPending(t *testing.T) {
	txs := readViseca(t, false,
		strings.Replace(purchaseRow, ",BOOKED,", ",PENDING,", 1),
		strings.Replace(purchaseRow, ",BOOKED,", ",,", 1))
	require.Len(t, txs, 2)

	assert.Equal(t, "PDNG", txs[0].Status)
	assert.Equal(t, "PDNG", txs[1].Status)
}

// The bank statement already holds the settlement: writing both counts it twice.
func TestVisecaSettlements(t *testing.T) {
	rows := []string{purchaseRow}
	for _, details := range []string{
		"Votre paiement - Merci", "Ihre Zahlung - Besten Dank", "Your payment - Thank you",
		"Il Suo pagamento - Grazie", "Vostro pagamento - Grazie",
	} {
		rows = append(rows, settlementRow(details))
	}

	dropped := readViseca(t, false, rows...)
	require.Len(t, dropped, 1)
	assert.Equal(t, "V-1", dropped[0].BookkeepingNumber)

	kept := readViseca(t, true, rows...)
	require.Len(t, kept, 6)
	assert.Equal(t, "212.6", kept[1].Amount.String())
	assert.Equal(t, models.TransactionTypeCredit, kept[1].CreditDebit)
}

// A refund is money in, as a settlement is, and a fee may name no merchant.
func TestVisecaKeepsRefundsAndRowsWithoutMerchant(t *testing.T) {
	assert.Len(t, readViseca(t, false, refundRow, noMerchantRow), 2)
}

func TestVisecaZeroAmountIsLeftOut(t *testing.T) {
	assert.Empty(t, readViseca(t, false, visecaRow("V-7", "CARD-1", "0.00")))
}

// Never a guess: a payment whose original amount cannot be read is not written
// without it.
func TestVisecaUnreadableOriginalAmountRejectsTheRow(t *testing.T) {
	parsed, _ := read(t, Viseca(false), visecaCSV(strings.Replace(foreignRow, "21.000", "unknown", 1)))

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "amount"}}, parsed.Rejected)
}

func TestVisecaRowWithoutValueDateIsDatedByItsOperation(t *testing.T) {
	txs := readViseca(t, false, strings.Replace(purchaseRow, "2026-03-03 00:00:00", "", 1))
	require.Len(t, txs, 1)

	assert.Equal(t, txs[0].Date, txs[0].ValueDate)
}
