// Package creditagricoleparser converts the XLSX download of the French bank
// Crédit Agricole into the shared Transaction model.
//
// One sheet holds every account of the customer, one after the other: its
// holder, its number, its balance at the day of the download, then its
// operations, newest first. The number of the account goes with each
// transaction, so that accounts can be told apart afterwards.
package creditagricoleparser

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"fjacquet/camt-csv/internal/common"
	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"
	"fjacquet/camt-csv/internal/xlsx"

	"github.com/fjacquet/go-bankfiles/payee"
	"github.com/shopspring/decimal"
)

const (
	bank      = "Crédit Agricole"
	currency  = "EUR"
	dayFormat = "02/01/2006"
	received  = "Virement en votre faveur"
	sent      = "Virement émis"
	debited   = "Prélèvement"
)

var (
	header        = []string{"Date d'opération", "Libellé", "Débit euros", "Crédit euros"}
	accountNumber = regexp.MustCompile(`n° ?(\d+)$`)
	day           = regexp.MustCompile(`^\d{2}/\d{2}/\d{4}$`)
	fromPerson    = regexp.MustCompile(`(?i)^DE (?:M OU MME|MME|MLLE|MR|M)\.? (.+)$`)
	// What the bank itself takes or pays.
	ownKinds = []string{"Frais", "Cotisation", "Intérêts", "Souscription", "Rétro"}
)

// recognized reports whether the rows are those of a Crédit Agricole download.
func recognized(rows [][]string) bool {
	return len(rows) > 0 && strings.HasPrefix(rows[0][0], "Téléchargement du ") &&
		slices.ContainsFunc(rows, func(row []string) bool { return slices.Equal(row, header) })
}

// account is one section of the sheet.
type account struct {
	number  string
	balance decimal.Decimal
	moved   decimal.Decimal
	count   int
}

// Parse reads the workbook and returns the categorized transactions of all its
// accounts. The balance that each account had before them is logged: the file
// gives the last one only, and whoever opens the account elsewhere needs it.
//
// A credit written with a minus sign says two opposite things: its row is
// rejected.
func Parse(ctx context.Context, r io.Reader, logger logging.Logger, categorizer models.TransactionCategorizer) (parser.Parsed, error) {
	rows, err := xlsx.Rows(r)
	if err != nil {
		return parser.Parsed{}, err
	}
	if !recognized(rows) {
		return parser.Parsed{}, parser.ErrFormatNotRecognized
	}

	var transactions []models.Transaction
	var rejected []parser.Rejection
	var accounts []*account
	for i, row := range rows {
		row = append(slices.Clone(row), make([]string, len(header))...)
		first := oneLine(row[0])
		if m := accountNumber.FindStringSubmatch(first); m != nil {
			accounts = append(accounts, &account{number: m[1]})
			continue
		}
		if len(accounts) == 0 {
			continue
		}
		current := accounts[len(accounts)-1]
		switch {
		case strings.HasPrefix(oneLine(row[1]), "Solde au "):
			if current.balance, err = euros(row[2]); err != nil {
				return parser.Parsed{}, err
			}
		case day.MatchString(first) && row[2] == "" && negative(row[3]):
			rejected = append(rejected, parser.Rejection{Line: i + 1, Reason: "amount"})
		case day.MatchString(first):
			tx, err := operation(current.number, first, row)
			if err != nil {
				return parser.Parsed{}, err
			}
			current.moved = current.moved.Add(tx.Amount)
			current.count++
			transactions = append(transactions, tx)
		}
	}
	for _, a := range accounts {
		logger.Info("Account of the Crédit Agricole file",
			logging.Field{Key: "account", Value: a.number},
			logging.Field{Key: "transactions", Value: a.count},
			logging.Field{Key: "opening_balance", Value: a.balance.Sub(a.moved).StringFixed(2)},
			logging.Field{Key: "closing_balance", Value: a.balance.StringFixed(2)})
	}
	transactions, err = common.ProcessTransactionsWithCategorizationStats(ctx, transactions, logger, categorizer, bank)
	if err != nil {
		return parser.Parsed{}, err
	}
	return parser.Parsed{Transactions: transactions, Rejected: rejected}, nil
}

func operation(number, date string, row []string) (models.Transaction, error) {
	debit, credit := row[2], row[3]
	if (debit == "") == (credit == "") {
		return models.Transaction{}, fmt.Errorf("operation of %s: one of debit and credit is expected", date)
	}
	on, err := time.Parse(dayFormat, date)
	if err != nil {
		return models.Transaction{}, err
	}
	amount, err := euros(debit + credit)
	if err != nil {
		return models.Transaction{}, err
	}
	party, description := read(row[1])
	b := models.NewTransactionBuilder().
		// The file has no identifier; do not mint a UUID.
		WithID("").
		WithIBAN(number).
		WithDatetime(on).
		WithStatus("BOOK").
		WithDescription(description).
		WithPartyName(party)
	if debit != "" {
		return b.WithAmount(amount.Abs().Neg(), currency).AsDebit().WithPayee(party, "").Build()
	}
	return b.WithAmount(amount, currency).AsCredit().WithPayer(party, "").Build()
}

func negative(text string) bool {
	amount, err := euros(text)
	return err == nil && amount.IsNegative()
}

// euros reads "1 234,56 €" as well as the plain "1234.56" of a number.
func euros(text string) (decimal.Decimal, error) {
	kept := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r) || r == '€':
			return -1
		case r == ',':
			return '.'
		}
		return r
	}, text)
	amount, err := decimal.NewFromString(kept)
	if err != nil {
		return amount, fmt.Errorf("unreadable amount %q", text)
	}
	return amount, nil
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// read gives the other party and the description of a label, "kind - details".
// Where the bank names nobody the kind stands for the party: a message is not a
// name.
func read(label string) (party, description string) {
	var parts []string
	for _, p := range strings.Split(strings.ReplaceAll(label, "\n", " - "), " - ") {
		if p = oneLine(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return bank, ""
	}
	// The bank writes a message twice, the first time cut short.
	said := []string{parts[0]}
	for i, p := range parts[1:] {
		if i+2 < len(parts) && strings.HasPrefix(parts[i+2], p) {
			continue
		}
		said = append(said, p)
	}
	return partyOf(parts), strings.Join(said, " - ")
}

func partyOf(parts []string) string {
	kind := parts[0]
	if slices.ContainsFunc(ownKinds, func(k string) bool { return strings.HasPrefix(kind, k) }) {
		return bank
	}
	if len(parts) < 2 {
		return kind
	}
	who, message := parts[1], ""
	if len(parts) > 2 {
		message = parts[2]
	}
	switch kind {
	case debited:
		return payee.Clean(who)
	case received:
		if m := fromPerson.FindStringSubmatch(who); m != nil {
			return payee.Clean(m[1])
		}
		// A firm is written in capitals, a message as it was typed.
		if who == strings.ToUpper(who) {
			return payee.Clean(who)
		}
		return "Virement reçu"
	case sent:
		if _, name, ok := strings.Cut(who, " vers "); ok {
			return payee.Clean(name)
		}
		if name, ok := strings.CutPrefix(who, "WEB "); ok {
			return payee.Clean(withoutMessage(name, message))
		}
	}
	return kind
}

// withoutMessage takes off the end of name where the message, repeated after it,
// begins: "JEAN MODELE loye" before "loyer de mai" is "JEAN MODELE".
func withoutMessage(name, message string) string {
	words := strings.Fields(name)
	for i := 1; i < len(words); i++ {
		if strings.HasPrefix(message, strings.Join(words[i:], " ")) {
			return strings.Join(words[:i], " ")
		}
	}
	return name
}
