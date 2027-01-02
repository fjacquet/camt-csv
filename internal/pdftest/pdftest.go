// Package pdftest writes small made-up PDF files for tests.
package pdftest

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

// column parts the runs of a line: two spaces or more.
var column = regexp.MustCompile(`\S+(?: \S+)*`)

// PDF returns a PDF file of the text, a form feed starting a page. Each run of a
// line that two spaces part from the next is placed at its character, in 10 point
// Courier: 6 points a character, from 30 points of the left edge.
func PDF(t testing.TB, text string) []byte {
	t.Helper()
	escape := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`)
	pages := strings.Split(text, "\f")
	// 1 is the catalog, 2 the page tree, 3 the font; then a page and its content for each.
	kids := make([]string, len(pages))
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 4+2*i)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding >>",
	}
	for i, page := range pages {
		content := "BT /F1 10 Tf"
		for n, line := range strings.Split(strings.TrimPrefix(page, "\n"), "\n") {
			for _, at := range column.FindAllStringIndex(line, -1) {
				s, err := charmap.Windows1252.NewEncoder().String(line[at[0]:at[1]])
				if err != nil {
					t.Fatal(err)
				}
				x := 30 + 6*len([]rune(line[:at[0]]))
				content += fmt.Sprintf(" 1 0 0 1 %d %d Tm (%s) Tj", x, 800-14*n, escape.Replace(s))
			}
		}
		content += " ET"
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents %d 0 R "+
				"/Resources << /Font << /F1 3 0 R >> >> >>", 5+2*i),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return b.Bytes()
}
