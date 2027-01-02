package categorizer

import (
	"context"
	"slices"
	"strings"
	"testing"

	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/store"

	"github.com/fjacquet/go-bankfiles/payee"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The categories shipped here are those that talent ships too: the library holds the list.
func TestCategoriesFileHoldsTheSharedNames(t *testing.T) {
	categories, err := store.NewCategoryStore("../../database/categories.yaml", "", "").LoadCategories()
	require.NoError(t, err)
	var names []string
	for _, c := range categories {
		names = append(names, c.Name)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n == "Non Classé" })
	assert.ElementsMatch(t, payee.Categories(), names)
}

// Accents and signs do not count in a keyword: two categories must not claim one word under two writings.
func TestKeywordsOfTwoCategoriesStayApart(t *testing.T) {
	categories, err := store.NewCategoryStore("../../database/categories.yaml", "", "").LoadCategories()
	require.NoError(t, err)
	type written struct{ keyword, category string }
	seen := map[string][]written{}
	for _, c := range categories {
		for _, keyword := range c.Keywords {
			key := payee.Key(keyword)
			for _, other := range seen[key] {
				if other.category != c.Name && !strings.EqualFold(other.keyword, keyword) {
					t.Errorf("%q of %s and %q of %s are the same word", other.keyword, other.category, keyword, c.Name)
				}
			}
			seen[key] = append(seen[key], written{keyword, c.Name})
		}
	}
}

func TestShippedKeywords(t *testing.T) {
	categories, err := store.NewCategoryStore("../../database/categories.yaml", "", "").LoadCategories()
	require.NoError(t, err)
	strategy := NewKeywordStrategy(categories, nil, &logging.MockLogger{})
	for party, want := range map[string]string{
		"DISNEY STORE PARIS": "Loisirs",
		"Disney Plus":        "Abonnements",
		"COMPTE EPARGNE":     "Épargne",
		"PRET A MANGER":      "", // no category by keyword
		"Remboursement prêt": "Prêts",
	} {
		category, found, err := strategy.Categorize(context.Background(), Transaction{PartyName: party})
		require.NoError(t, err)
		assert.Equal(t, want != "", found, party)
		assert.Equal(t, want, category.Name, party)
	}
}
