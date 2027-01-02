package categorizer

import (
	"context"
	"strings"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/go-bankfiles/payee"
)

// KeywordStrategy implements categorization using keyword pattern matching
// from category configuration loaded from YAML files.
type KeywordStrategy struct {
	categories []models.CategoryConfig
	logger     logging.Logger
}

// NewKeywordStrategy creates a new KeywordStrategy instance.
func NewKeywordStrategy(categories []models.CategoryConfig, _ CategoryStoreInterface, logger logging.Logger) *KeywordStrategy {
	strategy := &KeywordStrategy{
		categories: categories,
		logger:     logger,
	}

	return strategy
}

// Name returns the name of this strategy for logging and debugging.
func (s *KeywordStrategy) Name() string {
	return "Keyword"
}

// Categorize attempts to categorize a transaction using keyword pattern matching.
func (s *KeywordStrategy) Categorize(ctx context.Context, tx Transaction) (models.Category, bool, error) {
	// If party name is empty, cannot categorize
	if strings.TrimSpace(tx.PartyName) == "" {
		return models.Category{}, false, nil
	}

	// Each text is made ready once, without its town: Zurich is an insurance too.
	partyName := payee.WordsOf(tx.PartyName)
	description := payee.WordsOf(tx.Info)

	// Try to match against category keywords
	for _, categoryConfig := range s.categories {
		for _, keyword := range categoryConfig.Keywords {
			// Check if keyword appears in party name or description, as a whole word
			if partyName.Has(keyword) || description.Has(keyword) {
				s.logger.WithFields(
					logging.Field{Key: "strategy", Value: s.Name()},
					logging.Field{Key: "party", Value: tx.PartyName},
					logging.Field{Key: "keyword", Value: keyword},
					logging.Field{Key: "category", Value: categoryConfig.Name},
				).Debug("Transaction categorized using keyword matching")

				category := models.Category{
					Name:        categoryConfig.Name,
					Description: categoryDescriptionFromName(categoryConfig.Name),
					Confidence:  0.95, // High confidence for keyword matches
					Source:      "keyword",
				}

				return category, true, nil
			}
		}
	}

	return models.Category{}, false, nil
}
