package lendosphereparser

import (
	"bytes"
	"context"
	"testing"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/xlsx/xlsxtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Invented data only, laid out as the platform does.
func export(t *testing.T, rows ...[]string) *bytes.Reader {
	return bytes.NewReader(xlsxtest.Workbook(t, true,
		append([][]string{{title}, {"Date transaction", "Détail", "Montant (€)"}}, rows...)...))
}

func repaid(capital, interest string) string {
	return "\nRemboursement annuel\u00a0\u00a0« Parc Exemple »\n\n\nCapital remboursé : " + capital + "\u00a0€ · Intérêts versés : " + interest + "\u00a0€\n"
}

func TestParse(t *testing.T) {
	logger := logging.NewMockLogger()

	got, err := Parse(context.Background(), export(t,
		[]string{"06/12/2026", repaid("1\u00a0000,00", "50,00"), "1050.0"},
		[]string{"06/06/2026", repaid("0,00", "50,00"), "50.0"},
		[]string{"02/01/2026", "\nOffre de prêt\u00a0\u00a0« Parc Exemple »\n", "-1000.0"},
		[]string{"01/01/2026", "\nCrédit par carte bancaire\n", "1500.0"},
	), logger, nil)

	require.NoError(t, err)
	require.Len(t, got, 3, "lending is no movement")
	var lines []string
	for _, tx := range got {
		lines = append(lines, tx.Date.Format("2006-01-02")+" "+tx.Amount.StringFixed(2)+" "+tx.PartyName+" / "+tx.Category+" / "+tx.Description)
		assert.Equal(t, "lendosphere", tx.AccountKey)
	}
	assert.Equal(t, []string{
		"2026-12-06 50.00 Lendosphere / Revenus Financiers / Intérêts : Parc Exemple (capital rendu : 1000.00 EUR)",
		"2026-06-06 50.00 Lendosphere / Revenus Financiers / Intérêts : Parc Exemple",
		"2026-01-01 1500.00 Versement Lendosphere / Transferts / Crédit par carte bancaire",
	}, lines)

	info := logger.GetEntriesByLevel("INFO")
	require.NotEmpty(t, info)
	values := map[string]any{}
	for _, f := range info[0].Fields {
		values[f.Key] = f.Value
	}
	assert.Equal(t, map[string]any{"balance": "1600.00", "available": "1600.00", "lent": "0.00"}, values)
}

// A row left out in silence would make the balance wrong.
func TestParse_RefusesWhatItDoesNotUnderstand(t *testing.T) {
	for name, row := range map[string][]string{
		"unknown kind":       {"01/01/2026", "Frais de dossier", "-5.0"},
		"sums do not add up": {"01/01/2026", repaid("10,00", "1,00"), "12.0"},
		"no amount":          {"01/01/2026", "Crédit par carte bancaire"},
	} {
		_, err := Parse(context.Background(), export(t, row), logging.NewMockLogger(), nil)
		require.Error(t, err, name)
	}
}
