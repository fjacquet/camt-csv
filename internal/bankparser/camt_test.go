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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// camtFile is a made-up CAMT.053 document of the given statements.
func camtFile(statements ...string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>` +
		`<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02"><BkToCstmrStmt>` +
		strings.Join(statements, "") + `</BkToCstmrStmt></Document>`
}

func camtStmt(account string, entries ...string) string {
	return `<Stmt><Acct><Id><IBAN>` + account + `</IBAN></Id></Acct>` + strings.Join(entries, "") + `</Stmt>`
}

// camtEntry is a booked entry in CHF; rest holds its details and its text.
func camtEntry(amount, sign, ref, rest string) string {
	return `<Ntry><Amt Ccy="CHF">` + amount + `</Amt><CdtDbtInd>` + sign + `</CdtDbtInd><Sts>BOOK</Sts>` +
		`<BookgDt><Dt>2031-05-06</Dt></BookgDt><ValDt><Dt>2031-05-07</Dt></ValDt>` +
		`<AcctSvcrRef>` + ref + `</AcctSvcrRef>` + rest + `</Ntry>`
}

const (
	ownAccount   = "CH0000000000000000901"
	otherAccount = "CH0000000000000000902"
)

func readCAMT(t *testing.T, document string) parser.Parsed {
	t.Helper()
	parsed, err := NewCAMT(logging.NewMockLogger()).Parse(context.Background(), strings.NewReader(document))
	require.NoError(t, err)
	return parsed
}

func TestCAMTEntry(t *testing.T) {
	parsed := readCAMT(t, camtFile(camtStmt(ownAccount, camtEntry("41.20", "CRDT", "REF-1",
		`<NtryDtls><TxDtls><Refs><TxId>TX-1</TxId></Refs><RltdPties><Dbtr><Nm>Made Up Payer</Nm></Dbtr>`+
			`<DbtrAcct><Id><IBAN>`+otherAccount+`</IBAN></Id></DbtrAcct></RltdPties>`+
			`<RmtInf><Ustrd>Made up message</Ustrd></RmtInf></TxDtls></NtryDtls>`))))

	require.Len(t, parsed.Transactions, 1)
	tx := parsed.Transactions[0]
	assert.Equal(t, time.Date(2031, 5, 6, 0, 0, 0, 0, time.UTC), tx.Date)
	assert.Equal(t, time.Date(2031, 5, 7, 0, 0, 0, 0, time.UTC), tx.ValueDate)
	assert.Equal(t, "41.2", tx.Amount.String())
	assert.Equal(t, "CHF", tx.Currency)
	assert.Equal(t, models.TransactionTypeCredit, tx.CreditDebit)
	assert.Equal(t, "BOOK", tx.Status)
	assert.Equal(t, "REF-1", tx.BookkeepingNumber)
	assert.Equal(t, "REF-1", tx.AccountServicer)
	assert.Empty(t, tx.Number, "no random id: the file has its own")
	assert.Equal(t, ownAccount, tx.IBAN)
	assert.Equal(t, otherAccount, tx.PartyIBAN)
	assert.Equal(t, "TX-1", tx.Reference)
	assert.Equal(t, "Made up message", tx.Description)
	assert.Equal(t, "Made up message", tx.RemittanceInfo)
	assert.Equal(t, "Made Up Payer", tx.Name)
	assert.Equal(t, "Made Up Payer", tx.PartyName)
	assert.Equal(t, "Made Up Payer", tx.Payer)
	assert.Empty(t, tx.Payee)
	assert.Empty(t, tx.Recipient)
}

// A document written on one line gives every entry the same line number: the
// order of the document stays, across statements, and each row keeps the
// account of its own statement.
func TestCAMTOrderOfAOneLineFile(t *testing.T) {
	var first, second []string
	for _, ref := range []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M"} {
		first = append(first, camtEntry("1.00", "DBIT", ref+"1", ""))
		second = append(second, camtEntry("2.00", "DBIT", ref+"2", ""))
	}
	document := camtFile(camtStmt(ownAccount, first...), camtStmt(otherAccount, second...))
	require.NotContains(t, document, "\n")

	parsed := readCAMT(t, document)

	var got []string
	for _, tx := range parsed.Transactions {
		got = append(got, tx.BookkeepingNumber+" "+tx.IBAN)
	}
	var want []string
	for _, ref := range []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M"} {
		want = append(want, ref+"1 "+ownAccount)
	}
	for _, ref := range []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M"} {
		want = append(want, ref+"2 "+otherAccount)
	}
	assert.Equal(t, want, got)
}

// Some entries name no party at all, only the bank's text: it becomes the name,
// since iCompta imports an empty one as "Nouvelle opération".
func TestCAMTNameFallsBackToDescription(t *testing.T) {
	parsed := readCAMT(t, camtFile(camtStmt(ownAccount, camtEntry("3.40", "DBIT", "REF-1",
		`<AddtlNtryInf>Invented Kiosk 12</AddtlNtryInf>`))))

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "Invented Kiosk 12", parsed.Transactions[0].Name)
	assert.Empty(t, parsed.Transactions[0].PartyName)
}

// Without AddtlNtryInf the message is the description, and a payment method
// written in it names the shop.
func TestCAMTShopInTheMessage(t *testing.T) {
	parsed := readCAMT(t, camtFile(camtStmt(ownAccount, camtEntry("3.40", "DBIT", "REF-1",
		`<NtryDtls><TxDtls><RltdPties><Cdtr><Nm>Invented Acquirer</Nm></Cdtr></RltdPties>`+
			`<RmtInf><Ustrd>PMT CARTE Invented Kiosk</Ustrd></RmtInf></TxDtls></NtryDtls>`))))

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "Invented Kiosk", parsed.Transactions[0].Name)
	assert.Equal(t, "CB", parsed.Transactions[0].Type)
}

// A direct-debit order names the creditor and is a transfer.
func TestCAMTDirectDebitOrder(t *testing.T) {
	parsed := readCAMT(t, camtFile(camtStmt(ownAccount, camtEntry("9.90", "DBIT", "REF-1",
		`<NtryDtls><TxDtls><RltdPties><Cdtr><Nm>Invented Insurer</Nm></Cdtr></RltdPties></TxDtls></NtryDtls>`+
			`<AddtlNtryInf>ORDRE LSV + monthly</AddtlNtryInf>`))))

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "Invented Insurer", parsed.Transactions[0].PartyName)
	assert.Equal(t, "Virement", parsed.Transactions[0].Type)
}

// A message written on several lines is whole.
func TestCAMTSeveralLinesOfMessage(t *testing.T) {
	parsed := readCAMT(t, camtFile(camtStmt(ownAccount, camtEntry("3.40", "DBIT", "REF-1",
		`<NtryDtls><TxDtls><RmtInf><Ustrd>First line</Ustrd><Ustrd>second line</Ustrd></RmtInf></TxDtls></NtryDtls>`))))

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "First line second line", parsed.Transactions[0].RemittanceInfo)
	assert.Equal(t, "First line second line", parsed.Transactions[0].Description)
}

func TestCAMTStatus(t *testing.T) {
	entry := func(status string) string {
		return strings.Replace(camtEntry("1.00", "DBIT", status, ""), ">BOOK<", ">"+status+"<", 1)
	}
	parsed := readCAMT(t, camtFile(camtStmt(ownAccount, entry("BOOK"), entry("PDNG"), entry("INFO"),
		`<Ntry><Amt Ccy="CHF">1.00</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts>PDNG</Sts></Ntry>`,
		camtEntry("0.00", "DBIT", "ZERO", ""))))

	var got []string
	for _, tx := range parsed.Transactions {
		got = append(got, tx.Status)
	}
	// Without a date, with no money, or for information only, an entry is left out.
	assert.Equal(t, []string{"BOOK", "PDNG"}, got)
	assert.Empty(t, parsed.Rejected)
}

// An entry that cannot be read is rejected with its reason; the others are kept.
func TestCAMTUnreadableEntriesAreRejected(t *testing.T) {
	good := camtEntry("5.00", "DBIT", "GOOD", "")
	parsed := readCAMT(t, camtFile(camtStmt(ownAccount,
		camtEntry("not-an-amount", "DBIT", "A", ""),
		`<Ntry><CdtDbtInd>DBIT</CdtDbtInd></Ntry>`,
		strings.Replace(good, ` Ccy="CHF"`, "", 1),
		strings.Replace(good, "2031-05-06", "06.05.2031", 1),
		good)))

	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "GOOD", parsed.Transactions[0].BookkeepingNumber)
	var reasons []string
	for _, r := range parsed.Rejected {
		reasons = append(reasons, r.Reason)
	}
	assert.Equal(t, []string{"amount", "amount", "currency", "date"}, reasons)
}

func TestCAMTUnreadableFile(t *testing.T) {
	for name, content := range map[string]string{
		"empty":        "",
		"another root": "<invalid>Invented Secret</invalid>",
		"cut":          `<?xml version="1.0"?><Document><BkToCstmrStmt><Stmt><Ntry>Invented Secret`,
		"no statement": camtFile(),
	} {
		t.Run(name, func(t *testing.T) {
			parsed, err := NewCAMT(logging.NewMockLogger()).Parse(context.Background(), strings.NewReader(content))

			require.Error(t, err)
			assert.Empty(t, parsed.Transactions)
			assert.NotContains(t, err.Error(), "Invented")
		})
	}
}

func TestCAMTValidateFormat(t *testing.T) {
	adapter := NewCAMT(logging.NewMockLogger())
	for name, c := range map[string]struct {
		content string
		want    bool
	}{
		"camt.053": {camtFile(camtStmt(ownAccount)), true},
		"empty":    {"", false},
		"text":     {"This is not XML", false},
		"other":    {"<Something/>", false},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "in.xml")
			require.NoError(t, os.WriteFile(file, []byte(c.content), 0o600))

			valid, err := adapter.ValidateFormat(file)

			require.NoError(t, err)
			assert.Equal(t, c.want, valid)
		})
	}

	_, err := adapter.ValidateFormat(filepath.Join(t.TempDir(), "absent.xml"))
	assert.Error(t, err)
}

func TestCAMTISO88591(t *testing.T) {
	document := strings.Replace(camtFile(camtStmt(ownAccount, camtEntry("3.40", "DBIT", "REF-1",
		"<AddtlNtryInf>Invented Caf\xe9</AddtlNtryInf>"))), "UTF-8", "ISO-8859-1", 1)
	file := filepath.Join(t.TempDir(), "in.xml")
	require.NoError(t, os.WriteFile(file, []byte(document), 0o600))

	valid, err := NewCAMT(logging.NewMockLogger()).ValidateFormat(file)
	require.NoError(t, err)
	assert.True(t, valid)
	parsed := readCAMT(t, document)
	require.Len(t, parsed.Transactions, 1)
	assert.Equal(t, "Invented Café", parsed.Transactions[0].Name)
}

type recordingCategorizer struct {
	parties, dates, infos []string
}

func (r *recordingCategorizer) Categorize(_ context.Context, party string, _ bool, _, date, info string) (models.Category, error) {
	r.parties = append(r.parties, party)
	r.dates = append(r.dates, date)
	r.infos = append(r.infos, info)
	return models.Category{Name: "Courses"}, nil
}

func TestCAMTCategorizesWithCleanedParty(t *testing.T) {
	rec := &recordingCategorizer{}
	adapter := NewCAMT(logging.NewMockLogger())
	adapter.SetCategorizer(rec)
	parsed, err := adapter.Parse(context.Background(), strings.NewReader(camtFile(camtStmt(ownAccount,
		camtEntry("12.30", "DBIT", "REF-1", `<AddtlNtryInf>PMT CARTE Invented Kiosk</AddtlNtryInf>`),
		camtEntry("12.30", "CRDT", "REF-2",
			`<NtryDtls><TxDtls><RltdPties><Dbtr><Nm>PMT TWINT Invented Friend</Nm></Dbtr></RltdPties></TxDtls></NtryDtls>`)))))

	require.NoError(t, err)
	require.Len(t, parsed.Transactions, 2)
	assert.Equal(t, []string{"Invented Kiosk", "Invented Friend"}, rec.parties)
	assert.Equal(t, "2031-05-06", rec.dates[0])
	assert.Equal(t, "PMT CARTE Invented Kiosk", rec.infos[0], "the entry text is sent as context")
	assert.Equal(t, "Courses", parsed.Transactions[0].Category)
}

// Swiss banks prefix descriptions with the payment channel. The merchant is
// what matters for categorization, so the marker must come off — unless the
// marker is the whole name, which has its own categorization rules.
func TestCleanPaymentMethodPrefixes(t *testing.T) {
	for name, c := range map[string]struct{ input, want string }{
		"card":           {"PMT CARTE Invented Kiosk", "Invented Kiosk"},
		"twint":          {"PMT TWINT Invented Kiosk", "Invented Kiosk"},
		"e-banking":      {"BCV-NET Invented Kiosk", "Invented Kiosk"},
		"counter":        {"VIRT BANC Invented Person", "Invented Person"},
		"bare card":      {"PMT CARTE", "PMT CARTE"},
		"bare twint":     {"PMT TWINT", "PMT TWINT"},
		"bare e-banking": {"BCV-NET", "BCV-NET"},
		"bare counter":   {"VIRT BANC", "VIRT BANC"},
		"only spaces":    {"PMT CARTE   ", "PMT CARTE   "},
		"no marker":      {"Invented Kiosk", "Invented Kiosk"},
		"not at start":   {"Paid via PMT CARTE", "Paid via PMT CARTE"},
		"empty":          {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, cleanPaymentMethodPrefixes(c.input))
		})
	}
}

func TestExtractPartyNameFromDescription(t *testing.T) {
	for name, c := range map[string]struct{ input, want string }{
		"card":           {"PMT CARTE Invented Kiosk", "Invented Kiosk"},
		"twint":          {"PMT TWINT Invented Kiosk", "Invented Kiosk"},
		"counter":        {"VIRT BANC Invented Person", "Invented Person"},
		"e-banking":      {"BCV-NET Invented SA", "Invented SA"},
		"bare marker":    {"PMT CARTE", ""},
		"without marker": {"Invented text", ""},
		"empty":          {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, extractPartyNameFromDescription(c.input))
		})
	}
}

func TestSetTransactionTypeFromDescription(t *testing.T) {
	for name, c := range map[string]struct{ input, want string }{
		"twint":                 {"PMT TWINT Invented", "TWINT"},
		"card":                  {"PMT CARTE Invented", "CB"},
		"counter":               {"VIRT BANC Invented", "Virement"},
		"e-banking":             {"BCV-NET Invented", "Virement"},
		"direct debit":          {"ORDRE LSV +", "Virement"},
		"direct debit and more": {"ORDRE LSV + Invented", ""},
		"unknown":               {"Invented text", ""},
		"empty":                 {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, setTransactionTypeFromDescription(c.input))
		})
	}
}

// An entry with no money or no date is not written, and the log counts it.
func TestCAMTLeftOutCounts(t *testing.T) {
	logger := logging.NewMockLogger()
	parsed, err := NewCAMT(logger).Parse(context.Background(), strings.NewReader(camtFile(camtStmt(ownAccount,
		camtEntry("0.00", "DBIT", "ZERO", ""),
		`<Ntry><Amt Ccy="CHF">1.00</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts>PDNG</Sts></Ntry>`))))

	require.NoError(t, err)
	assert.Empty(t, parsed.Transactions)
	var counts []any
	for _, e := range logger.GetEntries() {
		if e.Message == "Rows left out" {
			counts = append(counts, e.Fields[0].Value, e.Fields[1].Value)
		}
	}
	assert.Equal(t, []any{"amount zero", 1, "no date", 1}, counts)
}
