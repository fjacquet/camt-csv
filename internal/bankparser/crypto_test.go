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

const cryptoHeader = "Symbol,Type,Quantity,Price,Value,Fees,Date\n"

func readCrypto(t *testing.T, logger logging.Logger, rows string) parser.Parsed {
	t.Helper()
	parsed, err := New(logger, "revolut-crypto", Crypto).
		Parse(context.Background(), strings.NewReader(cryptoHeader+rows))
	require.NoError(t, err)
	return parsed
}

// cryptoWritten is what Crypto chooses of a transaction.
func cryptoWritten(parsed parser.Parsed) []string {
	var got []string
	for _, tx := range parsed.Transactions {
		got = append(got, strings.Join([]string{tx.Date.Format("01-02 15:04"), tx.Description, tx.PartyName, tx.Type,
			tx.Investment, tx.Fund, tx.Amount.String(), tx.Currency, tx.Fees.String(), tx.CreditDebit}, "|"))
	}
	return got
}

func TestCryptoBuyAndReward(t *testing.T) {
	parsed := readCrypto(t, logging.NewMockLogger(), `XBBB,Achat,"1,50","2,00 EUR","3,00 EUR","0,10 EUR","3 janv. 2031, 10:11:12"
XBBB,Récompense de staking,"0,004",,,,"4 févr. 2031, 00:00:00"
XBBB,Achat,"1","0,00 EUR","0,00 EUR",,"5 févr. 2031, 00:00:00"
`)

	assert.Empty(t, parsed.Rejected)
	assert.Equal(t, []string{
		"01-03 10:11|Achat XBBB (1,50 XBBB)|Revolut Crypto - XBBB|Achat|XBBB|XBBB|-3|EUR|0.1|DBIT",
		"02-04 00:00|Récompense de staking XBBB (0,004 XBBB)|Revolut Crypto - XBBB|Récompense de staking|XBBB|XBBB|0.004|XBBB|0|CRDT",
	}, cryptoWritten(parsed))
}

func TestCryptoSaleIsMoneyIn(t *testing.T) {
	parsed := readCrypto(t, logging.NewMockLogger(), "XBBB,Vente,\"2\",\"3,00 EUR\",\"6,00 EUR\",\"0,20 EUR\",\"6 mars 2031, 00:00:00\"\n")

	assert.Equal(t, []string{
		"03-06 00:00|Vente XBBB (2 XBBB)|Revolut Crypto - XBBB|Vente|XBBB|XBBB|6|EUR|0.2|CRDT",
	}, cryptoWritten(parsed))
}

func TestCryptoStakingIsLeftOut(t *testing.T) {
	logger := logging.NewMockLogger()
	parsed := readCrypto(t, logger, `XBBB,Mise en staking,"2",,"4,00 EUR",,"7 avr. 2031, 00:00:00"
XBBB,Retrait du staking,"2",,"4,00 EUR",,"8 avr. 2031, 00:00:00"
`)

	assert.Empty(t, parsed.Transactions)
	assert.Empty(t, parsed.Rejected)
	var left []any
	for _, e := range logger.GetEntries() {
		if e.Message == "Rows left out" {
			left = append(left, e.Fields[0].Value, e.Fields[1].Value)
		}
	}
	assert.Equal(t, []any{"staking", 2}, left)
}

func TestCryptoRejectsUnknownKinds(t *testing.T) {
	parsed := readCrypto(t, logging.NewMockLogger(), "XBBB,Envoi,\"2\",,\"4,00 EUR\",,\"9 mai 2031, 00:00:00\"\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "kind"}}, parsed.Rejected)
}

func TestCryptoReadsNoBreakSpaces(t *testing.T) {
	parsed := readCrypto(t, logging.NewMockLogger(), "XBBB,Achat,\"1\",,\"1\u00a0500,00\u00a0EUR\",,\"10 juin 2031, 00:00:00\"\n")

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "-1500", parsed.Transactions[0].Amount.String())
}

func TestCryptoRejectsUnreadableRows(t *testing.T) {
	parsed := readCrypto(t, logging.NewMockLogger(), `XBBB,Achat,"1",,"4,00 EUR",,"11 July 2031, 00:00:00"
XBBB,Achat,some,,"4,00 EUR",,"11 juil. 2031, 00:00:00"
XBBB,Achat,"1",,"4,00",,"11 juil. 2031, 00:00:00"
XBBB,Achat,"1",,"4,00 EUR",some,"11 juil. 2031, 00:00:00"
,Achat,"1",,"4,00 EUR",,"11 juil. 2031, 00:00:00"
`)

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "date"}, {Line: 3, Reason: "quantity"},
		{Line: 4, Reason: "amount"}, {Line: 5, Reason: "amount"}, {Line: 6, Reason: "row"}}, parsed.Rejected)
}

func TestCryptoRejectsAnEmptyReward(t *testing.T) {
	parsed := readCrypto(t, logging.NewMockLogger(), "XBBB,Récompense de staking,\"0\",,,,\"12 août 2031, 00:00:00\"\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "quantity"}}, parsed.Rejected)
}

func TestCryptoRejectsAFeeInAnotherCurrency(t *testing.T) {
	parsed := readCrypto(t, logging.NewMockLogger(),
		"XBBB,Achat,\"1\",,\"4,00 EUR\",\"0,10 CHF\",\"13 sept. 2031, 00:00:00\"\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "amount"}}, parsed.Rejected)
}

// A trade of no value cannot be a transaction, but the fee paid for it is one.
func TestCryptoTradeOfNoValueKeepsItsFee(t *testing.T) {
	parsed := readCrypto(t, logging.NewMockLogger(), `XBBB,Achat,"1","0,00 EUR","0,00 EUR","2,00 EUR","14 oct. 2031, 00:00:00"
XBBB,Vente,"1","0,00 EUR","0,00 EUR","0,30 EUR","15 oct. 2031, 00:00:00"
`)

	assert.Empty(t, parsed.Rejected)
	assert.Equal(t, []string{
		"10-14 00:00|Achat XBBB (1 XBBB)|Revolut Crypto - XBBB|Achat|XBBB|XBBB|-2|EUR|0|DBIT",
		"10-15 00:00|Vente XBBB (1 XBBB)|Revolut Crypto - XBBB|Vente|XBBB|XBBB|-0.3|EUR|0|DBIT",
	}, cryptoWritten(parsed))
}
