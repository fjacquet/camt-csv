package integration

import (
	"context"
	"database/sql"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"fjacquet/camt-csv/internal/common"
	"fjacquet/camt-csv/internal/config"
	"fjacquet/camt-csv/internal/container"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/pdfparser"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// These tests hold what the readers write, through detection, Parse and the
// formatter only, so that they outlive the readers themselves. All the data in
// testdata and in workbooks_test.go is made up.

// The learnt mappings of the tests, so that the expected files hold the name and
// the direction each reader gives the categorizer. Money out is looked up in the
// debtors, money in in the creditors, and each name has its own category.
// "Out Prefix Kept" is the answer for a CAMT name whose method prefix is left on,
// so it is in no expected file.
const (
	debtors = `
Alpha Bakery: Out Alpha
Boulangerie Alpha: Out Boulangerie
Gamma Rent: Out Rent
Friend Behind Prefix: Out Friend
PMT TWINT Friend Behind Prefix: Out Prefix Kept
Delta Last: Out Delta
Peages Inventes: Out Tolls
Noe Invente: Out Noe
Crédit Agricole: Out Bank
mystery_kind: Out Mystery
Revolut Investment - ALPHA: Out Invest
Revolut Crypto - BTC: Out Crypto
To CHF Holidays: Out Holidays
EXAMPLE SOFTWARE, BERN CH: Out Software
Bahn Exemple: Out Train
`
	creditors = `
Top-Up by card: In TopUp
Recharge: In Recharge
Iota Employer: In Salary
Ateliers Fictifs Sa: In Ateliers
Invente Noe: In Noe
Crédit Agricole: In Bank
Lendosphere: In Lendosphere
Versement Lendosphere: In Versement
Beta Two: In Beta
Delta Refund: In Refund
mystery_kind: In Mystery
Beta Shop: In Beta Shop
Revolut Investment: In Invest Cash
Revolut Crypto - DOT: In Staking
To CHF Holidays: In Holidays
EXAMPLE APPS, WWW.EXAMPLE IE: In Apps
Reka: In Reka
`
)

var update = flag.Bool("update", false, "rewrite testdata/outputs (never testdata/numbers.txt)")

type outputCase struct {
	name      string     // of the expected files
	fixture   string     // in testdata
	rows      [][]string // of a workbook, built in place of a fixture
	parser    container.ParserType
	configure func(t *testing.T, cfg *config.Config)
}

func outputCases() []outputCase {
	return []outputCase{
		{name: "viseca", fixture: "viseca.csv", parser: container.Viseca},
		{name: "viseca_payments", fixture: "viseca.csv", parser: container.Viseca,
			configure: func(_ *testing.T, cfg *config.Config) { cfg.Parsers.Viseca.KeepPayments = true }},
		{name: "revolut_en", fixture: "revolut_en.csv", parser: container.Revolut},
		{name: "revolut_fr", fixture: "revolut_fr.csv", parser: container.Revolut},
		{name: "camt053", fixture: "camt053.xml", parser: container.CAMT},
		{name: "camt053_grouped", fixture: "camt053_grouped.xml", parser: container.CAMT},
		{name: "selma", fixture: "selma.csv", parser: container.Selma},
		{name: "selma_named", fixture: "selma.csv", parser: container.Selma, configure: withSecurityNames},
		{name: "selma_fr", fixture: "selma_fr.csv", parser: container.Selma},
		{name: "selma_fr_ascii", fixture: "selma_fr_ascii.csv", parser: container.Selma},
		{name: "revolut_invest", fixture: "revolut_invest.csv", parser: container.RevolutInvestment},
		{name: "revolut_crypto", fixture: "revolut_crypto.csv", parser: container.RevolutCrypto},
		{name: "debit", fixture: "debit.csv", parser: container.Debit},
		{name: "credit_agricole", rows: creditAgricoleRows, parser: container.CreditAgricole},
		{name: "lendosphere", rows: lendosphereExport(), parser: container.Lendosphere},
		// The PDF fixtures are the text of the document: see parsePDFText.
		{name: "pdf_viseca", fixture: "pdf/viseca.txt", parser: container.PDF},
		{name: "pdf_reka", fixture: "pdf/reka.txt", parser: container.PDF},
		{name: "pdf_other_bank", fixture: "pdf/other_bank.txt", parser: container.PDF},
	}
}

// withSecurityNames gives Selma an iCompta database that knows one security.
func withSecurityNames(t *testing.T, cfg *config.Config) {
	path := filepath.Join(t.TempDir(), "securities.cdb")
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.Exec(`CREATE TABLE ICSecurity (name TEXT);
		CREATE TABLE ICCategory (ID, name);
		CREATE TABLE ICTransaction (ID, lastModificationDate, date, name, comment, amount, payee, investmentTransactionInfo);
		CREATE TABLE ICTransactionSplit (ID, lastModificationDate, "transaction", amount, category, linkedSplit);
		INSERT INTO ICSecurity VALUES ('XX0000000001-Made Up Fund')`)
	require.NoError(t, err)
	cfg.Parsers.Selma.ICComptaDB = path
}

// newApp returns the application of a case, with AI off and the mappings above.
func newApp(t *testing.T, c outputCase) *container.Container {
	t.Helper()
	t.Setenv("TEST_MODE", "true")

	// Absolute paths: a relative one would be looked up in the repository's
	// database directory and in the home directory.
	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.Log.Level = "error"
	cfg.Categories.File = filepath.Join(dir, "categories.yaml") // none
	cfg.Categories.CreditorsFile = filepath.Join(dir, "creditors.yaml")
	cfg.Categories.DebtorsFile = filepath.Join(dir, "debtors.yaml")
	require.NoError(t, os.WriteFile(cfg.Categories.CreditorsFile, []byte(creditors), 0o600))
	require.NoError(t, os.WriteFile(cfg.Categories.DebtorsFile, []byte(debtors), 0o600))
	if c.configure != nil {
		c.configure(t, cfg)
	}

	app, err := container.NewContainer(cfg)
	require.NoError(t, err)
	t.Cleanup(app.Close)
	return app
}

// parseFixture reads a fixture as the convert command does.
func parseFixture(t *testing.T, c outputCase) (*container.Container, []models.Transaction) {
	t.Helper()
	app := newApp(t, c)
	path := filepath.Join("testdata", c.fixture)
	if c.parser == container.PDF {
		return app, parsePDFText(t, app, path)
	}
	if c.rows != nil {
		path = workbook(t, c.rows)
	}
	p, parserType, err := app.DetectParser(path)
	require.NoError(t, err)
	require.Equal(t, c.parser, parserType)

	f, err := os.Open(path) // #nosec G304 -- test fixture
	require.NoError(t, err)
	defer func() { require.NoError(t, f.Close()) }()

	parsed, err := p.Parse(context.Background(), f)
	transactions := parsed.Transactions
	require.NoError(t, err)
	return app, transactions
}

// parsePDFText gives the PDF reader the text of a fixture in place of what
// pdftotext would extract. A form feed starts a page.
func parsePDFText(t *testing.T, app *container.Container, path string) []models.Transaction {
	t.Helper()
	p := pdfparser.NewAdapter(app.GetLogger(), pdfparser.NewMockPDFExtractor(readOutput(t, path), nil))
	p.SetCategorizer(app.GetCategorizer())
	parsed, err := p.Parse(context.Background(), strings.NewReader("%PDF-"))
	require.NoError(t, err)
	return parsed.Transactions
}

func TestOutputs(t *testing.T) {
	for _, c := range outputCases() {
		t.Run(c.name, func(t *testing.T) {
			app, transactions := parseFixture(t, c)
			for _, format := range []string{"standard", "icompta"} {
				f, err := app.GetFormatterRegistry().Get(format)
				require.NoError(t, err)

				path := filepath.Join(t.TempDir(), "out.csv")
				require.NoError(t, common.WriteTransactionsToCSVWithFormatter(
					transactions, path, app.GetLogger(), f, f.Delimiter()))
				var accounts []models.Transaction
				if format == "standard" {
					accounts = transactions
				}
				got := mask(t, readOutput(t, path), f.Delimiter(), accounts)

				expected := filepath.Join("testdata", "outputs", c.name+"."+format+".csv")
				if *update {
					require.NoError(t, os.MkdirAll(filepath.Dir(expected), 0o750))
					require.NoError(t, os.WriteFile(expected, []byte(got), 0o600))
				}
				assert.Equal(t, readOutput(t, expected), got, "%s %s", c.name, format)
			}
		})
	}
}

func readOutput(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) // #nosec G304 -- test file
	require.NoError(t, err)
	return string(data)
}

// mask replaces what changes from one run to the next: a Number, which is a
// random id for some readers ("*" when present, empty when absent).
//
// When accounts is given, it also appends a column that only this test has: the
// AccountKey of each row, which names the CSV of each account in a directory
// conversion and is in no output format.
func mask(t *testing.T, output string, delimiter rune, accounts []models.Transaction) string {
	t.Helper()
	reader := csv.NewReader(strings.NewReader(output))
	reader.Comma = delimiter
	records, err := reader.ReadAll()
	require.NoError(t, err)

	number := slices.Index(records[0], "Number")
	require.GreaterOrEqual(t, number, 0)
	seen := map[string]bool{}
	for _, record := range records[1:] {
		if record[number] != "" {
			require.False(t, seen[record[number]], "two rows with Number %q", record[number])
			seen[record[number]] = true
			record[number] = "*"
		}
	}

	if accounts != nil {
		require.Len(t, records, len(accounts)+1)
		records[0] = append(records[0], "(AccountKey)")
		for i, tx := range accounts {
			records[i+1] = append(records[i+1], tx.AccountKey)
		}
	}

	var masked strings.Builder
	writer := csv.NewWriter(&masked)
	writer.Comma = delimiter
	require.NoError(t, writer.WriteAll(records))
	return masked.String()
}

// TestBookkeepingNumbersNeverChange holds the number of each row that has one.
// iCompta recognises a line it has already imported by this number: if one
// changes, the same payment is imported twice. No flag or code here writes
// testdata/numbers.txt. The rule: a line may be added or removed in the commit
// of an accepted difference that adds or removes a row; an existing line never
// changes.
func TestBookkeepingNumbersNeverChange(t *testing.T) {
	var got strings.Builder
	for _, c := range outputCases() {
		_, transactions := parseFixture(t, c)
		for _, tx := range transactions {
			if tx.BookkeepingNumber != "" {
				fmt.Fprintf(&got, "%s %s %s\n", c.name, tx.Date.Format(time.DateOnly), tx.BookkeepingNumber)
			}
		}
	}
	assert.Equal(t, readOutput(t, filepath.Join("testdata", "numbers.txt")), got.String())
}
