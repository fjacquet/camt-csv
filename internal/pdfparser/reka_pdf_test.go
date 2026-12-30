package pdfparser

import (
	"context"
	"strings"
	"testing"

	"fjacquet/camt-csv/internal/logging"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Invented data, as pdftotext -raw gives it.
const rekaStatement = `Numéro de compte 11-222-333-4
Forme d’argent Reka Reka-Pay
Extrait de compte du 01.01.2026 au 31.12.2026 Page 1 / 2
Date Texte comptable Carte Débit Crédit Solde
05.01.2026 Reka Berne 1’000.00 1’000.00
02.06.2026 Achat chez Schweizer Reisekasse
(Reka) Genossenschaft, Bern
Carte
principale
995.80 4.20
Suite à la page suivante
Schweizer Reisekasse (Reka) Genossenschaft Neuengasse 15 | Postfach | CH-3001 Bern
Extrait de compte du 01.01.2026 au 31.12.2026 Page 2 / 2
Date Texte comptable Carte Débit Crédit Solde
02.06.2026 Remboursement de Schweizer
Reisekasse (Reka) Genossenschaft,
Bern
Carte
principale
995.80 1’000.00
07.07.2026 Achat chez Bahn Exemple, Modeleville Carte
principale
33.00 967.00
02.11.2026 Frais pour la carte principale 12.00 955.00
Suite à la page suivante
`

func parseRekaText(t *testing.T, text string, logger logging.Logger) ([]string, error) {
	t.Helper()
	got, err := ParseWithExtractorAndCategorizer(context.Background(), strings.NewReader("%PDF-"), NewMockPDFExtractor(text, nil), logger, nil)
	var lines []string
	for _, tx := range got {
		assert.Equal(t, "112223334", tx.IBAN)
		assert.Equal(t, "CHF", tx.Currency)
		lines = append(lines, tx.Date.Format("2006-01-02")+" "+tx.Amount.StringFixed(2)+" "+tx.PartyName+" / "+tx.Description)
	}
	return lines, err
}

func TestReka(t *testing.T) {
	logger := logging.NewMockLogger()

	got, err := parseRekaText(t, rekaStatement, logger)

	require.NoError(t, err)
	assert.Equal(t, []string{
		"2026-01-05 1000.00 Reka / Reka Berne",
		"2026-06-02 -995.80 Reka / Achat chez Schweizer Reisekasse (Reka) Genossenschaft, Bern",
		"2026-06-02 995.80 Reka / Remboursement de Schweizer Reisekasse (Reka) Genossenschaft, Bern",
		"2026-07-07 -33.00 Bahn Exemple / Achat chez Bahn Exemple, Modeleville",
		"2026-11-02 -12.00 Reka / Frais pour la carte principale",
	}, got)
	assert.True(t, logger.HasEntry("INFO", "Account of the Reka statement"))
}

// A statement of a later period starts on a balance: the text of its first row says its sense.
func TestReka_StartsOnABalance(t *testing.T) {
	i := strings.Index(rekaStatement, "07.07.2026")

	got, err := parseRekaText(t, rekaStatement[:strings.Index(rekaStatement, "05.01.2026")]+rekaStatement[i:], logging.NewMockLogger())

	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(got[0], "2026-07-07 -33.00 "), got[0])
}

func TestReka_RefusesARowThatItsBalanceDenies(t *testing.T) {
	for name, text := range map[string]string{
		"another amount": strings.Replace(rekaStatement, "33.00 967.00", "34.00 967.00", 1),
		"no amount":      strings.Replace(rekaStatement, "33.00 967.00\n", "", 1),
	} {
		_, err := parseRekaText(t, text, logging.NewMockLogger())
		require.Error(t, err, name)
	}
}
