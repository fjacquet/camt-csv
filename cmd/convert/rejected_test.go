package convert

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"fjacquet/camt-csv/cmd/root"
	"fjacquet/camt-csv/internal/batch"
	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/models"
	"fjacquet/camt-csv/internal/parser"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oneRejected is a parser that reads one row of a file, unless noneRead, and
// cannot read another.
type oneRejected struct {
	parser.BaseParser
	noneRead bool
}

func (*oneRejected) ValidateFormat(string) (bool, error) { return true, nil }

func (p *oneRejected) Parse(context.Context, io.Reader) (parser.Parsed, error) {
	tx, err := models.NewTransactionBuilder().
		WithDate("2026-03-02").
		WithAmount(decimal.NewFromInt(-5), "CHF").
		Build()
	if err != nil {
		return parser.Parsed{}, err
	}
	parsed := parser.Parsed{
		Transactions: []models.Transaction{tx},
		Rejected:     []parser.Rejection{{Line: 3, Reason: "amount"}},
	}
	if p.noneRead {
		parsed.Transactions = []models.Transaction{}
	}
	return parsed, nil
}

// warnedRejection reports whether a row was named by its line and reason, and
// counted.
func warnedRejection(t *testing.T, logger *logging.MockLogger) {
	t.Helper()
	var named, counted bool
	for _, e := range logger.GetEntries() {
		if e.Level != "WARN" {
			continue
		}
		fields := map[string]any{}
		for _, f := range e.Fields {
			fields[f.Key] = f.Value
		}
		named = named || (fields["line"] == 3 && fields["reason"] == "amount")
		counted = counted || fields["rejected"] == 1
	}
	assert.True(t, named, "a warning names the line and the reason")
	assert.True(t, counted, "a warning counts the rows not read")
}

func TestRejectedRowIsReported(t *testing.T) {
	c := newTestContainer(t)
	inputDir := t.TempDir()
	input := filepath.Join(inputDir, "in.csv")
	require.NoError(t, os.WriteFile(input, []byte("made up\n"), 0o600))

	t.Run("file", func(t *testing.T) {
		root.ResetExitCode()
		defer root.ResetExitCode()
		logger := logging.NewMockLogger()
		output := filepath.Join(t.TempDir(), "out.csv")

		require.NoError(t, processFileWithErrorFormatted(
			context.Background(), &oneRejected{}, input, output, false, logger, c, "standard"))

		assert.FileExists(t, output)
		assert.Equal(t, 1, root.ExitCode())
		warnedRejection(t, logger)
		assert.False(t, logger.HasEntry("INFO", "Conversion completed successfully!"))
		assert.True(t, logger.HasEntry("WARN", "Some rows could not be read"))
	})

	t.Run("file with no row read", func(t *testing.T) {
		root.ResetExitCode()
		defer root.ResetExitCode()
		logger := logging.NewMockLogger()
		output := filepath.Join(t.TempDir(), "out.csv")

		require.NoError(t, processFileWithErrorFormatted(
			context.Background(), &oneRejected{noneRead: true}, input, output, false, logger, c, "standard"))

		assert.NoFileExists(t, output)
		assert.Equal(t, 1, root.ExitCode())
		assert.True(t, logger.HasEntry("WARN",
			"No transaction to write: no CSV was written, and an older file may stand at the output path"))
		assert.False(t, logger.HasEntry("INFO", "Conversion completed successfully!"))
	})

	t.Run("folder", func(t *testing.T) {
		root.ResetExitCode()
		defer root.ResetExitCode()
		logger := logging.NewMockLogger()
		output := filepath.Join(t.TempDir(), "out.csv")

		convertDirectory(context.Background(), c, batch.PinnedResolver(&oneRejected{}),
			inputDir, output, logger, "standard", false)

		assert.Equal(t, 1, root.ExitCode())
		warnedRejection(t, logger)

		data, err := os.ReadFile(batch.ManifestPathFor(output)) // #nosec G304 -- test file
		require.NoError(t, err)
		var manifest struct {
			Results []struct {
				Rejected []map[string]any `json:"rejected"`
			} `json:"results"`
		}
		require.NoError(t, json.Unmarshal(data, &manifest))
		require.Len(t, manifest.Results, 1)
		assert.Equal(t, []map[string]any{{"line": 3.0, "reason": "amount"}}, manifest.Results[0].Rejected)
	})
}
