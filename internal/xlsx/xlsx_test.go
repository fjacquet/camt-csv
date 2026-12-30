package xlsx_test

import (
	"bytes"
	"strings"
	"testing"

	"fjacquet/camt-csv/internal/xlsx"
	"fjacquet/camt-csv/internal/xlsx/xlsxtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRows(t *testing.T) {
	for _, inline := range []bool{false, true} {
		data := xlsxtest.Workbook(t, inline, []string{"Title"}, nil, []string{"", "a & b", "", "-12.5"})

		rows, err := xlsx.Rows(bytes.NewReader(data))

		require.NoError(t, err)
		assert.Equal(t, [][]string{{"Title"}, {"", "a & b", "", "-12.5"}}, rows)
	}
}

func TestRows_NotAWorkbook(t *testing.T) {
	for _, text := range []string{"", "Date;Montant\n", "PK\x03\x04broken"} {
		_, err := xlsx.Rows(strings.NewReader(text))
		require.ErrorIs(t, err, xlsx.ErrNotWorkbook)
	}
}
