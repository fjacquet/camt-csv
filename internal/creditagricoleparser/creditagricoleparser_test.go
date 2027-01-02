package creditagricoleparser

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/xlsx/xlsxtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Invented data only.
var download = [][]string{
	{"Téléchargement du 30/12/2026"},
	{"M.       MODELE JEAN"},
	{"Compte de Dépôt n° 70000001111"},
	{"", "Solde au 30/12/2026", " 1\u202f059,25 €"},
	{"Liste des opérations du compte entre le 01/01/2026 et le 30/12/2026"},
	{"Date d'opération", "Libellé", "Débit euros", "Crédit euros"},
	{"28/12/2026", "Virement en votre faveur - remboursement du ca - remboursement du cadeau", "", "33.0"},
	{"26/12/2026", "Virement en votre faveur - DE MME      EXEMPLE LEA", "", "50.0"},
	{"05/12/2026", "Cotisation - Offre Compte Service", "12.48"},
	{"M.       MODELE PAUL"},
	{"Livret Exemple carte n° 70000002222"},
	{"", "Solde au 30/12/2026", " 14\u202f780,39 €"},
	{"Aucune opération effectuée sur ce compte sur la période renseignée"},
}

func TestParse(t *testing.T) {
	logger := logging.NewMockLogger()

	parsed, err := Parse(context.Background(), bytes.NewReader(xlsxtest.Workbook(t, false, download...)), logger, nil)

	require.NoError(t, err)
	got := parsed.Transactions
	require.Len(t, got, 3)
	assert.Equal(t, "33.00", got[0].Amount.StringFixed(2))
	assert.Equal(t, "Virement reçu", got[0].PartyName)
	assert.Equal(t, "Virement en votre faveur - remboursement du cadeau", got[0].Description)
	assert.Equal(t, "Exemple Lea", got[1].PartyName)
	assert.Equal(t, "-12.48", got[2].Amount.StringFixed(2))
	assert.Equal(t, "2026-12-05", got[2].Date.Format("2006-01-02"))
	for _, tx := range got {
		assert.Equal(t, "70000001111", tx.IBAN)
		assert.Equal(t, "EUR", tx.Currency)
	}

	var openings []any
	for _, e := range logger.GetEntriesByLevel("INFO") {
		for _, f := range e.Fields {
			if f.Key == "opening_balance" {
				openings = append(openings, f.Value)
			}
		}
	}
	assert.Equal(t, []any{"988.73", "14780.39"}, openings)
}

func TestPartyOfALabel(t *testing.T) {
	for label, want := range map[string]string{
		"Virement émis - WEB JEAN MODELE loye - loyer de mai":               "Jean Modele",
		"Virement émis - WEB jean modele loyer\nloyer":                      "jean modele",
		"Virement émis - VIR INST vers jean modele - merci":                 "jean modele",
		"Virement émis - un message":                                        "Virement émis",
		"Virement en votre faveur - SOCIETE EXEMPLE SA - facture 12":        "Societe Exemple Sa",
		"Virement en votre faveur - merci encore":                           "Virement reçu",
		"Prélèvement - AUTOROUTES EXEMPLE - Télépéage - 072026":             "Autoroutes Exemple",
		"Frais - Cotisation carte 000000XXXXX0000 - Fourniture d'une carte": "Crédit Agricole",
		"Intérêts créditeurs - PS EXEMPLE":                                  "Crédit Agricole",
		"Remise de chèque - 0000001":                                        "Remise de chèque",
		"Retrait mur d'argent - EXEMPLEVILLE 000000":                        "Retrait mur d'argent",
	} {
		party, _ := read(label)
		assert.Equal(t, want, party, label)
	}
}

func TestParse_Refuses(t *testing.T) {
	both := append(append([][]string{}, download[:6]...), []string{"28/12/2026", "x", "1.0", "1.0"})
	for name, rows := range map[string][][]string{"another workbook": {{"Hello"}}, "debit and credit": both} {
		_, err := Parse(context.Background(), bytes.NewReader(xlsxtest.Workbook(t, false, rows...)), logging.NewMockLogger(), nil)
		require.Error(t, err, name)
	}
}

func TestValidateFormat(t *testing.T) {
	a := NewAdapter(logging.NewMockLogger())
	for name, c := range map[string]struct {
		data []byte
		want bool
	}{
		"download.xlsx": {xlsxtest.Workbook(t, false, download...), true},
		"other.xlsx":    {xlsxtest.Workbook(t, false, []string{"Hello"}), false},
		"text.csv":      {[]byte("Date;Montant\n"), false},
	} {
		path := filepath.Join(t.TempDir(), name)
		require.NoError(t, os.WriteFile(path, c.data, 0o600))
		got, err := a.ValidateFormat(path)
		require.NoError(t, err)
		assert.Equal(t, c.want, got, name)
	}
}
