package pdfparser

import (
	"context"
	"strings"
	"testing"

	"fjacquet/camt-csv/internal/logging"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Continuation lines (category, rate, fee) follow their transaction and must not
// leak onto the next one, including across a page break.
func TestVisecaPDF_ContinuationLinesStayWithTheirTransaction(t *testing.T) {
	text := `Date de                                   Montant en
Date       valeur Détails                 Monnaie     Montant         CHF
1234 56XX XXXX 7890 Visa Gold, Jeanne Exemple
Limite de carte CHF 5'000
03.03.26 04.03.26 EXAMPLE SOFTWARE, BERN CH                                     10.00
                  Ordinateurs et logiciels
04.03.26 05.03.26 EXAMPLE SHOP, WWW.EXAMPLE IE       EUR      100.00         101.85
                  Télémarketing, vente directe
                  Taux de conversion 1.00000000 du 04.03.26    CHF     100.00
                  Frais de traitement 1.75%                    CHF       1.85
04.03.26 05.03.26 EXAMPLE SHOP, WWW.EXAMPLE IE       EUR        90.00          91.65
                  Télémarketing, vente directe
                  Taux de conversion 1.00000000 du 04.03.26    CHF      90.00
                  Frais de traitement 1.75%                    CHF       1.65
                   Total intermédiaire de la carte                          203.50
Page 1/3
Date       valeur Détails                 Monnaie     Montant         CHF
                   Report total                                             203.50
1234 56XX XXXX 7890 Visa Gold, Jeanne Exemple
07.03.26 08.03.26 CAFE SA, Berne CH                                            150.00
                  Restaurants, bistros
09.03.26 10.03.26 EXAMPLE APPS, WWW.EXAMPLE IE                                   5.00 -
                  Biens numériques
10.03.26 11.03.26 NO CATEGORY MERCHANT, ZURICH CH                               5.00
Recouvrement de la créance par
Viseca Payment Services SA
`
	adapter := NewAdapter(logging.NewLogrusAdapter("info", "text"), NewMockPDFExtractor(text, nil))
	parsed, err := adapter.Parse(context.Background(), strings.NewReader("x"))
	txs := parsed.Transactions
	require.NoError(t, err)
	require.Len(t, txs, 6)

	want := []string{
		" - Ordinateurs et logiciels",
		" - Télémarketing, vente directe",
		" - Télémarketing, vente directe",
		" - Restaurants, bistros",
		" - Biens numériques",
	}
	// No category line of its own: trailing footer text must not be adopted.
	assert.Equal(t, "NO CATEGORY MERCHANT, ZURICH CH", txs[5].Description)
	for i, suffix := range want {
		assert.Contains(t, txs[i].Description, suffix, "tx %d", i)
		assert.NotContains(t, txs[i].Description, "Frais de traitement", "tx %d", i)
	}
	assert.Equal(t, "1.85", txs[1].Fees.String())
	assert.Equal(t, "1", txs[1].ExchangeRate.String())
	assert.Equal(t, "1.65", txs[2].Fees.String())
}

// An amount of 1,000 or more keeps its thousands, in francs and in the original currency.
func TestVisecaPDF_Thousands(t *testing.T) {
	text := `Date       valeur Détails                 Monnaie     Montant         CHF
23.09.26 24.09.26 EXAMPLE TRAVEL, ZURICH CH                                  1'234.56
24.09.26 25.09.26 EXAMPLE HOTEL, PARIS FR            EUR    2'100.50       2'011.25
25.09.26 26.09.26 EXAMPLE TRAVEL, ZURICH CH                                  1'234.56 -
26.09.26 27.09.26 EXAMPLE JET, GENEVE CH                                1'234'567.80
`
	adapter := NewAdapter(logging.NewLogrusAdapter("info", "text"), NewMockPDFExtractor(text, nil))
	parsed, err := adapter.Parse(context.Background(), strings.NewReader("x"))
	txs := parsed.Transactions
	require.NoError(t, err)
	require.Len(t, txs, 4)

	for i, want := range []string{"1234.56", "2011.25", "1234.56", "1234567.80"} {
		assert.Equal(t, want, txs[i].Amount.Abs().StringFixed(2), "tx %d", i)
	}
	assert.True(t, txs[2].IsCredit())
	assert.Equal(t, "2100.50", txs[1].OriginalAmount.Abs().StringFixed(2))
	assert.Equal(t, "EUR", txs[1].OriginalCurrency)
	assert.Equal(t, "EXAMPLE TRAVEL, ZURICH CH", txs[0].Description)
	assert.Equal(t, "EXAMPLE HOTEL, PARIS FR", txs[1].Description)
}
