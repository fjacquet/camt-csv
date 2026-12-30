package categorizer

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"

	"github.com/fjacquet/talent/statement"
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

	// Performance optimization: Use helper function with strings.Builder to minimize allocations
	// during case conversion in the categorization hot path
	// Without its town: Zurich is an insurance too.
	partyName := strings.ToUpper(statement.WithoutTown(strings.TrimSpace(tx.PartyName)))
	description := strings.ToUpper(tx.Info)

	// Try to match against category keywords
	for _, categoryConfig := range s.categories {
		for _, keyword := range categoryConfig.Keywords {
			// Performance optimization: Use helper function to minimize allocations in keyword matching loop
			keywordUpper := strings.ToUpper(keyword)

			// Check if keyword appears in party name or description, as a whole word
			if containsWord(partyName, keywordUpper) || containsWord(description, keywordUpper) {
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

// containsWord reports whether needle occurs in haystack with no letter or
// digit directly on either side. A keyword is a word, not a fragment: "AI" must
// match "FUND AI" but not "SAINT", and "RC" must not match "ARRCO". Both strings
// are expected to be upper-cased already; needle may span several words or
// contain punctuation ("CAISSE DE PENSION", "B&B").
func containsWord(haystack, needle string) bool {
	if needle == "" {
		return false
	}
	for from := 0; from <= len(haystack)-len(needle); {
		i := strings.Index(haystack[from:], needle)
		if i < 0 {
			return false
		}
		start := from + i
		end := start + len(needle)
		before, _ := utf8.DecodeLastRuneInString(haystack[:start])
		after, _ := utf8.DecodeRuneInString(haystack[end:])
		if !isWordRune(before) && !isWordRune(after) {
			return true
		}
		from = start + 1
	}
	return false
}

// isWordRune reports whether r is part of a word. The zero rune that the utf8
// decoders return at either end of a string counts as a boundary.
func isWordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}
