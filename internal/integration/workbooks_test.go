package integration

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"fjacquet/camt-csv/internal/container"
	"fjacquet/camt-csv/internal/xlsx/xlsxtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The workbooks of Crédit Agricole and Lendosphere, built from the rows below so
// that they can be read in review. This file alone knows how one is built. All
// the data is made up.

// workbook writes rows as an XLSX file and returns its path.
func workbook(t *testing.T, inline bool, rows [][]string) string {
	t.Helper()
	return writeFile(t, xlsxtest.Workbook(t, inline, rows...))
}

func writeFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "made-up.xlsx")
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}

var creditAgricoleHeader = []string{"Date d'opération", "Libellé", "Débit euros", "Crédit euros"}

// Three accounts in one sheet, the last one without operation. The amounts are
// texts with narrow no-break spaces, or plain numbers.
var creditAgricoleRows = [][]string{
	{"Téléchargement du 30/12/2026"},
	{"M.       FICTIF CAMILLE"},
	{"Compte de Dépôt n° 90000001234"},
	{"", "Solde au 30/12/2026", " 2\u202f345,67\u202f€"},
	{"Liste des opérations du compte entre le 01/01/2026 et le 30/12/2026"},
	creditAgricoleHeader,
	// Received from a person, from a firm in capitals, with a message typed.
	{"29/12/2026", "Virement en votre faveur - DE M.        INVENTE NOE - cadeau", "", "50.0"},
	{"28/12/2026", "Virement en votre faveur - DE MME OU MLLE IMAGINE ZOE", "", "25,00\u202f€"},
	{"28/12/2026", "Virement en votre faveur - DE M OU MME FICTIF ALEX", "", "10.0"},
	{"27/12/2026", "Virement en votre faveur - ATELIERS FICTIFS SA - facture 12", "", "1\u202f234,56\u202f€"},
	{"26/12/2026", "Virement en votre faveur - remboursement du bil - remboursement du billet", "", "33.0"},
	// Sent from the web with a message cut short, to somebody, to nobody.
	{"24/12/2026", "Virement émis - WEB NOE INVENTE loye - loyer de janvier", "750.0"},
	{"23/12/2026", "Virement émis - VIR INST vers zoe imagine - merci", "-20,00\u202f€"},
	{"22/12/2026", "Virement émis - un simple message", "-15.5"},
	// Debited, with and without a sign.
	{"20/12/2026", "Prélèvement - PEAGES INVENTES - Télépéage - 122026", "-42,10\u202f€"},
	{"19/12/2026", "Prélèvement - EAUX IMAGINAIRES - contrat 0000", "31.4"},
	// What the bank takes or pays itself.
	{"18/12/2026", "Frais - Cotisation carte 000000XXXXX0000 - Fourniture d'une carte", "2.5"},
	{"17/12/2026", "Cotisation - Offre Compte Service", "12,48\u202f€"},
	{"16/12/2026", "Intérêts créditeurs - PS FICTIF", "", "0.37"},
	// A credit written with a minus sign comes out positive today.
	{"15/12/2026", "Intérêts débiteurs", "", "-0.11"},
	// A kind alone, a label on two lines, a message written twice.
	{"15/12/2026", "Remise de chèque", "", "80.0"},
	{"14/12/2026", "Retrait mur d'argent\nVILLEFICTIVE 000000", "60.0"},
	{"13/12/2026", "Prélèvement\nASSURANCES CHIMERIQUES\ncotisation auto\ncotisation auto", "99.9"},
	// Two equal payments of one day are two payments.
	{"12/12/2026", "Prélèvement - PEAGES INVENTES - Télépéage", "8.2"},
	{"12/12/2026", "Prélèvement - PEAGES INVENTES - Télépéage", "8.2"},
	{"M.       FICTIF DOMINIQUE"},
	{"Livret Imaginaire n° 90000005678"},
	{"", "Solde au 30/12/2026", " 14\u202f000,00\u202f€"},
	creditAgricoleHeader,
	{"11/12/2026", "Virement en votre faveur - DE MR FICTIF CAMILLE", "", "1\u202f000,00\u202f€"},
	{"M.       FICTIF DOMINIQUE"},
	{"Compte Chimérique carte n°90000009999"},
	{"", "Solde au 30/12/2026", " 0,00\u202f€"},
	{"Aucune opération effectuée sur ce compte sur la période renseignée"},
}

func lendosphereRows(rows ...[]string) [][]string {
	return append([][]string{{"Lendosphere - Mes transactions"}, {"Date transaction", "Détail", "Montant (€)"}}, rows...)
}

func repayment(project, capital, interest string) string {
	return "\nRemboursement annuel\u00a0\u00a0« " + project + " »\n\n\nCapital remboursé : " + capital +
		"\u00a0€ · Intérêts versés : " + interest + "\u00a0€\n"
}

func lendosphereExport() [][]string {
	return lendosphereRows(
		// Capital and interest, interest alone, capital alone (left out).
		[]string{"20/12/2026", repayment("Toiture Fictive", "1\u00a0000,00", "45,30"), "1045.3"},
		[]string{"20/09/2026", repayment("Toiture Fictive", "0,00", "45,30"), "45.3"},
		[]string{"15/09/2026", repayment("Moulin Imaginaire", "200,00", "0,00"), "200.0"},
		// Two equal rows are two payments.
		[]string{"15/06/2026", repayment("Moulin Imaginaire", "0,00", "7,25"), "7.25"},
		[]string{"15/06/2026", repayment("Moulin Imaginaire", "0,00", "7,25"), "7.25"},
		// A loan offer is left out.
		[]string{"02/01/2026", "\nOffre de prêt\u00a0\u00a0« Moulin Imaginaire »\n", "-500.0"},
		[]string{"02/01/2026", "\nOffre de prêt\u00a0\u00a0« Toiture Fictive »\n", "-1000.0"},
		[]string{"01/01/2026", "\nCrédit par carte bancaire\n", "1500.0"},
	)
}

// TestWorkbooksRefused holds which workbooks give an error and no transaction.
func TestWorkbooksRefused(t *testing.T) {
	var docx bytes.Buffer
	z := zip.NewWriter(&docx)
	_, err := z.Create("word/document.xml")
	require.NoError(t, err)
	require.NoError(t, z.Close())

	creditAgricole := func(row ...string) string {
		return workbook(t, false, [][]string{
			creditAgricoleRows[0], creditAgricoleRows[2], creditAgricoleHeader,
			{"02/12/2026", "Cotisation", "1.0"}, row,
		})
	}
	lendosphere := func(row ...string) string {
		return workbook(t, true, lendosphereRows(
			[]string{"02/12/2026", "Crédit par carte bancaire", "10.0"}, row))
	}
	other := workbook(t, false, [][]string{{"Liste de courses"}, {"01/12/2026", "Pain", "1.0"}})
	notASheet := writeFile(t, docx.Bytes())

	app := newApp(t, outputCase{})
	for name, c := range map[string]struct {
		parser container.ParserType
		path   string
	}{
		"debit and credit":         {container.CreditAgricole, creditAgricole("01/12/2026", "Cotisation", "1.0", "1.0")},
		"unreadable amount, CA":    {container.CreditAgricole, creditAgricole("01/12/2026", "Cotisation", "douze")},
		"unknown kind":             {container.Lendosphere, lendosphere("01/12/2026", "Frais de dossier", "-5.0")},
		"unreadable amount, Lendo": {container.Lendosphere, lendosphere("01/12/2026", "Crédit par carte bancaire", "douze")},
		"sums do not add up":       {container.Lendosphere, lendosphere("01/12/2026", repayment("Toiture Fictive", "10,00", "1,00"), "12.0")},
		"another workbook, CA":     {container.CreditAgricole, other},
		"another workbook, Lendo":  {container.Lendosphere, other},
		"a text document, CA":      {container.CreditAgricole, notASheet},
		"a text document, Lendo":   {container.Lendosphere, notASheet},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := app.GetParser(c.parser)
			require.NoError(t, err)
			f, err := os.Open(c.path)
			require.NoError(t, err)
			defer func() { require.NoError(t, f.Close()) }()

			parsed, err := p.Parse(context.Background(), f)
			assert.Error(t, err)
			assert.Empty(t, parsed.Transactions)
		})
	}
}
