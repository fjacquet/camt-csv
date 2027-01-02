package bankparser

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/parser"
	"fjacquet/camt-csv/internal/pdftest"

	"github.com/fjacquet/go-bankfiles/statement"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const visecaPage = `Date       valeur Détails                 Monnaie     Montant         CHF
02.03.26 03.03.26 EXAMPLE SHOP, BERN CH                                       10.00
`

const rekaPage = `Numéro de compte 11-222-333-4
Forme d’argent Reka Reka-Pay
Extrait de compte Page 1 / 1
Date        Texte comptable         Carte          Débit     Crédit      Solde
05.01.2026  Reka Berne                                       100.00     100.00
06.01.2026  Frais                                   10.00                80.00
`

func parsePDFText(t *testing.T, text string) (parser.Parsed, error) {
	t.Helper()
	return NewPDF(logging.NewMockLogger()).Parse(context.Background(), bytes.NewReader(pdftest.PDF(t, text)))
}

// What proves the rows of a PDF, and what does not.
func TestPDFProof(t *testing.T) {
	for name, c := range map[string]struct {
		text              string
		unproven, guessed bool
		gap               string // printed, read, gap
	}{
		"total agrees":    {text: visecaPage + "Total                10.00\n"},
		"total disagrees": {text: visecaPage + "Total                12.00\n", unproven: true, gap: "12 10 2"},
		"no total":        {text: visecaPage, unproven: true},
		"balance gap":     {text: rekaPage, unproven: true, gap: "80 90 -10"},
		"unknown bank":    {text: "05.01.26 Boulangerie Alpha CHF 12.50\n", unproven: true, guessed: true},
	} {
		t.Run(name, func(t *testing.T) {
			parsed, err := parsePDFText(t, c.text)

			require.NoError(t, err)
			assert.NotEmpty(t, parsed.Transactions)
			assert.Equal(t, c.unproven, parsed.Unproven)
			assert.Equal(t, c.guessed, parsed.Guessed)
			var gaps []string
			for _, g := range parsed.Gaps {
				gaps = append(gaps, g.Printed.String()+" "+g.Read.String()+" "+g.Gap.String())
			}
			assert.Equal(t, c.gap, strings.Join(gaps, ", "))
		})
	}
}

func TestPDFErrorsAreExplained(t *testing.T) {
	for err, words := range map[error]string{
		statement.ErrEncrypted:       "password",
		statement.ErrUnreliable:      "scan",
		statement.ErrTooLarge:        "split",
		statement.ErrUnknownDocument: "no payment",
		context.Canceled:             "canceled",
	} {
		explained := explainPDF(err)
		assert.ErrorIs(t, explained, err)
		assert.Contains(t, explained.Error(), words)
	}

	parsed, err := parsePDFText(t, "A letter with no payment\n")
	require.ErrorIs(t, err, statement.ErrUnknownDocument)
	assert.Contains(t, err.Error(), "no payment")
	assert.Empty(t, parsed.Transactions)
}

// A Viseca row without a value date is dated by its operation.
func TestVisecaPDFWithoutValueDate(t *testing.T) {
	parsed, err := parsePDFText(t, strings.Replace(visecaPage, " 03.03.26", "         ", 1))

	require.NoError(t, err)
	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, parsed.Transactions[0].Date, parsed.Transactions[0].ValueDate)
}

func TestZeroPDFRowIsLeftOut(t *testing.T) {
	parsed, err := parsePDFText(t, visecaPage+"04.03.26 05.03.26 FREE CH                                  0.00\n")

	require.NoError(t, err)
	assert.Len(t, parsed.Transactions, 1)
}

func TestUnreadableRateOrOriginalAmountRejectsTheRow(t *testing.T) {
	parsed, err := parsePDFText(t, visecaPage+
		"04.03.26 05.03.26 SHOP IE                  EUR    100,00                    101.85\n"+
		"04.03.26 05.03.26 SHOP IE                  EUR     90.00                     91.65\n"+
		"                  Taux de conversion inconnu\n")

	require.NoError(t, err)
	assert.Len(t, parsed.Transactions, 1)
	assert.Equal(t, []parser.Rejection{{Line: 3, Reason: "amount"}, {Line: 4, Reason: "amount"}}, parsed.Rejected)
}

func TestVisecaPDFCurrencyAsPrinted(t *testing.T) {
	parsed, err := parsePDFText(t, strings.Replace(visecaPage, "Montant         CHF", "Montant         EUR", 1))

	require.NoError(t, err)
	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "EUR", parsed.Transactions[0].Currency)
}

// The first row has no balance before it: its column says which way its money went.
func TestRekaFirstRowByItsColumn(t *testing.T) {
	parsed, err := parsePDFText(t, strings.Replace(rekaPage,
		"Reka Berne                                       100.00", "Reka Berne                              100.00       ", 1))

	require.NoError(t, err)
	require.NotEmpty(t, parsed.Transactions)
	assert.Equal(t, "-100", parsed.Transactions[0].Amount.String())
}

// The balances of a Reka account are logged, when the file proves them.
func TestRekaAccountIsLogged(t *testing.T) {
	proven := strings.Replace(rekaPage, "80.00", "90.00", 1)
	for name, c := range map[string]struct {
		text   string
		fields []logging.Field
	}{
		"proven": {proven, []logging.Field{
			{Key: "account", Value: "112223334"}, {Key: "transactions", Value: 2},
			{Key: "opening_balance", Value: "0.00"}, {Key: "closing_balance", Value: "90.00"}}},
		"gap": {rekaPage, []logging.Field{{Key: "account", Value: "112223334"}, {Key: "transactions", Value: 2}}},
		// The same adapter then reads another bank: nothing of Reka is said.
		"viseca": {visecaPage, nil},
	} {
		t.Run(name, func(t *testing.T) {
			logger := logging.NewMockLogger()
			adapter := NewPDF(logger)
			for _, text := range []string{proven, c.text} {
				logger.Clear()
				_, err := adapter.Parse(context.Background(), bytes.NewReader(pdftest.PDF(t, text)))
				require.NoError(t, err)
			}
			var fields []logging.Field
			for _, e := range logger.GetEntries() {
				if e.Message == "Account of the Reka statement" {
					fields = e.Fields
				}
			}
			assert.Equal(t, c.fields, fields)
		})
	}
}
