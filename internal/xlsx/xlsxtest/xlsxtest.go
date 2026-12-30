// Package xlsxtest writes small workbooks for tests.
package xlsxtest

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Workbook returns an XLSX file of one sheet. Texts are shared, or written in
// their cell when inline is set: banks do either. A cell that reads as a number
// is one; an empty cell is left out.
func Workbook(t testing.TB, inline bool, rows ...[]string) []byte {
	t.Helper()
	var sheet, texts strings.Builder
	count := 0
	for i, row := range rows {
		fmt.Fprintf(&sheet, `<row r="%d">`, i+1)
		for j, text := range row {
			ref := fmt.Sprintf("%c%d", 'A'+j, i+1)
			var escaped strings.Builder
			require.NoError(t, xml.EscapeText(&escaped, []byte(text)))
			_, err := strconv.ParseFloat(text, 64)
			switch {
			case text == "":
			case err == nil:
				fmt.Fprintf(&sheet, `<c r="%s"><v>%s</v></c>`, ref, text)
			case inline:
				fmt.Fprintf(&sheet, `<c r="%s" t="inlineStr"><is><t>%s</t></is></c>`, ref, escaped.String())
			default:
				fmt.Fprintf(&sheet, `<c r="%s" t="s"><v>%d</v></c>`, ref, count)
				fmt.Fprintf(&texts, `<si><t>%s</t></si>`, escaped.String())
				count++
			}
		}
		sheet.WriteString(`</row>`)
	}
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for name, body := range map[string]string{
		"xl/worksheets/sheet1.xml": `<worksheet ` + ns + `><sheetData>` + sheet.String() + `</sheetData></worksheet>`,
		"xl/sharedStrings.xml":     `<sst ` + ns + `>` + texts.String() + `</sst>`,
	} {
		if inline && name == "xl/sharedStrings.xml" {
			continue
		}
		w, err := z.Create(name)
		require.NoError(t, err)
		_, err = w.Write([]byte(xml.Header + body))
		require.NoError(t, err)
	}
	require.NoError(t, z.Close())
	return out.Bytes()
}
