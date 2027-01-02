package bankparser

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"slices"
	"strings"
	"time"

	"fjacquet/camt-csv/internal/common"
	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/go-bankfiles/statement"
)

// atLayout is how the library writes a time of day.
const atLayout = "2006-01-02T15:04:05"

// Viseca converts a row of the export of Viseca's One card portal.
//
// The monthly payment of the card to its issuer is left out unless keepPayments:
// the bank statement carries the same payment, and an accounting tool that books
// that debit as a transfer to the card account would credit the card twice.
func Viseca(keepPayments bool) Converter {
	return func(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
		if row.Kind == "transfer" && !keepPayments {
			return nil, "card settlement", nil
		}
		if row.Amount.IsZero() {
			return nil, "amount zero", nil
		}

		date, err := dateOf(row)
		if err != nil {
			return nil, "", err
		}

		// Anything not booked is pending: the iCompta formatter turns an unknown
		// status into "cleared".
		status := "BOOK"
		if row.Pending != "" {
			status = "PDNG"
		}

		builder := models.NewTransactionBuilder().
			// The export carries its own identifier; do not mint a UUID.
			WithID("").
			WithBookkeepingNumber(row.Ref).
			WithDatetime(date).
			WithAmount(row.Amount, row.Currency).
			WithStatus(status).
			WithDescription(row.Text).
			WithPartyName(row.Bank.Name).
			// Viseca's "merchant"/"fee" is kept as Product, not Type: Build copies
			// a set Type into Investment.
			WithProduct(row.Bank.Type)
		if row.ValueOn != "" {
			builder = builder.WithValueDate(row.ValueOn)
		}
		if row.Amount.IsNegative() {
			builder = builder.AsDebit().WithPayee(row.Bank.Name, "")
		} else {
			builder = builder.AsCredit().WithPayer(row.Bank.Name, "")
		}
		if row.OriginalAmount != nil {
			builder = builder.WithOriginalAmount(row.OriginalAmount.Abs(), row.OriginalCurrency)
		}
		if row.Rate != nil {
			builder = builder.WithExchangeRate(*row.Rate)
		}

		tx, err := builder.Build()
		if err != nil {
			return nil, "", err
		}
		return []models.Transaction{tx}, "", nil
	}
}

// Revolut converts a row of the export of a Revolut account. Only completed rows
// are written.
func Revolut(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	if row.Pending != "" {
		return nil, "not completed", nil
	}
	if row.Amount.IsZero() {
		return nil, "amount zero", nil
	}

	booked, err := time.Parse(time.DateOnly, row.BookedOn)
	if err != nil {
		return nil, "", err
	}
	operated, err := dateOf(row)
	if err != nil {
		return nil, "", err
	}

	// The fee is part of row.Amount, and Fees stays empty: iCompta reads it only
	// on investments, so the balance would lose it.
	builder := models.NewTransactionBuilder().
		WithStatus(models.StatusCompleted).
		WithDatetime(booked).
		WithValueDatetime(operated).
		WithDescription(row.Text).
		WithAmount(row.Amount, row.Currency).
		WithPartyName(row.Bank.Name).
		WithType(row.Bank.Type).
		WithInvestment(row.Bank.Type).
		WithProduct(row.Bank.Product).
		WithAccountKey(revolutAccountKey(row.Bank.Product, row.Currency))
	if row.Bank.Type == "EXCHANGE" {
		builder = builder.WithOriginalAmount(row.Amount.Abs(), row.Currency)
	}
	if row.Amount.IsNegative() {
		builder = builder.AsDebit().WithPayee(row.Bank.Name, "")
	} else {
		builder = builder.AsCredit().WithPayer(row.Bank.Name, "")
	}

	tx, err := builder.Build()
	if err != nil {
		return nil, "", err
	}
	return []models.Transaction{tx}, "", nil
}

// NewDebit creates the adapter of Visa Debit exports, a CSV that the library
// reads through a column mapping.
func NewDebit(logger logging.Logger) *Adapter {
	a := New(logger, "csv", Debit)
	a.mapping = debitMapping
	return a
}

// debitMapping is how to read a Visa Debit export. It refuses a file whose
// header lacks a column of that export.
func debitMapping(data []byte) (*statement.Mapping, bool) {
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = ';'
	header, err := r.Read()
	if err != nil || common.MissingColumn(header, "Bénéficiaire", "Date", "Montant", "Monnaie") != "" {
		return nil, false
	}
	for i := range header {
		header[i] = common.NormalizeHeaderName(header[i])
	}
	// A column from 1, or 0 when the file has none.
	column := func(name string) int { return slices.Index(header, name) + 1 }

	// An error of Guess is one of the file, which Parse reports.
	guess, _, _, _ := statement.Guess(data)
	return &statement.Mapping{
		// The header matched as UTF-8: another byte is a fault of the file, which Parse reports.
		Encoding:  "utf-8",
		Separator: ";",
		Header:    true,
		Date:      column("Date"),
		Amount:    column("Montant"),
		Currency:  column("Monnaie"),
		Payee:     column("Bénéficiaire"),
		Text:      column("Bénéficiaire"),
		Ref:       column("Referenznummer"),
		Note:      column("Status Kontoführung"),
		// Guess gives no date format without dates, or when half of them or more cannot be read:
		// the rows that do not fit this one are then rejected one by one.
		DateFormat: cmp.Or(guess.DateFormat, "02.01.2006"),
		Decimal:    cmp.Or(guess.Decimal, "."),
	}, true
}

// Debit converts a row of a Visa Debit export.
func Debit(_ statement.Statement, row statement.Row) ([]models.Transaction, string, error) {
	if row.Amount.IsZero() {
		return nil, "amount zero", nil
	}
	date, err := dateOf(row)
	if err != nil {
		return nil, "", err
	}
	builder := models.NewTransactionBuilder().
		WithDatetime(date).
		WithValueDatetime(date).
		WithDescription(strings.TrimPrefix(row.Text, "PMT CARTE ")).
		WithAmount(row.Amount, row.Currency).
		WithEntryReference(row.Ref).
		WithStatus(row.Note)
	if row.Amount.IsNegative() {
		builder = builder.AsDebit()
	} else {
		builder = builder.AsCredit()
	}
	tx, err := builder.Build()
	if err != nil {
		return nil, "", err
	}
	return []models.Transaction{tx}, "", nil
}

// revolutAccountKey names the Revolut sub-account a row belongs to. Revolut
// exports one file per product and currency under a random file name, so the row
// is the only place the account is stated: revolut-chf, revolut-eur,
// revolut-chf-savings.
func revolutAccountKey(product, currency string) string {
	key := "revolut-" + strings.ToLower(currency)
	if p := strings.ToLower(product); p != "" && p != "current" {
		key += "-" + p
	}
	return key
}

// dateOf is when the payment was made, with its time of day where the file gives
// one: a folder's rows are sorted by it.
func dateOf(row statement.Row) (time.Time, error) {
	if row.At != "" {
		return time.Parse(atLayout, row.At)
	}
	return time.Parse(time.DateOnly, row.OperatedOn)
}
