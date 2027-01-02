package bankparser

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"

	"github.com/fjacquet/go-bankfiles/statement"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const debitHeader = "Bénéficiaire;Date;Montant;Monnaie;Buchungs-Nr.;Referenznummer;Status Kontoführung"

// debitRow is a made-up payment of the given date and amount.
func debitRow(date, amount string) string {
	return "PMT CARTE Kappa Kiosk;" + date + ";" + amount + ";CHF;700001;R-1;Booked"
}

func readDebit(t *testing.T, rows ...string) parser.Parsed {
	t.Helper()
	file := debitHeader + "\n" + strings.Join(rows, "\n") + "\n"
	parsed, err := NewDebit(logging.NewMockLogger()).Parse(context.Background(), strings.NewReader(file))
	require.NoError(t, err)
	return parsed
}

func TestDebitRow(t *testing.T) {
	parsed := readDebit(t, debitRow("14.02.2026", "-8,35"), "Lambda Ltd;15.02.2026;91,20;CHF;700002;;")

	require.Empty(t, parsed.Rejected)
	require.Len(t, parsed.Transactions, 2)
	out, in := parsed.Transactions[0], parsed.Transactions[1]
	assert.Equal(t, "Kappa Kiosk", out.Description)
	assert.Equal(t, "-8.35", out.Amount.String())
	assert.Equal(t, models.TransactionTypeDebit, out.CreditDebit)
	assert.Equal(t, "R-1", out.EntryReference)
	assert.Equal(t, "Booked", out.Status)
	assert.Empty(t, out.BookkeepingNumber)
	assert.Empty(t, out.Name)
	assert.Equal(t, time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC), out.Date)
	assert.Equal(t, out.Date, out.ValueDate)
	assert.Equal(t, "Lambda Ltd", in.Description)
	assert.Equal(t, models.TransactionTypeCredit, in.CreditDebit)
}

func TestDebitZeroAmountIsLeftOut(t *testing.T) {
	parsed := readDebit(t, debitRow("14.02.2026", "0,00"))

	assert.Empty(t, parsed.Rejected)
	assert.Empty(t, parsed.Transactions)
}

func TestDebitValidateFormat(t *testing.T) {
	adapter := NewDebit(logging.NewMockLogger())
	row := debitRow("14.02.2026", "-8,35") + "\n"
	for name, c := range map[string]struct {
		content string
		want    bool
	}{
		"debit":           {debitHeader + "\n" + row, true},
		"byte-order mark": {"\ufeff" + debitHeader + "\n" + row, true},
		"four columns":    {"Bénéficiaire;Date;Montant;Monnaie\n", true},
		"no amount":       {"Bénéficiaire;Date;Monnaie\nKappa;14.02.2026;CHF\n", false},
		"other CSV":       {"One;Two\n1;2\n", false},
		"empty":           {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "in.csv")
			require.NoError(t, os.WriteFile(file, []byte(c.content), 0o600))

			valid, err := adapter.ValidateFormat(file)

			require.NoError(t, err)
			assert.Equal(t, c.want, valid)
		})
	}
}

func TestDebitOtherFileIsRefused(t *testing.T) {
	parsed, err := NewDebit(logging.NewMockLogger()).Parse(context.Background(), strings.NewReader("One;Two\n1;2\n"))

	require.ErrorIs(t, err, parser.ErrFormatNotRecognized)
	assert.Empty(t, parsed.Transactions)
}

func TestDebitHeaderAloneGivesNoRows(t *testing.T) {
	parsed := readDebit(t)

	assert.Empty(t, parsed.Rejected)
	assert.Empty(t, parsed.Transactions)
}

func TestDebitUnreadableDateIsRejected(t *testing.T) {
	parsed := readDebit(t, debitRow("14.02.2026", "-8,35"), debitRow("soon", "-1,10"))

	assert.Len(t, parsed.Transactions, 1)
	assert.Equal(t, []parser.Rejection{{Line: 3, Reason: "date"}}, parsed.Rejected)
}

func TestDebitEmptyDateIsRejected(t *testing.T) {
	parsed := readDebit(t, debitRow("14.02.2026", "-8,35"), debitRow("", "-1,10"))

	assert.Len(t, parsed.Transactions, 1)
	assert.Equal(t, []parser.Rejection{{Line: 3, Reason: "date"}}, parsed.Rejected)
}

func TestDebitUnreadableAmountIsRejected(t *testing.T) {
	parsed := readDebit(t, debitRow("14.02.2026", "-8,35"), debitRow("14.02.2026", "abc"))

	assert.Len(t, parsed.Transactions, 1)
	assert.Equal(t, []parser.Rejection{{Line: 3, Reason: "amount"}}, parsed.Rejected)
}

func TestDebitEmptyAmountIsRejected(t *testing.T) {
	parsed := readDebit(t, debitRow("14.02.2026", "-8,35"), debitRow("14.02.2026", ""))

	assert.Len(t, parsed.Transactions, 1)
	assert.Equal(t, []parser.Rejection{{Line: 3, Reason: "amount"}}, parsed.Rejected)
}

func TestDebitUnknownCurrencyIsRejected(t *testing.T) {
	parsed := readDebit(t, debitRow("14.02.2026", "-8,35"), "Kappa;14.02.2026;-1,10;ZZZZ;700003;R-3;Booked")

	assert.Len(t, parsed.Transactions, 1)
	assert.Equal(t, []parser.Rejection{{Line: 3, Reason: "currency"}}, parsed.Rejected)
}

func TestDebitCurrencyInAmountIsRejected(t *testing.T) {
	parsed := readDebit(t, debitRow("14.02.2026", "-8,35"), debitRow("14.02.2026", "-1,10 CHF"))

	assert.Len(t, parsed.Transactions, 1)
	assert.Equal(t, []parser.Rejection{{Line: 3, Reason: "amount"}}, parsed.Rejected)
}

// A bank writes dates one way and amounts one way in a file.
func TestDebitFileFormats(t *testing.T) {
	for name, c := range map[string]struct{ first, second, amount, other string }{
		"dotted, commas": {"03.04.2026", "25.04.2026", "-1'234,50", "-45,90"},
		"ISO, points":    {"2026-04-03", "2026-04-25", "-1'234.50", "-45.90"},
		"slashes":        {"03/04/2026", "25/04/2026", "-1 234,50", "-45,90"},
	} {
		t.Run(name, func(t *testing.T) {
			parsed := readDebit(t, debitRow(c.first, c.amount), debitRow(c.second, c.other))

			require.Empty(t, parsed.Rejected)
			require.Len(t, parsed.Transactions, 2)
			first, second := parsed.Transactions[0], parsed.Transactions[1]
			assert.Equal(t, time.Date(2026, 4, 3, 0, 0, 0, 0, time.UTC), first.Date)
			assert.Equal(t, time.Date(2026, 4, 25, 0, 0, 0, 0, time.UTC), second.Date)
			assert.Equal(t, "-1234.5", first.Amount.String())
			assert.Equal(t, "-45.9", second.Amount.String())
		})
	}
}

// A slash date is day first, unless most dates of the file can only be month first.
func TestDebitAmbiguousDateIsDayFirst(t *testing.T) {
	parsed := readDebit(t, debitRow("03/04/2026", "-1,10"))

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, time.Date(2026, 4, 3, 0, 0, 0, 0, time.UTC), parsed.Transactions[0].Date)
}

func TestDebitTooManyRowsIsRefused(t *testing.T) {
	file := debitHeader + "\n" + strings.Repeat(debitRow("14.02.2026", "-8,35")+"\n", 5001)

	parsed, err := NewDebit(logging.NewMockLogger()).Parse(context.Background(), strings.NewReader(file))

	require.ErrorIs(t, err, statement.ErrTooLarge)
	assert.Empty(t, parsed.Transactions)
}

// The header is UTF-8: a file with a stray byte is refused whole, not read as another encoding.
func TestDebitStrayByteIsRefused(t *testing.T) {
	file := debitHeader + "\n" + debitRow("14.02.2026", "-8,35") + "\n" +
		"Caf\xe9 Kappa;15.02.2026;-1,10;CHF;700004;R-4;Booked\n"

	parsed, err := NewDebit(logging.NewMockLogger()).Parse(context.Background(), strings.NewReader(file))

	require.Error(t, err)
	assert.NotContains(t, err.Error(), "Kappa")
	assert.Empty(t, parsed.Transactions)
}
