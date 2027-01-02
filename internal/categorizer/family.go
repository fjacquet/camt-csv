package categorizer

import (
	"context"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/go-bankfiles/payee"
)

// FamilyStrategy gives a party never seen the category of the known names that read like it (payee.Families,
// ADR-022). It reads the mappings of the start of the run; one learnt since is for the next run.
type FamilyStrategy struct {
	creditors, debtors payee.Families[string]
	logger             logging.Logger
}

// NewFamilyStrategy creates a FamilyStrategy from the creditor and debtor mappings.
func NewFamilyStrategy(creditorMappings, debtorMappings map[string]string, logger logging.Logger) *FamilyStrategy {
	return &FamilyStrategy{creditors: newFamilies(creditorMappings), debtors: newFamilies(debtorMappings), logger: logger}
}

// newFamilies leaves out the names that nobody has filed.
func newFamilies(mappings map[string]string) payee.Families[string] {
	var known []payee.Known[string]
	for name, category := range mappings {
		if !models.IsUnknownCategory(category) && category != "Uncategorized (AI)" {
			known = append(known, payee.Known[string]{Name: name, Category: category})
		}
	}
	return payee.NewFamilies(known)
}

// Name returns the name of this strategy for logging and debugging.
func (s *FamilyStrategy) Name() string { return "Family" }

// Categorize looks for the names that read like that of the party.
func (s *FamilyStrategy) Categorize(_ context.Context, tx Transaction) (models.Category, bool, error) {
	known := s.creditors
	if tx.IsDebtor {
		known = s.debtors
	}
	name, found := known.Category(tx.PartyName)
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
