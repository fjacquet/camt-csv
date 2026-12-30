package categorizer

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/talent/statement"
	"golang.org/x/text/unicode/norm"
)

const (
	familyLeast   = 3  // names that begin alike before they decide
	familyPercent = 90 // of them that must share the category
)

// articles say nothing of a shop: a name that begins with one is no family.
var articles = strings.Fields("de du des d le la les l van von der den da di del y et und au aux the")

// votes counts the known names by category.
type votes map[string]int

// winner is the category of at least percent of the names, when there are least of them.
func (v votes) winner(least, percent int) (string, bool) {
	all := 0
	for _, n := range v {
		all += n
	}
	for category, n := range v {
		if all >= least && n*100 >= percent*all {
			return category, true
		}
	}
	return "", false
}

// families holds the known names of one direction, without shop number nor town.
type families struct {
	same   map[string]votes // the whole name
	begins map[string]votes // each run of first words
}

// FamilyStrategy gives a party never seen the category of the known names that read like it: the same shop
// under another number or town, else at least three names that begin alike and agree at 90 %. It reads
// the mappings of the start of the run; one learnt since is for the next run.
type FamilyStrategy struct {
	creditors, debtors families
	logger             logging.Logger
}

// NewFamilyStrategy creates a FamilyStrategy from the creditor and debtor mappings.
func NewFamilyStrategy(creditorMappings, debtorMappings map[string]string, logger logging.Logger) *FamilyStrategy {
	return &FamilyStrategy{creditors: newFamilies(creditorMappings), debtors: newFamilies(debtorMappings), logger: logger}
}

func newFamilies(mappings map[string]string) families {
	f := families{same: map[string]votes{}, begins: map[string]votes{}}
	vote := func(in map[string]votes, name, category string) {
		if in[name] == nil {
			in[name] = votes{}
		}
		in[name][category]++
	}
	for name, category := range mappings {
		if models.IsUnknownCategory(category) || category == "Uncategorized (AI)" {
			continue
		}
		key := familyKey(name)
		vote(f.same, key, category)
		for _, b := range beginnings(key) {
			vote(f.begins, b, category)
		}
	}
	return f
}

// familyKey is what the names of the shops of one chain have in common, as words without case, accents or signs.
func familyKey(name string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(statement.Alike(name)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case isWordRune(r):
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// beginnings are all the words of a name, then one less each time, while one of them says something.
func beginnings(key string) (list []string) {
	words := strings.Fields(key)
	for n := len(words); n > 0; n-- {
		if slices.ContainsFunc(words[:n], func(w string) bool { return utf8.RuneCountInString(w) > 2 && !slices.Contains(articles, w) }) {
			list = append(list, strings.Join(words[:n], " "))
		}
	}
	return list
}

func (f families) category(name string) (string, bool) {
	key := familyKey(name)
	if category, ok := f.same[key].winner(1, 100); ok {
		return category, true
	}
	for _, b := range beginnings(key) {
		if category, ok := f.begins[b].winner(familyLeast, familyPercent); ok {
			return category, true
		}
	}
	return "", false
}

// Name returns the name of this strategy for logging and debugging.
func (s *FamilyStrategy) Name() string { return "Family" }

// Categorize looks for the names that read like that of the party.
func (s *FamilyStrategy) Categorize(_ context.Context, tx Transaction) (models.Category, bool, error) {
	known := s.creditors
	if tx.IsDebtor {
		known = s.debtors
	}
	name, found := known.category(tx.PartyName)
	if !found {
		return models.Category{}, false, nil
	}
	s.logger.WithFields(
		logging.Field{Key: "strategy", Value: s.Name()},
		logging.Field{Key: "party", Value: tx.PartyName},
		logging.Field{Key: "category", Value: name},
	).Debug("Transaction categorized using names that read alike")
	return models.Category{Name: name, Description: categoryDescriptionFromName(name), Confidence: 0.97, Source: "family"}, true, nil
}
