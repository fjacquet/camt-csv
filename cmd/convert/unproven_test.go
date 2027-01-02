package convert

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fjacquet/camt-csv/cmd/root"
	"fjacquet/camt-csv/internal/batch"
	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/pdftest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A guess is written, warned about, counted, and ends with status 1.
func TestGuessedPDFIsReported(t *testing.T) {
	c := newTestContainer(t)
	resolve, err := resolverFor(c, "pdf", c.GetLogger())
	require.NoError(t, err)
	inputDir := t.TempDir()
	input := filepath.Join(inputDir, "in.pdf")
	require.NoError(t, os.WriteFile(input, pdftest.PDF(t, "05.01.26 Boulangerie Alpha CHF 12.50\n"), 0o600))

	invited := func(logger *logging.MockLogger) bool {
		for _, e := range logger.GetEntries() {
			if e.Level == "WARN" && strings.Contains(e.Message, "Open an issue") &&
				strings.Contains(e.Message, "Never attach a real statement") {
				return true
			}
		}
		return false
	}

	t.Run("file", func(t *testing.T) {
		root.ResetExitCode()
		defer root.ResetExitCode()
		logger := logging.NewMockLogger()
		output := filepath.Join(t.TempDir(), "out.csv")
		res, err := resolve(input)
		require.NoError(t, err)

		require.NoError(t, processFileWithErrorFormatted(
			context.Background(), res.Parser, input, output, false, logger, c, "standard"))

		assert.FileExists(t, output)
		assert.Equal(t, 1, root.ExitCode())
		assert.True(t, invited(logger))
		assert.False(t, logger.HasEntry("INFO", "Conversion completed successfully!"))
	})

	t.Run("folder", func(t *testing.T) {
		root.ResetExitCode()
		defer root.ResetExitCode()
		logger := logging.NewMockLogger()
		output := filepath.Join(t.TempDir(), "out.csv")

		convertDirectory(context.Background(), c, resolve, inputDir, output, logger, "standard", false)

		assert.Equal(t, 1, root.ExitCode())
		data, err := os.ReadFile(batch.ManifestPathFor(output)) // #nosec G304 -- test file
		require.NoError(t, err)
		assert.Contains(t, string(data), `"guessed": true`)
	})
}

// An unproven file with nothing to write says so: an older CSV may be taken for it.
func TestUnprovenFileWithNoTransaction(t *testing.T) {
	c := newTestContainer(t)
	resolve, err := resolverFor(c, "pdf", c.GetLogger())
	require.NoError(t, err)
	input := filepath.Join(t.TempDir(), "in.pdf")
	require.NoError(t, os.WriteFile(input, pdftest.PDF(t, "05.01.26 Boulangerie Alpha CHF 0.00\n"), 0o600))
	res, err := resolve(input)
	require.NoError(t, err)
	root.ResetExitCode()
	defer root.ResetExitCode()
	logger := logging.NewMockLogger()
	output := filepath.Join(t.TempDir(), "out.csv")

	require.NoError(t, processFileWithErrorFormatted(
		context.Background(), res.Parser, input, output, false, logger, c, "standard"))

	assert.NoFileExists(t, output)
	assert.Equal(t, 1, root.ExitCode())
	assert.True(t, logger.HasEntry("WARN", noCSV))
}
