package bankparser

import (
	"context"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const selmaHeader = "Date,Description,Bookkeeping No.,Fund,Amount,Currency,Number of Shares\n"

func readSelma(t *testing.T, adapter *SelmaAdapter, rows string) parser.Parsed {
	t.Helper()
	parsed, err := adapter.Parse(context.Background(), strings.NewReader(selmaHeader+rows))
	require.NoError(t, err)
	return parsed
}

// written is what Securities chooses of a transaction.
func written(txs []models.Transaction) []string {
	var got []string
	for _, tx := range txs {
		got = append(got, strings.Join([]string{tx.BookkeepingNumber, tx.Date.Format("01-02"), tx.ValueDate.Format("01-02"),
			tx.Description, tx.PartyName, tx.Investment, tx.Category, tx.Fund, tx.Amount.String(), tx.Fees.String(),
			tx.NumberOfShares.String(), tx.CreditDebit}, "|"))
	}
	return got
}

func TestSelmaKinds(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), `2031-04-01,cash_transfer,71,,640,CHF,
2031-04-02,trade,72,XX0000000009,-321.4,CHF,3.5
2031-04-02,stamp_duty,73,XX0000000009,-0.22,CHF,
2031-04-03,trade,74,XX0000000009,88.6,CHF,1
2031-04-04,dividend,75,XX0000000009,9.1,EUR,6
2031-04-05,selma_fee,76,,-2.7,CHF,
2031-04-06,withholding_tax,77,XX0000000009,-1.9,CHF,6
2031-04-07,corporate_action_cash_compensation,78,XX0000000009,4.3,CHF,0
2031-04-08,cash_transfer,79,,0,CHF,
`)

	assert.Empty(t, parsed.Rejected)
	assert.Equal(t, []string{
		"71|04-01|04-01|cash_transfer|Selma|Income|Revenus Financiers||640|0|0|CRDT",
		"72|04-02|04-02|Buy XX0000000009|XX0000000009|Buy|Investissements|XX0000000009|-321.4|-0.22|3.5|DBIT",
		"74|04-03|04-03|Sell XX0000000009|XX0000000009|Sell|Investissements|XX0000000009|88.6|0|1|CRDT",
		"75|04-04|04-04|dividend|XX0000000009|Dividend|Revenus Financiers|XX0000000009|9.1|0|6|CRDT",
		"76|04-05|04-05|selma_fee|Selma|Expense|Frais Bancaires||-2.7|0|0|DBIT",
		"77|04-06|04-06|withholding_tax|XX0000000009|Tax|Impôts|XX0000000009|-1.9|0|6|DBIT",
		// No kind of its own: the categorizer's answer.
		"78|04-07|04-07|corporate_action_cash_compensation|||Uncategorized|XX0000000009|4.3|0|0|CRDT",
	}, written(parsed.Transactions))
	assert.Equal(t, "EUR", parsed.Transactions[3].Currency)
}

// The library joins a tax to its dividend; camt-csv writes both lines of the file.
func TestSelmaJoinedTaxIsARowAtItsOwnLine(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), `2031-05-01,dividend,81,XX0000000009,20,CHF,6
2031-05-01,selma_fee,82,,-1,CHF,
2031-05-01,withholding_tax,83,XX0000000009,-7,CHF,6
`)

	assert.Equal(t, []string{
		"81|05-01|05-01|dividend|XX0000000009|Dividend|Revenus Financiers|XX0000000009|20|0|6|CRDT",
		"82|05-01|05-01|selma_fee|Selma|Expense|Frais Bancaires||-1|0|0|DBIT",
		"83|05-01|05-01|withholding_tax|XX0000000009|Tax|Impôts|XX0000000009|-7|0|6|DBIT",
	}, written(parsed.Transactions))
}

func TestSelmaSharesWithThousandsApart(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), "2031-06-01,trade,91,XX0000000009,-5,CHF,1'234.5\n")

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "1234.5", parsed.Transactions[0].NumberOfShares.String())
}

func TestSelmaSecurityNames(t *testing.T) {
	logger := logging.NewMockLogger()
	adapter := NewSelma(logger)
	adapter.SetSecurityNames(map[string]string{"XX0000000009": "XX0000000009-Made Up"})
	parsed := readSelma(t, adapter, "2031-07-01,trade,1,XX0000000009,-8,CHF,1\n2031-07-01,trade,2,XX0000000008,-8,CHF,1\n")

	require.Len(t, parsed.Transactions, 2)
	assert.Equal(t, "XX0000000009-Made Up", parsed.Transactions[0].Fund)
	assert.Equal(t, "Made Up", parsed.Transactions[0].PartyName)
	assert.Equal(t, "Made Up", parsed.Transactions[0].Name)
	assert.Equal(t, "XX0000000008", parsed.Transactions[1].Fund) // unknown: left bare, warned
	var warned []any
	for _, e := range logger.GetEntries() {
		if e.Level == "WARN" {
			warned = append(warned, e.Fields[0].Value)
		}
	}
	assert.Equal(t, []any{"XX0000000008"}, warned)
}

func TestSelmaValidateFormat(t *testing.T) {
	adapter := NewSelma(logging.NewMockLogger())
	for name, c := range map[string]struct {
		content string
		want    bool
	}{
		"selma":         {selmaHeader + "2031-08-01,trade,1,XX0000000009,-8,CHF,1\n", true},
		"other columns": {"Foo,Bar\n1,2\n", false},
		"empty":         {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "in.csv")
			require.NoError(t, os.WriteFile(path, []byte(c.content), 0o600))
			valid, err := adapter.ValidateFormat(path)
			require.NoError(t, err)
			assert.Equal(t, c.want, valid)
		})
	}
}

// Every cent of the file is in the output, as an amount or a fee, but for the
// rows that are rejected.
func TestSelmaMoneyAddsUp(t *testing.T) {
	for _, file := range []string{"selma.csv", "selma_fr.csv", "selma_fr_ascii.csv"} {
		t.Run(file, func(t *testing.T) {
			path := filepath.Join("..", "integration", "testdata", file)
			data, err := os.ReadFile(path) // #nosec G304 -- test fixture
			require.NoError(t, err)
			parsed, err := NewSelma(logging.NewMockLogger()).Parse(context.Background(), strings.NewReader(string(data)))
			require.NoError(t, err)

			rejected := map[int]bool{}
			for _, r := range parsed.Rejected {
				rejected[r.Line] = true
			}
			r := csv.NewReader(strings.NewReader(string(data)))
			r.FieldsPerRecord = -1
			header, err := r.Read()
			require.NoError(t, err)
			column := 4 // "Amount"
			if strings.Contains(strings.Join(header, ","), "Montant") {
				column = 5
			}
			want := decimal.Zero
			for {
				record, err := r.Read()
				if err == io.EOF {
					break
				}
				require.NoError(t, err)
				if line, _ := r.FieldPos(0); !rejected[line] {
					want = want.Add(decimal.RequireFromString(record[column]))
				}
			}

			got := decimal.Zero
			for _, tx := range parsed.Transactions {
				got = got.Add(tx.Amount).Add(tx.Fees)
			}
			assert.Equal(t, want.String(), got.String())
		})
	}
}

func TestSelmaDutyWithoutATradeIsARow(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), "2031-09-01,stamp_duty,93,XX0000000009,-0.33,CHF,\n")

	assert.Equal(t, []string{
		"93|09-01|09-01|stamp_duty|XX0000000009|Tax|Impôts|XX0000000009|-0.33|0|0|DBIT",
	}, written(parsed.Transactions))
}

func TestSelmaDutiesGoEachToTheirTrade(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), `2031-10-01,trade,94,XX0000000009,-40,CHF,2
2031-10-01,trade,95,XX0000000009,-70,CHF,3
2031-10-01,stamp_duty,96,XX0000000009,-0.06,CHF,2
2031-10-01,stamp_duty,97,XX0000000009,-0.11,CHF,3
`)

	require.Len(t, parsed.Transactions, 2)
	assert.Equal(t, "-0.06", parsed.Transactions[0].Fees.String())
	assert.Equal(t, "-0.11", parsed.Transactions[1].Fees.String())
}

func TestSelmaRejectsUnreadableShares(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), "2031-11-01,trade,98,XX0000000009,-5,CHF,several\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "quantity"}}, parsed.Rejected)
}

func TestSelmaRejectsUnknownKinds(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), "2031-11-02,merger,99,XX0000000009,5,CHF,1\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "kind"}}, parsed.Rejected)
}

func TestSelmaRejectsNoISIN(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), "2031-11-03,trade,100,NOT-AN-ISIN,-5,CHF,1\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "row"}}, parsed.Rejected)
}

func TestSelmaRejectsUnreadableDate(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), "01.11.2031,trade,101,XX0000000009,-5,CHF,1\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "date"}}, parsed.Rejected)
}

func TestSelmaRejectsUnreadableAmount(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), "2031-11-04,trade,102,XX0000000009,some,CHF,1\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "amount"}}, parsed.Rejected)
}

func TestSelmaRejectsTradeWithoutShares(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), "2031-11-05,trade,103,XX0000000009,-5,CHF,\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "quantity"}}, parsed.Rejected)
}

func TestSelmaRejectsTradeWithoutAmount(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), "2031-11-05,trade,104,XX0000000009,0,CHF,1\n")

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "quantity"}}, parsed.Rejected)
}

func TestSelmaRejectsRaggedRows(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), `2031-11-06,selma_fee,105,,-2,CHF
2031-11-06,selma_fee,106,,-2,CHF,,extra
`)

	assert.Empty(t, parsed.Transactions)
	assert.Equal(t, []parser.Rejection{{Line: 2, Reason: "row"}, {Line: 3, Reason: "row"}}, parsed.Rejected)
}

func TestSelmaDutiesOfOneTradeAreSummed(t *testing.T) {
	parsed := readSelma(t, NewSelma(logging.NewMockLogger()), `2031-12-01,trade,107,XX0000000009,-40,CHF,2
2031-12-01,stamp_duty,108,XX0000000009,-0.5,CHF,
2031-12-01,stamp_duty,109,XX0000000009,-0.7,CHF,
`)

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "-40", parsed.Transactions[0].Amount.String())
	assert.Equal(t, "-1.2", parsed.Transactions[0].Fees.String())
}
