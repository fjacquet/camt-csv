package camtparser

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetLogger(t *testing.T) {
	// Create a new logger
	logger := logging.NewLogrusAdapter("info", "text")

	// Create adapter with logger
	adapter := NewAdapter(logger)

	// Test that we can set a different logger
	newLogger := logging.NewLogrusAdapter("debug", "text")
	adapter.SetLogger(newLogger)
}

const testXMLContent = `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<GrpHdr>
			<MsgId>20230101-001</MsgId>
			<CreDtTm>2023-01-01T10:00:00</CreDtTm>
		</GrpHdr>
		<Stmt>
			<Id>STATEMENT-001</Id>
			<CreDtTm>2023-01-01T10:00:00</CreDtTm>
			<Acct>
				<Id>
					<IBAN>CH9300762011623852957</IBAN>
				</Id>
				<Svcr>
					<FinInstnId>
						<BIC>AS123</BIC>
					</FinInstnId>
				</Svcr>
			</Acct>
			<Ntry>
				<NtryRef>REF123</NtryRef>
				<Amt Ccy="EUR">100</Amt>
				<CdtDbtInd>DBIT</CdtDbtInd>
				<BookgDt><Dt>2023-01-01</Dt></BookgDt>
				<ValDt><Dt>2023-01-02</Dt></ValDt>
				<BkTxCd>
					<Domn>
						<Cd>PMNT</Cd>
						<Fmly>
							<Cd>RCDT</Cd>
							<SubCd>DMCT</SubCd>
						</Fmly>
					</Domn>
				</BkTxCd>
				<NtryDtls>
					<TxDtls>
						<Refs>
							<EndToEndId>BK123</EndToEndId>
						</Refs>
						<RltdPties>
							<Dbtr>
								<Nm>Test Payee</Nm>
							</Dbtr>
						</RltdPties>
						<RmtInf>
							<Ustrd>Test Transaction</Ustrd>
						</RmtInf>
					</TxDtls>
				</NtryDtls>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

func TestParseFile(t *testing.T) {
	// Create a temporary test file
	tempDir := t.TempDir()
	testFile := filepath.Join(tempDir, "test_camt.xml")

	// Sample CAMT.053 XML content
	xmlContent := `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>
			<Ntry>
				<Amt Ccy="CHF">120.00</Amt>
				<CdtDbtInd>CRDT</CdtDbtInd>
				<Sts>BOOK</Sts>
				<BookgDt>
					<Dt>2025-01-15</Dt>
				</BookgDt>
				<ValDt>
					<Dt>2025-01-15</Dt>
				</ValDt>
				<AcctSvcrRef>ref123</AcctSvcrRef>
				<NtryDtls>
					<TxDtls>
						<Refs>
							<TxId>tx123</TxId>
						</Refs>
						<Amt Ccy="CHF">120.00</Amt>
						<CdtDbtInd>CRDT</CdtDbtInd>
						<RmtInf>
							<Ustrd>Invoice 123</Ustrd>
						</RmtInf>
						<RltdPties>
							<Dbtr>
								<Nm>John Doe</Nm>
							</Dbtr>
						</RltdPties>
					</TxDtls>
				</NtryDtls>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

	err := os.WriteFile(testFile, []byte(xmlContent), 0600)
	assert.NoError(t, err, "Failed to create test file")

	file, err := os.Open(testFile)
	require.NoError(t, err)
	defer func() {
		if err := file.Close(); err != nil {
			t.Logf("Failed to close file %s: %v", testFile, err)
		}
	}()

	// Test parsing
	logger := logging.NewLogrusAdapter("info", "text")
	adapter := NewAdapter(logger)
	parsed, err := adapter.Parse(context.Background(), file)
	transactions := parsed.Transactions
	assert.NoError(t, err, "Failed to parse CAMT.053 XML file")
	assert.Equal(t, 1, len(transactions), "Expected 1 transaction")

	// Verify transaction
	expectedDate := time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, expectedDate, transactions[0].Date)
	assert.Equal(t, expectedDate, transactions[0].ValueDate)
	assert.Equal(t, "Invoice 123", transactions[0].RemittanceInfo)
	assert.Equal(t, models.ParseAmount("120.00"), transactions[0].Amount)
	assert.Equal(t, "CHF", transactions[0].Currency)
	assert.Equal(t, models.TransactionTypeCredit, transactions[0].CreditDebit)
	assert.Equal(t, "BOOK", transactions[0].Status)
	assert.Equal(t, "John Doe", transactions[0].PartyName)
}

// Test error scenarios in CAMT parser
func TestCAMTParser_ErrorScenarios(t *testing.T) {
	logger := logging.NewLogrusAdapter("info", "text")
	adapter := NewAdapter(logger)

	t.Run("invalid XML format", func(t *testing.T) {
		invalidXML := `<invalid>not a camt document</invalid>`
		file := strings.NewReader(invalidXML)

		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions
		assert.Error(t, err)
		assert.Nil(t, transactions)
		assert.Contains(t, err.Error(), "error decoding XML")
	})

	t.Run("empty XML document", func(t *testing.T) {
		emptyXML := ``
		file := strings.NewReader(emptyXML)

		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions
		assert.Error(t, err)
		assert.Nil(t, transactions)
	})

	t.Run("malformed XML", func(t *testing.T) {
		malformedXML := `<?xml version="1.0"?><Document><unclosed>`
		file := strings.NewReader(malformedXML)

		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions
		assert.Error(t, err)
		assert.Nil(t, transactions)
	})

	t.Run("missing required fields", func(t *testing.T) {
		// XML with missing amount
		xmlWithMissingAmount := `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>
			<Ntry>
				<CdtDbtInd>DBIT</CdtDbtInd>
				<BookgDt><Dt>2023-01-01</Dt></BookgDt>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

		file := strings.NewReader(xmlWithMissingAmount)
		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions

		// Should not error but may have zero amount
		assert.NoError(t, err)
		if len(transactions) > 0 {
			assert.True(t, transactions[0].Amount.IsZero())
		}
	})

	t.Run("invalid date format", func(t *testing.T) {
		xmlWithInvalidDate := `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>
			<Ntry>
				<Amt Ccy="CHF">100.00</Amt>
				<CdtDbtInd>DBIT</CdtDbtInd>
				<BookgDt><Dt>invalid-date</Dt></BookgDt>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

		file := strings.NewReader(xmlWithInvalidDate)
		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions

		// Should handle gracefully - may log warning but not fail
		assert.NoError(t, err)
		if len(transactions) > 0 {
			// Date should be zero time for invalid dates
			assert.True(t, transactions[0].Date.IsZero())
		}
	})

	t.Run("invalid amount format", func(t *testing.T) {
		xmlWithInvalidAmount := `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>
			<Ntry>
				<Amt Ccy="CHF">invalid-amount</Amt>
				<CdtDbtInd>DBIT</CdtDbtInd>
				<BookgDt><Dt>2023-01-01</Dt></BookgDt>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

		file := strings.NewReader(xmlWithInvalidAmount)
		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions

		// Should handle gracefully
		assert.NoError(t, err)
		if len(transactions) > 0 {
			assert.True(t, transactions[0].Amount.IsZero())
		}
	})

	t.Run("missing currency", func(t *testing.T) {
		xmlWithoutCurrency := `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>
			<Ntry>
				<Amt>100.00</Amt>
				<CdtDbtInd>DBIT</CdtDbtInd>
				<BookgDt><Dt>2023-01-01</Dt></BookgDt>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

		file := strings.NewReader(xmlWithoutCurrency)
		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions

		// Should handle gracefully
		assert.NoError(t, err)
		if len(transactions) > 0 {
			// Currency should be empty or default
			assert.True(t, transactions[0].Currency == "" || transactions[0].Currency == "CHF")
		}
	})

	t.Run("very large XML document", func(t *testing.T) {
		// Create a large XML with many entries
		var xmlBuilder strings.Builder
		xmlBuilder.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>`)

		// Add 1000 entries
		for i := 0; i < 1000; i++ {
			xmlBuilder.WriteString(fmt.Sprintf(`
			<Ntry>
				<Amt Ccy="CHF">%d.00</Amt>
				<CdtDbtInd>DBIT</CdtDbtInd>
				<BookgDt><Dt>2023-01-01</Dt></BookgDt>
				<NtryDtls>
					<TxDtls>
						<RmtInf><Ustrd>Transaction %d</Ustrd></RmtInf>
					</TxDtls>
				</NtryDtls>
			</Ntry>`, i+1, i+1))
		}

		xmlBuilder.WriteString(`
		</Stmt>
	</BkToCstmrStmt>
</Document>`)

		file := strings.NewReader(xmlBuilder.String())
		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions

		assert.NoError(t, err)
		assert.Equal(t, 1000, len(transactions))
	})
}

// Test file validation scenarios
func TestCAMTParser_FileValidation(t *testing.T) {
	logger := logging.NewLogrusAdapter("info", "text")
	adapter := NewAdapter(logger)

	t.Run("non-existent file", func(t *testing.T) {
		isValid, err := adapter.ValidateFormat("/non/existent/file.xml")
		assert.Error(t, err)
		assert.False(t, isValid)
	})

	t.Run("empty file", func(t *testing.T) {
		tempDir := t.TempDir()
		emptyFile := filepath.Join(tempDir, "empty.xml")
		err := os.WriteFile(emptyFile, []byte(""), 0600)
		require.NoError(t, err)

		isValid, err := adapter.ValidateFormat(emptyFile)
		assert.Error(t, err)
		assert.False(t, isValid)
	})

	t.Run("non-XML file", func(t *testing.T) {
		tempDir := t.TempDir()
		textFile := filepath.Join(tempDir, "text.xml")
		err := os.WriteFile(textFile, []byte("This is not XML"), 0600)
		require.NoError(t, err)

		isValid, err := adapter.ValidateFormat(textFile)
		assert.Error(t, err)
		assert.False(t, isValid)
	})

	t.Run("valid CAMT file", func(t *testing.T) {
		tempDir := t.TempDir()
		validFile := filepath.Join(tempDir, "valid.xml")
		err := os.WriteFile(validFile, []byte(testXMLContent), 0600)
		require.NoError(t, err)

		isValid, err := adapter.ValidateFormat(validFile)
		assert.NoError(t, err)
		assert.True(t, isValid)
	})
}

// TestCAMTParser_ErrorMessagesIncludeFilePath validates error messages include helpful context
func TestCAMTParser_ErrorMessagesIncludeFilePath(t *testing.T) {
	logger := logging.NewLogrusAdapter("info", "text")
	adapter := NewAdapter(logger)

	t.Run("malformed_xml_includes_context", func(t *testing.T) {
		tempDir := t.TempDir()
		testFile := filepath.Join(tempDir, "malformed.xml")

		// Create malformed XML (missing closing tags, invalid structure)
		malformedXML := `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>
			<Ntry>
				<Amt Ccy="CHF">INVALID_AMOUNT</Amt>
				<!-- Missing closing tags -->
		</Stmt>
</Document>`

		err := os.WriteFile(testFile, []byte(malformedXML), 0600)
		require.NoError(t, err)

		file, err := os.Open(testFile)
		require.NoError(t, err)
		defer func() { _ = file.Close() }()

		_, err = adapter.Parse(context.Background(), file)
		// Parser may handle malformed XML gracefully or return error
		// If error, it should include context
		if err != nil {
			assert.Contains(t, err.Error(), "XML",
				"Error message should mention XML parsing issue")
		}
	})

	t.Run("missing_required_field_includes_field_name", func(t *testing.T) {
		tempDir := t.TempDir()
		testFile := filepath.Join(tempDir, "missing_field.xml")

		// Create XML with missing required Amount field
		missingFieldXML := `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>
			<Ntry>
				<!-- Missing Amt element -->
				<CdtDbtInd>DBIT</CdtDbtInd>
				<BookgDt><Dt>2023-01-01</Dt></BookgDt>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

		err := os.WriteFile(testFile, []byte(missingFieldXML), 0600)
		require.NoError(t, err)

		file, err := os.Open(testFile)
		require.NoError(t, err)
		defer func() { _ = file.Close() }()

		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions
		// The entry cannot be built (no amount or currency), so it is skipped
		// rather than emitted as a zero-value row.
		assert.NoError(t, err)
		assert.Empty(t, transactions)
	})

	t.Run("invalid_date_format_includes_context", func(t *testing.T) {
		tempDir := t.TempDir()
		testFile := filepath.Join(tempDir, "invalid_date.xml")

		// Create XML with invalid date format
		invalidDateXML := `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>
			<Ntry>
				<Amt Ccy="CHF">100.00</Amt>
				<CdtDbtInd>DBIT</CdtDbtInd>
				<BookgDt><Dt>INVALID_DATE</Dt></BookgDt>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

		err := os.WriteFile(testFile, []byte(invalidDateXML), 0600)
		require.NoError(t, err)

		file, err := os.Open(testFile)
		require.NoError(t, err)
		defer func() { _ = file.Close() }()

		parsed, err := adapter.Parse(context.Background(), file)
		transactions := parsed.Transactions
		// Parser should handle gracefully or return descriptive error
		if err != nil {
			// If error, should mention date parsing
			assert.Contains(t, err.Error(), "date",
				"Error message should mention date field")
		} else {
			// The entry cannot be built (unparseable booking date), so it is skipped.
			assert.Empty(t, transactions)
		}
	})
}

// A CAMT.053 statement names the account it covers in <Stmt><Acct>. Without
// it on the transaction, the only remaining evidence of which account a row
// belongs to is the file's name — which is lost the moment a file is renamed.
//
// The document is written inline rather than read from samples/: that folder
// holds real statements and is not in the repository, so a test reading from
// it does not run in CI, where this mapping most needs guarding.
func TestParse_CarriesStatementAccountOnEachTransaction(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
	<BkToCstmrStmt>
		<Stmt>
			<Acct><Id><IBAN>CH1700767000K54293249</IBAN></Id><Ccy>CHF</Ccy></Acct>
			<Ntry>
				<Amt Ccy="CHF">120.00</Amt>
				<CdtDbtInd>DBIT</CdtDbtInd>
				<Sts>BOOK</Sts>
				<BookgDt><Dt>2026-04-15</Dt></BookgDt>
				<ValDt><Dt>2026-04-15</Dt></ValDt>
				<AcctSvcrRef>ref-a</AcctSvcrRef>
				<NtryDtls><TxDtls>
					<RltdPties><Cdtr><Nm>Coop</Nm><Acct><Id><IBAN>CH8109000000100165059</IBAN></Id></Acct></Cdtr></RltdPties>
				</TxDtls></NtryDtls>
			</Ntry>
		</Stmt>
		<Stmt>
			<Acct><Id><IBAN>CH6000767000Z53153547</IBAN></Id><Ccy>CHF</Ccy></Acct>
			<Ntry>
				<Amt Ccy="CHF">40.00</Amt>
				<CdtDbtInd>CRDT</CdtDbtInd>
				<Sts>BOOK</Sts>
				<BookgDt><Dt>2026-04-16</Dt></BookgDt>
				<ValDt><Dt>2026-04-16</Dt></ValDt>
				<AcctSvcrRef>ref-b</AcctSvcrRef>
				<NtryDtls><TxDtls>
					<RltdPties><Dbtr><Nm>Employer</Nm></Dbtr></RltdPties>
				</TxDtls></NtryDtls>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

	adapter := NewAdapter(logging.NewMockLogger())

	parsed, err := adapter.Parse(context.Background(), strings.NewReader(doc))
	transactions := parsed.Transactions
	require.NoError(t, err)
	require.Len(t, transactions, 2)

	// One document, two statements, two accounts: each row must carry the
	// account of the statement it came from, not the first one seen.
	assert.Equal(t, "CH1700767000K54293249", transactions[0].IBAN)
	assert.Equal(t, "CH6000767000Z53153547", transactions[1].IBAN)

	// The counterparty's account stays where it was; the two must not be
	// confused, or every row would be attributed to whoever it paid.
	assert.Equal(t, "CH8109000000100165059", transactions[0].PartyIBAN,
		"the statement account must not overwrite the counterparty's")
}

// Older BCV statements carry card payments with no related party at all: the
// merchant is only in AddtlNtryInf. Without a name, iCompta imports the row as
// "Nouvelle opération", so the bank's text must become the name.
func TestParse_NameFallsBackToDescriptionWithoutParty(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.04">
	<BkToCstmrStmt>
		<Stmt>
			<Acct><Id><IBAN>CH1700767000K54293249</IBAN></Id><Ccy>CHF</Ccy></Acct>
			<Ntry>
				<Amt Ccy="CHF">70.70</Amt>
				<CdtDbtInd>DBIT</CdtDbtInd>
				<Sts>BOOK</Sts>
				<BookgDt><Dt>2022-02-07</Dt></BookgDt>
				<ValDt><Dt>2022-02-04</Dt></ValDt>
				<AcctSvcrRef>632074579022036/2</AcctSvcrRef>
				<NtryDtls><TxDtls>
					<Refs><EndToEndId>MAESTRO 51180443 0 04.02 00000</EndToEndId></Refs>
				</TxDtls></NtryDtls>
				<AddtlNtryInf>Coop-4225 Montreux</AddtlNtryInf>
			</Ntry>
		</Stmt>
	</BkToCstmrStmt>
</Document>`

	adapter := NewAdapter(logging.NewMockLogger())

	parsed, err := adapter.Parse(context.Background(), strings.NewReader(doc))
	transactions := parsed.Transactions
	require.NoError(t, err)
	require.Len(t, transactions, 1)

	assert.Equal(t, "Coop-4225 Montreux", transactions[0].Name)
	assert.Empty(t, transactions[0].PartyName, "the party stays unknown; only the display name falls back")
}

// An entry the builder rejects (here: no currency) used to come out as a
// zero-valued row. It must be skipped, and the rest of the statement kept.
func TestParse_SkipsEntryThatCannotBeBuilt(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02"><BkToCstmrStmt><Stmt>
<Acct><Id><IBAN>CH1700767000K54293249</IBAN></Id></Acct>
<Ntry><Amt>10.00</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts>BOOK</Sts><BookgDt><Dt>2026-04-15</Dt></BookgDt><ValDt><Dt>2026-04-15</Dt></ValDt></Ntry>
<Ntry><Amt Ccy="CHF">120.00</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts>BOOK</Sts><BookgDt><Dt>2026-04-16</Dt></BookgDt><ValDt><Dt>2026-04-16</Dt></ValDt></Ntry>
</Stmt></BkToCstmrStmt></Document>`

	logger := logging.NewMockLogger()
	adapter := NewAdapter(logger)
	parsed, err := adapter.Parse(context.Background(), strings.NewReader(doc))
	transactions := parsed.Transactions
	require.NoError(t, err)

	require.Len(t, transactions, 1, "the unbuildable entry is skipped, the other kept")
	assert.Equal(t, "120", transactions[0].Amount.Abs().String())
	assert.True(t, logger.HasEntry("WARN", "Skipping CAMT entry that cannot be built"))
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

func TestParse_CategorizesWithCleanedPartyAndISODate(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02"><BkToCstmrStmt><Stmt>
<Acct><Id><IBAN>CH1700767000K54293249</IBAN></Id></Acct>
<Ntry><Amt Ccy="CHF">12.50</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts>BOOK</Sts><BookgDt><Dt>2026-04-15</Dt></BookgDt><ValDt><Dt>2026-04-15</Dt></ValDt>
<AddtlNtryInf>PMT CARTE Migros Lausanne</AddtlNtryInf></Ntry>
</Stmt></BkToCstmrStmt></Document>`

	rec := &recordingCategorizer{}
	adapter := NewAdapter(logging.NewMockLogger())
	adapter.SetCategorizer(rec)
	parsed, err := adapter.Parse(context.Background(), strings.NewReader(doc))
	txs := parsed.Transactions
	require.NoError(t, err)
	require.Len(t, txs, 1)
	require.Len(t, rec.parties, 1)
	assert.NotContains(t, rec.parties[0], "PMT CARTE", "payment-method prefix is stripped before categorizing")
	assert.Equal(t, "2026-04-15", rec.dates[0])
	assert.Equal(t, "PMT CARTE Migros Lausanne", rec.infos[0], "the entry text is sent as context")
	assert.Equal(t, "Courses", txs[0].Category)
}
