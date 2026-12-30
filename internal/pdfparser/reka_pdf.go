package pdfparser

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"fjacquet/camt-csv/internal/common"
	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/shopspring/decimal"
)

// The statement of a Reka-Pay account (Swiss Travel Fund), in French. Each row is
// a date, a text that may take several lines, the card if one was used, an amount
// and the balance after it. The column of the amount, debit or credit, is lost in
// the extracted text: the balance tells it, and proves every row.
const rekaHeader = "Date Texte comptable Carte Débit Crédit Solde"

var (
	rekaAccount = regexp.MustCompile(`(?m)^Numéro de compte (\d[\d-]+)$`)
	rekaStart   = regexp.MustCompile(`^(\d{2}\.\d{2}\.\d{4}) (.+)$`)
	rekaEnd     = regexp.MustCompile(`^(.*?) ?(\d[\d’']*\.\d{2}) (-?\d[\d’']*\.\d{2})$`)
	rekaCard    = regexp.MustCompile(` Carte \S+$`)
	rekaShop    = regexp.MustCompile(`^(?:Achat chez|Achat par téléphone à|Remboursement de) (.+)$`)
	// Only used for the first row, which has no balance before it.
	rekaDebit = regexp.MustCompile(`^(?:Achat|Frais|Contrat|Numéro de contrat)`)
)

func isReka(text string) bool {
	return strings.Contains(text, rekaHeader) && strings.Contains(text, "Forme d’argent Reka")
}

func parseReka(ctx context.Context, text string, logger logging.Logger, categorizer models.TransactionCategorizer) ([]models.Transaction, error) {
	number := ""
	if m := rekaAccount.FindStringSubmatch(text); m != nil {
		number = strings.ReplaceAll(m[1], "-", "")
	}
	var transactions []models.Transaction
	var opening, balance decimal.Decimal
	date, pending := "", ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if m := rekaStart.FindStringSubmatch(line); m != nil {
			if date != "" {
				return nil, fmt.Errorf("row of %s: no amount and balance", date)
			}
			date, pending = m[1], m[2]
		} else if date != "" {
			pending += " " + line
		}
		m := rekaEnd.FindStringSubmatch(pending)
		if date == "" || m == nil {
			continue
		}
		description := rekaCard.ReplaceAllString(m[1], "")
		amount, after := rekaAmount(m[2]), rekaAmount(m[3])
		if len(transactions) == 0 {
			if !after.Equal(amount) && rekaDebit.MatchString(description) {
				amount = amount.Neg()
			}
			opening = after.Sub(amount)
		} else if moved := after.Sub(balance); !moved.Abs().Equal(amount) {
			return nil, fmt.Errorf("row of %s: %s does not lead from the balance %s to %s", date, amount, balance, after)
		} else {
			amount = moved
		}
		balance = after

		on, err := time.Parse("02.01.2006", date)
		if err != nil {
			return nil, err
		}
		party := rekaParty(description)
		b := models.NewTransactionBuilder().
			// The statement has no identifier; do not mint a UUID.
			WithID("").
			WithIBAN(number).
			WithDatetime(on).
			WithStatus("BOOK").
			WithAmount(amount, "CHF").
			WithDescription(description).
			WithPartyName(party)
		if amount.IsNegative() {
			b = b.AsDebit().WithPayee(party, "")
		} else {
			b = b.AsCredit().WithPayer(party, "")
		}
		tx, err := b.Build()
		if err != nil {
			return nil, fmt.Errorf("row of %s: %w", date, err)
		}
		transactions = append(transactions, tx)
		date, pending = "", ""
	}
	if date != "" {
		return nil, fmt.Errorf("row of %s: no amount and balance", date)
	}
	logger.Info("Account of the Reka statement",
		logging.Field{Key: "account", Value: number},
		logging.Field{Key: "transactions", Value: len(transactions)},
		logging.Field{Key: "opening_balance", Value: opening.StringFixed(2)},
		logging.Field{Key: "closing_balance", Value: balance.StringFixed(2)})
	return common.ProcessTransactionsWithCategorizationStats(ctx, transactions, logger, categorizer, "Reka")
}

// rekaParty is the shop of a purchase, without its town. All else is with Reka:
// what is loaded, holidays booked by contract, fees.
func rekaParty(description string) string {
	m := rekaShop.FindStringSubmatch(description)
	if m == nil || strings.Contains(m[1], "(Reka)") {
		return "Reka"
	}
	if i := strings.LastIndex(m[1], ", "); i > 0 {
		return m[1][:i]
	}
	return m[1]
}

// rekaAmount reads an amount that rekaEnd has matched.
func rekaAmount(text string) decimal.Decimal {
	return decimal.RequireFromString(strings.NewReplacer("’", "", "'", "").Replace(text))
}
