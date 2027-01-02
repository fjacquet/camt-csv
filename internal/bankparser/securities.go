package bankparser

import (
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"

	"github.com/fjacquet/go-bankfiles/statement"
	"github.com/shopspring/decimal"
)

// The kinds of charge that the library joins to their movement.
const (
	stampDuty      = "stamp_duty"
	withholdingTax = "withholding_tax"
)

// SelmaAdapter reads Selma exports and names their rows after the securities of
// iCompta.
type SelmaAdapter struct {
	*Adapter
	securityNames map[string]string // ISIN -> existing iCompta security name
}

// NewSelma creates the adapter of Selma exports.
func NewSelma(logger logging.Logger) *SelmaAdapter {
	return &SelmaAdapter{Adapter: New(logger, "selma", Securities)}
}

// SetSecurityNames makes Parse name rows after the given securities, keyed by ISIN.
func (a *SelmaAdapter) SetSecurityNames(names map[string]string) { a.securityNames = names }

// Parse is that of Adapter, with the names of the securities.
func (a *SelmaAdapter) Parse(ctx context.Context, r io.Reader) (parser.Parsed, error) {
	parsed, err := a.Adapter.Parse(ctx, r)
	txs := parsed.Transactions
	missing := map[string]bool{}
	for i := range txs {
		if a.securityNames == nil || txs[i].Fund == "" {
			continue
		}
		if name, ok := a.securityNames[txs[i].Fund]; ok {
			// Fund keeps the full "ISIN-name" (the security); the payee is the readable name.
			txs[i].Fund = name
			txs[i].PartyName = strings.TrimPrefix(name, txs[i].PartyName+"-")
			txs[i].Name = txs[i].PartyName
		} else {
			missing[txs[i].Fund] = true
		}
	}
	// Never created here: the user adds the security and its ticker in iCompta.
	for _, isin := range slices.Sorted(maps.Keys(missing)) {
		a.GetLogger().Warn("NEW SECURITY NEEDED in iCompta (not created): create it as \"ISIN-name\" with its ticker, then re-import",
			logging.Field{Key: "isin", Value: isin})
	}
	return parsed, err
}

// apart gives a withholding tax that the library joined to its dividend back its
// own row: camt-csv writes it as a transaction, and the dividend gross.
func apart(row statement.Row) []statement.Row {
	if row.Security == nil || !slices.ContainsFunc(row.Security.Attached, isWithholding) {
		return []statement.Row{row}
	}
	rows := []statement.Row{row}
	security := *row.Security
	for _, c := range security.Attached {
		if !isWithholding(c) {
			continue
		}
		rows[0].Amount = rows[0].Amount.Sub(c.Amount)
		rows[0].Fee = rows[0].Fee.Add(c.Amount)
		rows = append(rows, statement.Row{
			Line: c.Line, OperatedOn: row.OperatedOn, Currency: row.Currency, Amount: c.Amount,
			Security: &statement.Movement{ISIN: security.ISIN},
			Bank:     statement.Bank{Type: c.Kind, Number: c.Number, Quantity: c.Quantity},
		})
	}
	security.Attached = slices.DeleteFunc(slices.Clone(security.Attached), isWithholding)
	rows[0].Security = &security
	return rows
}

func isWithholding(c statement.Charge) bool { return c.Kind == withholdingTax }

// Securities converts a row of a file of securities. The amount is that of the
// file's own line, and the duties joined to it are its fees, with their sign.
func Securities(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	isin, fees := "", decimal.Zero
	if row.Security != nil {
		isin = row.Security.ISIN
		for _, c := range row.Security.Attached {
			if c.Kind == stampDuty {
				fees = fees.Add(c.Amount)
			}
		}
	}
	amount := row.Amount.Sub(fees)
	if amount.IsZero() {
		return nil, "amount zero", nil
	}
	shares, err := sharesOf(row.Bank.Quantity)
	if err != nil {
		return nil, "", err
	}

	builder := models.NewTransactionBuilder().
		WithDate(row.OperatedOn).
		WithDescription(row.Bank.Type).
		WithAmount(amount, row.Currency).
		WithNumberOfShares(shares).
		WithFees(fees).
		WithFund(isin).
		WithBookkeepingNumber(row.Bank.Number)
	if amount.IsNegative() {
		builder = builder.AsDebit()
	} else {
		builder = builder.AsCredit()
	}
	tx, err := builder.Build()
	if err != nil {
		return nil, "", err
	}
	// Set after Build, so that Name, Payee and Payer stay empty.
	switch row.Bank.Type {
	case "cash_transfer":
		tx.Investment, tx.Category, tx.PartyName = "Income", "Revenus Financiers", "Selma"
	case "selma_fee":
		tx.Investment, tx.Category, tx.PartyName = "Expense", "Frais Bancaires", "Selma"
	case "trade":
		tx.Investment = "Sell"
		if amount.IsNegative() {
			tx.Investment = "Buy"
		}
		tx.Description = tx.Investment + " " + isin
		tx.Category, tx.PartyName = "Investissements", isin
	case "dividend":
		tx.Investment, tx.Category, tx.PartyName = "Dividend", "Revenus Financiers", isin
	case stampDuty, withholdingTax:
		// A duty is a row of its own only when no trade can take it.
		tx.Investment, tx.Category, tx.PartyName = "Tax", "Impôts", isin
	}
	return []models.Transaction{tx}, "", nil
}

// sharesOf reads a number of shares that the library has checked: it may part its
// thousands.
func sharesOf(written string) (decimal.Decimal, error) {
	if written == "" {
		return decimal.Zero, nil
	}
	shares, err := decimal.NewFromString(strings.Map(func(r rune) rune {
		if r == '\'' || r == '’' || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, written))
	if err != nil {
		// The error of decimal quotes the file.
		return decimal.Zero, errors.New("unreadable number of shares")
	}
	return shares, nil
}
