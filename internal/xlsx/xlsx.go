// Package xlsx reads the cells of the first sheet of an Excel workbook as text.
//
// It covers what the exports of banks hold: texts, shared or inline, and plain
// numbers. Styles, formulas and dates kept as numbers are left as written.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	maxFile  = 10 << 20
	maxPart  = 50 << 20 // once uncompressed
	maxWidth = 256
	sheet    = "xl/worksheets/sheet1.xml"
	texts    = "xl/sharedStrings.xml"
)

// ErrNotWorkbook says that the data is no Excel workbook.
var ErrNotWorkbook = errors.New("not an XLSX workbook")

type richText struct {
	Text string   `xml:"t"`
	Runs []string `xml:"r>t"`
}

func (t richText) String() string { return t.Text + strings.Join(t.Runs, "") }

type cell struct {
	Ref    string   `xml:"r,attr"`
	Type   string   `xml:"t,attr"`
	Value  string   `xml:"v"`
	Inline richText `xml:"is"`
}

// Rows returns the rows of the first sheet that hold something. Every row is as
// wide as its last filled cell; an empty cell is "".
func Rows(r io.Reader) ([][]string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err != nil {
		return nil, fmt.Errorf("read workbook: %w", err)
	}
	if len(data) > maxFile {
		return nil, fmt.Errorf("workbook larger than %d MB", maxFile>>20)
	}
	book, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrNotWorkbook
	}

	var shared struct {
		Items []richText `xml:"si"`
	}
	if err := part(book, texts, &shared); err != nil && !errors.Is(err, ErrNotWorkbook) {
		return nil, err
	}
	var content struct {
		Rows []struct {
			Cells []cell `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := part(book, sheet, &content); err != nil {
		return nil, err
	}

	var rows [][]string
	for _, line := range content.Rows {
		var row []string
		for i, c := range line.Cells {
			at := column(c.Ref, i)
			if at >= maxWidth {
				return nil, fmt.Errorf("cell %s is out of range", c.Ref)
			}
			text := c.Value
			switch c.Type {
			case "s":
				n, err := strconv.Atoi(c.Value)
				if err != nil || n < 0 || n >= len(shared.Items) {
					return nil, fmt.Errorf("cell %s names no text", c.Ref)
				}
				text = shared.Items[n].String()
			case "inlineStr":
				text = c.Inline.String()
			}
			if text == "" {
				continue
			}
			for len(row) <= at {
				row = append(row, "")
			}
			row[at] = text
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// part decodes one file of the workbook; a workbook without it is none for us.
func part(book *zip.Reader, name string, into any) error {
	f, err := book.Open(name)
	if err != nil {
		return ErrNotWorkbook
	}
	defer func() { _ = f.Close() }()
	limited := &io.LimitedReader{R: f, N: maxPart}
	if err := xml.NewDecoder(limited).Decode(into); err != nil {
		if limited.N <= 0 {
			return fmt.Errorf("%s is larger than %d MB", name, maxPart>>20)
		}
		return fmt.Errorf("read %s: %w", name, err)
	}
	return nil
}

// column is the index of the column of a reference such as "B7", else fallback.
func column(ref string, fallback int) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		if n = n*26 + int(r-'A') + 1; n > maxWidth {
			return maxWidth
		}
	}
	if n == 0 {
		return fallback
	}
	return n - 1
}
