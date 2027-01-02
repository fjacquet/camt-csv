package bankparser

import (
	"context"
	"strings"
	"testing"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/parser"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const investHeader = "Date,Ticker,Type,Quantity,Price per share,Total Amount,Currency,FX Rate\n"

func readInvest(t *testing.T, rows string) parser.Parsed {
	t.Helper()
	parsed, err := New(logging.NewMockLogger(), "revolut-invest", Invest).
		Parse(context.Background(), strings.NewReader(investHeader+rows))
	require.NoError(t, err)
	return parsed
}

func TestInvestKinds(t *testing.T) {
	parsed := readInvest(t, `2031-01-05T23:30:00.5Z,,CASH TOP-UP,,,€70,EUR,1.25
2031-01-06T10:00:00Z,XAAA,BUY - MARKET,1.75,€8.00,€14,EUR,
2031-01-07T10:00:00Z,XAAA,SELL - LIMIT,0.25,€9.00,€2.25,EUR,bad
2031-01-08T10:00:00Z,XAAA,DIVIDEND,,,€0.40,EUR,1
2031-01-09T10:00:00Z,,CUSTODY_FEE,,,€0.30,EUR,1
2031-01-10T10:00:00Z,,CUSTODY FEE,,,-€0.20,EUR,1
2031-01-11T10:00:00Z,,ROBO MANAGEMENT FEE,,,€0.10,EUR,1
2031-01-12T10:00:00Z,,CASH WITHDRAWAL,,,€5,EUR,1
2031-01-13T10:00:00Z,,CASH TOP-UP,,,€0,EUR,1
`)

	assert.Empty(t, parsed.Rejected)
	var got []string
	for _, tx := range parsed.Transactions {
		got = append(got, strings.Join([]string{tx.Date.Format("01-02 15:04"), tx.Description, tx.PartyName,
			tx.Type, tx.Investment, tx.Fund, tx.Amount.String(), tx.Fees.String(), tx.NumberOfShares.String(),
			tx.AmountExclTax.String(), tx.ExchangeRate.String(), tx.OriginalCurrency, tx.CreditDebit}, "|"))
	}
	assert.Equal(t, []string{
		// The day of UTC, not that of Zurich.
		"01-05 23:30|Cash top-up to investment account|Revolut Investment|CASH TOP-UP|CASH TOP-UP||70|0|0|0|1.25|EUR|CRDT",
		"01-06 10:00|Buy 1.75 shares of XAAA|Revolut Investment - XAAA|BUY - MARKET|XAAA|XAAA|-14|0|1.75|8|1|EUR|DBIT",
		"01-07 10:00|Sold 0.25 shares of XAAA|Revolut Investment - XAAA|SELL - LIMIT|XAAA|XAAA|2.25|0|0.25|0|1|EUR|CRDT",
		"01-08 10:00|Dividend from XAAA|Revolut Investment - XAAA|DIVIDEND|XAAA|XAAA|0.4|0|0|0|1|EUR|CRDT",
		"01-09 10:00|Custody fee for |Revolut Investment|CUSTODY_FEE|CUSTODY_FEE||-0.3|0.3|0|0|1|EUR|DBIT",
		"01-10 10:00|CUSTODY FEE transaction for |Revolut Investment|CUSTODY FEE|CUSTODY FEE||-0.2|0|0|0|1|EUR|DBIT",
		"01-11 10:00|ROBO MANAGEMENT FEE transaction for |Revolut Investment|ROBO MANAGEMENT FEE|ROBO MANAGEMENT FEE||-0.1|0|0|0|1|EUR|DBIT",
		"01-12 10:00|CASH WITHDRAWAL transaction for |Revolut Investment|CASH WITHDRAWAL|CASH WITHDRAWAL||-5|0|0|0|1|EUR|DBIT",
	}, got)
}

func TestInvestReadsThousands(t *testing.T) {
	parsed := readInvest(t, `2031-02-01T10:00:00Z,XAAA,SELL - MARKET,1,"€1,750.00","€1,750.00",EUR,1
2031-02-02T10:00:00Z,,CUSTODY_FEE,,,"€1,050.00",EUR,1
`)

	require.Len(t, parsed.Transactions, 2)
	assert.Equal(t, "1750", parsed.Transactions[0].Amount.String())
	assert.Equal(t, "-1050", parsed.Transactions[1].Amount.String())
}

func TestInvestRejectsUnreadableAmountOrDate(t *testing.T) {
	parsed := readInvest(t, `2031-02-03T10:00:00Z,XAAA,SELL - MARKET,1,€2,some,EUR,1
2031-02-04,XAAA,DIVIDEND,,,€2,EUR,1
`)

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "amount"}, {Line: 3, Reason: "date"}}, parsed.Rejected)
}

func TestInvestRejectsUnknownKinds(t *testing.T) {
	parsed := readInvest(t, "2031-02-05T10:00:00Z,XAAA,SPINOFF,1,,€2,EUR,1\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "kind"}}, parsed.Rejected)
}

func TestInvestRejectsNegativeDividend(t *testing.T) {
	parsed := readInvest(t, "2031-02-06T10:00:00Z,XAAA,DIVIDEND,,,-€0.30,EUR,1\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "amount"}}, parsed.Rejected)
}

func TestInvestRejectsTradeWithoutQuantity(t *testing.T) {
	parsed := readInvest(t, `2031-02-07T10:00:00Z,XAAA,BUY - MARKET,,€2,€2,EUR,1
2031-02-08T10:00:00Z,XAAA,SELL - MARKET,some,€2,€2,EUR,1
`)

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "quantity"}, {Line: 3, Reason: "quantity"}}, parsed.Rejected)
}

func TestInvestRejectsAnotherCurrency(t *testing.T) {
	parsed := readInvest(t, "2031-02-09T10:00:00Z,XAAA,DIVIDEND,,,$2,EUR,1\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "currency"}}, parsed.Rejected)
}

func TestInvestKeepsARowWithAnUnreadablePrice(t *testing.T) {
	parsed := readInvest(t, "2031-02-10T10:00:00Z,XAAA,BUY - MARKET,2,some,€4,EUR,some\n")

	assert.Empty(t, parsed.Rejected)
	require.Len(t, parsed.Transactions, 1)
	assert.True(t, parsed.Transactions[0].AmountExclTax.IsZero())
	assert.Equal(t, "1", parsed.Transactions[0].ExchangeRate.String())
}

// A custody fee written negative is money out, and its Fees are positive.
func TestInvestNegativeCustodyFee(t *testing.T) {
	parsed := readInvest(t, "2031-03-01T10:00:00Z,,CUSTODY_FEE,,,-€0.20,EUR,1\n")

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "-0.2", parsed.Transactions[0].Amount.String())
	assert.Equal(t, "0.2", parsed.Transactions[0].Fees.String())
}
