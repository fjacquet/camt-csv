package categorizer

import (
	"slices"
	"testing"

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
