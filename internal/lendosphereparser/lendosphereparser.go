// Package lendosphereparser converts the XLSX export of Lendosphere, a French
// lending platform, into the shared Transaction model.
//
// The account it makes is worth the money available plus the capital lent. To
// lend, or to get the capital back, does not change that: these rows are left
// out, since they would read as spending and income. What is left is the money
// paid in and the interest.
package lendosphereparser

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"fjacquet/camt-csv/internal/common"
	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"
	"fjacquet/camt-csv/internal/xlsx"

	"github.com/shopspring/decimal"
)

const (
	platform = "Lendosphere"
	title    = "Lendosphere - Mes transactions"
	currency = "EUR"
)

var (
	repayment = regexp.MustCompile(`Capital remboursé : ([\d ]+,\d{2}) € · Intérêts versés : ([\d ]+,\d{2}) €`)
	project   = regexp.MustCompile(`« (.+) »`)
)

// recognized reports whether the rows are those of a Lendosphere export.
func recognized(rows [][]string) bool { return len(rows) > 1 && rows[0][0] == title }

// Parse reads the workbook and returns its categorized transactions. A row that
// it does not understand refuses the file: left out, it would make the balance
// wrong without a word.
func Parse(ctx context.Context, r io.Reader, logger logging.Logger, categorizer models.TransactionCategorizer) ([]models.Transaction, error) {
	rows, err := xlsx.Rows(r)
	if err != nil {
		return nil, err
	}
	if !recognized(rows) {
		return nil, parser.ErrFormatNotRecognized
	}

	var transactions []models.Transaction
	var available, lent decimal.Decimal
	for _, row := range rows[2:] {
		if len(row) != 3 {
			return nil, fmt.Errorf("row %q: a date, a detail and an amount are expected", strings.Join(row, " | "))
		}
		on, err := time.Parse("02/01/2006", row[0])
		if err != nil {
			return nil, fmt.Errorf("date of a row: %w", err)
		}
		detail := strings.Join(strings.Fields(row[1]), " ")
		amount, err := decimal.NewFromString(row[2])
		if err != nil {
			return nil, fmt.Errorf("amount of %s: %w", row[0], err)
		}
		available = available.Add(amount)

		party, description, category := platform, detail, "Transferts"
		kept := amount
		switch m := repayment.FindStringSubmatch(detail); {
		case m != nil:
			capital, interest := euros(m[1]), euros(m[2])
			if !capital.Add(interest).Equal(amount) {
				return nil, fmt.Errorf("repayment of %s: capital and interest do not add up to %s", row[0], amount)
			}
			lent = lent.Sub(capital)
			kept, category = interest, "Revenus Financiers"
			description = "Intérêts"
			if p := project.FindStringSubmatch(detail); p != nil {
				description += " : " + p[1]
			}
			if !capital.IsZero() {
				description += fmt.Sprintf(" (capital rendu : %s %s)", capital.StringFixed(2), currency)
			}
		case strings.HasPrefix(detail, "Offre de prêt ") && amount.IsNegative():
			lent = lent.Sub(amount)
			continue
		case strings.HasPrefix(detail, "Crédit ") && amount.IsPositive():
			party = "Versement " + platform
		default:
			return nil, fmt.Errorf("unknown kind of row on %s: %s", row[0], detail)
		}
		if kept.IsZero() {
			continue // capital alone
		}
		tx, err := models.NewTransactionBuilder().
			// The export has no identifier; do not mint a UUID.
			WithID("").
			WithAccountKey("lendosphere").
			WithDatetime(on).
			WithStatus("BOOK").
			WithAmount(kept, currency).
			AsCredit().
			WithPayer(party, "").
			WithPartyName(party).
			WithDescription(description).
			WithCategory(category).
			Build()
		if err != nil {
			return nil, fmt.Errorf("row of %s: %w", row[0], err)
		}
		transactions = append(transactions, tx)
	}
	logger.Info("Account of the Lendosphere file",
		logging.Field{Key: "balance", Value: available.Add(lent).StringFixed(2)},
		logging.Field{Key: "available", Value: available.StringFixed(2)},
		logging.Field{Key: "lent", Value: lent.StringFixed(2)})
	return common.ProcessTransactionsWithCategorizationStats(ctx, transactions, logger, categorizer, platform)
}

// euros reads the "2 800,00" that repayment has matched.
func euros(text string) decimal.Decimal {
	return decimal.RequireFromString(strings.NewReplacer(" ", "", ",", ".").Replace(text))
}
