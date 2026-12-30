package categorizer

import (
	"context"
	"testing"

	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/store"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFamily(t *testing.T) {
	c := NewCategorizer(nil, nil, &store.MockCategoryStore{
		Categories: []models.CategoryConfig{{Name: "Assurances", Keywords: []string{"zurich"}}, {Name: "Voiture", Keywords: []string{"garage"}}},
		DebtorMappings: map[string]string{
			"coop pronto 3521, montreux ch": "Courses", "coop-2231 sion": "Courses", "coop ts bulle": "Courses",
			"modele un": "Loisirs", "modele deux": "Loisirs", "modele trois": "Courses",
			"k kiosk nord": "Courses", "k kiosk sud": "Courses", "k kiosk gare": "Courses",
			"le four": "Restaurants", "le bol": "Restaurants", "le grill": "Restaurants",
			"rien un": "Non Classé", "rien deux": "Non Classé", "rien trois": "Non Classé",
		},
		CreditorMappings: map[string]string{"coop-2231 sion": "Remboursements"},
	}, testLogger(), false, 0.70)
	t.Cleanup(c.Shutdown)

	for name, tt := range map[string]struct {
		party        string
		debtor       bool
		want, source string
	}{
		"exact first":               {"COOP TS BULLE", true, "Courses", "direct_mapping"},
		"another number and town":   {"Coop Pronto 9999, Sion CH", true, "Courses", "family"},
		"a branch never seen":       {"COOP CITY AIGLE", true, "Courses", "family"},
		"before a keyword":          {"Coop Garage", true, "Courses", "family"},
		"each direction for itself": {"coop-4444 aigle", false, "Remboursements", "family"},
		"names that disagree":       {"modele quatre", true, "", ""},
		"a letter is no family":     {"k mart", true, "", ""},
		"nor is an article":         {"le pneu", true, "", ""},
		"nor what nobody filed":     {"rien quatre", true, "", ""},
		"the town is no insurance":  {"Magasin Modele, 8005 Zurich CH", true, "", ""},
		"the insurance is one":      {"Zurich Versicherung", true, "Assurances", "keyword"},
	} {
		t.Run(name, func(t *testing.T) {
			got, found := c.CategorizeLocal(context.Background(), Transaction{PartyName: tt.party, IsDebtor: tt.debtor})
			require.Equal(t, tt.want != "", found, "%+v", got)
			assert.Equal(t, tt.want, got.Name)
			assert.Equal(t, tt.source, got.Source)
		})
	}
}
