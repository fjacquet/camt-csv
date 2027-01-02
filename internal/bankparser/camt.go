package bankparser

import (
	"strings"
	"time"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/go-bankfiles/statement"
)

// NewCAMT creates the adapter of CAMT.053, whose categorizer is given the name
// without the payment method that the bank writes before it.
func NewCAMT(logger logging.Logger) *Adapter {
	a := New(logger, "camt053", CAMT)
	a.partyName = camtPartyName
	return a
}

// CAMT converts an entry of a CAMT.053 statement. A grouped entry is one
// transaction.
func CAMT(s statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	if row.Amount.IsZero() {
		return nil, "amount zero", nil
	}
	// INFO and FUTR entries move no money: iCompta must not count them.
	if row.Pending == "info" || row.Pending == "futr" {
		return nil, "not booked: " + row.Pending, nil
	}
	// The library reads an entry that is not booked without any date.
	day := row.BookedOn
	if day == "" {
		day = row.ValueOn
	}
	if day == "" {
		return nil, "no date", nil
	}
	date, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return nil, "", err
	}

	status := "BOOK"
	switch row.Pending {
	case "":
	case "pending":
		status = "PDNG"
	default:
		status = strings.ToUpper(row.Pending)
	}

	// AddtlNtryInf is the bank's own annotation; the message of the payment is
	// the fallback.
	description, name := row.Bank.Info, row.Bank.Name
	if description == "" {
		description = row.Bank.Remittance
		// The library looks for the shop after a payment method in Info only.
		if shop := extractPartyNameFromDescription(description); shop != "" {
			name = shop
		}
	}

	transactionType := setTransactionTypeFromDescription(description)
	// A direct-debit order, whose name is that of the creditor.
	if name != "" && strings.Contains(description, "ORDRE LSV +") {
		transactionType = "Virement"
	}

	builder := models.NewTransactionBuilder().
		// CAMT entries carry their own references; do not mint a UUID.
		WithID("").
		WithDatetime(date).
		WithAmount(row.Amount, row.Currency).
		WithAccountServicer(row.Ref).
		// The account servicer reference is stable across re-exports, so iCompta
		// uses it to recognise a line it has already imported.
		WithBookkeepingNumber(row.Ref).
		WithStatus(status).
		// The account the row belongs to, which splits a batch into one CSV per
		// account. PartyIBAN is that of the other party.
		WithIBAN(s.Account).
		WithDescription(description).
		WithRemittanceInfo(row.Bank.Remittance).
		WithPartyName(name).
		WithPartyIBAN(row.Bank.PartyIBAN).
		WithReference(row.Bank.Reference).
		WithType(transactionType)
	if row.ValueOn != "" {
		builder = builder.WithValueDate(row.ValueOn)
	}
	if row.Amount.IsNegative() {
		builder = builder.AsDebit()
	} else {
		builder = builder.AsCredit()
	}

	tx, err := builder.Build()
	if err != nil {
		return nil, "", err
	}
	// Set after Build, so that Recipient stays empty. An empty Name imports into
	// iCompta as "Nouvelle opération": show the bank's text instead.
	tx.Name = tx.PartyName
	if tx.Name == "" {
		tx.Name = tx.Description
	}
	if tx.IsDebit() {
		tx.Payee = tx.PartyName
	} else {
		tx.Payer = tx.PartyName
	}
	return []models.Transaction{tx}, "", nil
}

// camtPartyName is who a CAMT entry is with: the resolved party, else the
// entry text, without the card/transfer prefix the bank puts in front.
func camtPartyName(tx models.Transaction) string {
	party := tx.PartyName
	if party == "" {
		party = tx.Description
	}
	if party == "" {
		party = tx.RemittanceInfo
	}
	return cleanPaymentMethodPrefixes(party)
}

// paymentMethodPrefixes are the terminal/channel markers Swiss banks prepend to
// a description: card payment, TWINT, e-banking transfer, counter transfer.
var paymentMethodPrefixes = []string{"PMT CARTE", "PMT TWINT", "BCV-NET", "VIRT BANC"}

// cleanPaymentMethodPrefixes strips a leading payment-method marker from a
// party name so that categorization sees the merchant rather than the channel.
//
// A name consisting of nothing but the marker is left untouched: those values
// have their own categorization rules.
func cleanPaymentMethodPrefixes(partyName string) string {
	for _, prefix := range paymentMethodPrefixes {
		if partyName == prefix {
			return partyName
		}
	}

	for _, prefix := range paymentMethodPrefixes {
		if strings.HasPrefix(partyName, prefix) {
			if cleaned := strings.TrimSpace(partyName[len(prefix):]); cleaned != "" {
				return cleaned
			}
			return partyName
		}
	}

	return partyName
}

// extractPartyNameFromDescription pulls the merchant out of a description that
// begins with a payment-method marker, e.g. "PMT CARTE Coop Pronto".
func extractPartyNameFromDescription(description string) string {
	for _, prefix := range []string{"PMT TWINT", "PMT CARTE", "VIRT BANC", "BCV-NET"} {
		if strings.HasPrefix(description, prefix) {
			if remaining := strings.TrimSpace(description[len(prefix):]); remaining != "" {
				return remaining
			}
		}
	}
	return ""
}

// setTransactionTypeFromDescription derives the payment channel from the
// description's leading marker.
func setTransactionTypeFromDescription(description string) string {
	switch {
	case strings.HasPrefix(description, "PMT TWINT"):
		return "TWINT"
	case strings.HasPrefix(description, "PMT CARTE"):
		return "CB"
	case strings.HasPrefix(description, "VIRT BANC"):
		return "Virement"
	case strings.HasPrefix(description, "BCV-NET"):
		return "Virement"
	case description == "ORDRE LSV +":
		return "Virement"
	}
	return ""
}
