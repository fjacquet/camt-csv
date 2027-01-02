package bankparser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"

	"github.com/fjacquet/go-bankfiles/statement"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const visecaHeader = "TransactionId,CardId,Date,ValutaDate,Amount,Currency,OriginalAmount," +
	"OriginalCurrency,MerchantName,MerchantPlace,MerchantCountry,StateType,Details,Type,Exchange Rate"

// visecaCSV assembles a made-up Viseca export from the given data rows.
func visecaCSV(rows ...string) string {
	return visecaHeader + "\n" + strings.Join(rows, "\n") + "\n"
}

// visecaRow is a booked purchase in CHF.
func visecaRow(id, card, amount string) string {
	return id + "," + card + ",2026-03-02 10:15:00,2026-03-03 00:00:00," + amount +
		",CHF,,,Alpha Bakery,,,BOOKED,ALPHA BAKERY,merchant,"
}

// byRef gives one transaction of each row, told apart by its reference.
func byRef(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	return []models.Transaction{{BookkeepingNumber: row.Ref}}, "", nil
}

func read(t *testing.T, convert Converter, csv string) (parser.Parsed, *logging.MockLogger) {
	t.Helper()
	logger := logging.NewMockLogger()
	parsed, err := New(logger, "viseca", convert).Parse(context.Background(), strings.NewReader(csv))
	require.NoError(t, err)
	return parsed, logger
}

func refs(transactions []models.Transaction) []string {
	var got []string
	for _, tx := range transactions {
		got = append(got, tx.BookkeepingNumber)
	}
	return got
}

// The library groups the rows by account and currency.
func TestRowsKeepTheOrderOfTheFile(t *testing.T) {
	parsed, _ := read(t, byRef, visecaCSV(
		visecaRow("A", "CARD-1", "1.00"),
		visecaRow("B", "CARD-2", "2.00"),
		visecaRow("C", "CARD-1", "3.00"),
		strings.Replace(visecaRow("D", "CARD-2", "4.00"), ",CHF,", ",EUR,", 1),
		visecaRow("E", "CARD-2", "5.00"),
	))

	assert.Equal(t, []string{"A", "B", "C", "D", "E"}, refs(parsed.Transactions))
}

func TestEqualPaymentsAreBothWritten(t *testing.T) {
	parsed, _ := read(t, byRef, visecaCSV(
		visecaRow("A", "CARD-1", "12.50"),
		visecaRow("B", "CARD-1", "12.50"),
	))

	assert.Equal(t, []string{"A", "B"}, refs(parsed.Transactions))
}

func TestLeftOutRowsAreCountedByReason(t *testing.T) {
	leaveOut := func(statement.Statement, statement.Row) ([]models.Transaction, string, error) {
		return nil, "amount zero", nil
	}
	parsed, logger := read(t, leaveOut, visecaCSV(
		visecaRow("A", "CARD-1", "0.00"),
		visecaRow("B", "CARD-1", "0.00"),
	))

	// Empty and not nil: the writer refuses nil.
	assert.NotNil(t, parsed.Transactions)
	assert.Empty(t, parsed.Transactions)

	var counts []any
	for _, e := range logger.GetEntries() {
		if e.Level == "INFO" && e.Message == "Rows left out" {
			counts = append(counts, e.Fields[0].Value, e.Fields[1].Value)
		}
	}
	assert.Equal(t, []any{"amount zero", 2}, counts)
}

// A row that cannot be read is named by its line, never by its content.
func TestUnreadableRowIsRejected(t *testing.T) {
	parsed, _ := read(t, byRef, visecaCSV(
		visecaRow("A", "CARD-1", "1.00"),
		visecaRow("B", "CARD-1", "not-an-amount"),
		"C,CARD-1,2026-01-01,ragged",
	))

	assert.Equal(t, []string{"A"}, refs(parsed.Transactions))
	assert.Equal(t, []parser.Rejection{{Line: 3, Reason: "amount"}, {Line: 4, Reason: "row"}}, parsed.Rejected)
}

func TestErrorComesWithoutTransactions(t *testing.T) {
	fail := func(statement.Statement, statement.Row) ([]models.Transaction, string, error) {
		return []models.Transaction{{}}, "", errors.New("fault")
	}
	for name, adapter := range map[string]*Adapter{
		"converter": New(logging.NewMockLogger(), "viseca", fail),
		"library":   New(logging.NewMockLogger(), "revolut", byRef), // not its columns
	} {
		t.Run(name, func(t *testing.T) {
			parsed, err := adapter.Parse(context.Background(), strings.NewReader(visecaCSV(visecaRow("A", "CARD-1", "1.00"))))
			require.Error(t, err)
			assert.Empty(t, parsed.Transactions)
			assert.NotContains(t, err.Error(), "ALPHA")
		})
	}
}

func TestValidateFormat(t *testing.T) {
	adapter := New(logging.NewMockLogger(), "viseca", byRef)
	for name, c := range map[string]struct {
		content string
		want    bool
	}{
		"viseca":  {"\ufeff" + visecaCSV(visecaRow("A", "CARD-1", "1.00")), true},
		"long":    {visecaCSV(strings.Repeat(visecaRow("A", "CARD-1", "1.00")+"\n", 100)), true},
		"selma":   {"Date,Description,Bookkeeping No.,Fund,Amount,Currency,Number of Shares\n", false},
		"revolut": {"Type,Product,Started Date,Completed Date,Description,Amount,Fee,Currency,State,Balance\n", false},
		"empty":   {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "in.csv")
			require.NoError(t, os.WriteFile(file, []byte(c.content), 0o600))

			valid, err := adapter.ValidateFormat(file)

			require.NoError(t, err)
			assert.Equal(t, c.want, valid)
		})
	}

	_, err := adapter.ValidateFormat(filepath.Join(t.TempDir(), "absent.csv"))
	assert.Error(t, err)
}

func TestCancelledContextGivesNoTransactions(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	parsed, err := New(logging.NewMockLogger(), "viseca", byRef).
		Parse(ctx, strings.NewReader(visecaCSV(visecaRow("A", "CARD-1", "1.00"))))

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, parsed.Transactions)
}
