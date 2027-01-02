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
4627 23XX XXXX 4748 Visa Gold, Frederic Jacquet
Limite de carte CHF 5'000
23.09.26 24.09.26 MICROSOFT#G1, MSBILL.INFO CH                                  12.70
                  Ordinateurs et logiciels
24.09.26 25.09.26 IMMUNOTEC, WWW.IMMUNOTEC IE        EUR      111.74         108.60
                  Télémarketing, vente directe
                  Taux de conversion 0.95545395 du 24.09.26    CHF     106.75
                  Frais de traitement 1.75%                    CHF       1.85
24.09.26 25.09.26 IMMUNOTEC, WWW.IMMUNOTEC IE        EUR       97.99          95.25
                  Télémarketing, vente directe
                  Taux de conversion 0.95545395 du 24.09.26    CHF      93.60
                  Frais de traitement 1.75%                    CHF       1.65
                   Total intermédiaire de la carte                          216.55
Page 1/3
Date       valeur Détails                 Monnaie     Montant         CHF
                   Report total                                             216.55
4627 23XX XXXX 4748 Visa Gold, Frederic Jacquet
27.09.26 28.09.26 HDRS SA, Vevey CH                                            160.00
                  Restaurants, bistros
19.10.26 24.09.26 APPLE.COM/BILL, ITUNES.COM IE                                  8.35 -
                  Biens numériques
20.10.26 21.10.26 NO CATEGORY MERCHANT, ZURICH CH                               5.00
Recouvrement de la créance par
Viseca Payment Services SA
`
	adapter := NewAdapter(logging.NewLogrusAdapter("info", "text"), NewMockPDFExtractor(text, nil))
	txs, err := adapter.Parse(context.Background(), strings.NewReader("x"))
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
	assert.Equal(t, "0.95545395", txs[1].ExchangeRate.String())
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
	txs, err := adapter.Parse(context.Background(), strings.NewReader("x"))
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
