package convert

import (
	"context"
	"errors"
	"fmt"
	"os"

	"fjacquet/camt-csv/cmd/root"
	internalcommon "fjacquet/camt-csv/internal/common"
	"fjacquet/camt-csv/internal/container"
	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/parser"
)

// errInvalidFormat is returned when a file fails format validation.
var errInvalidFormat = errors.New("file is not in a valid format")

// noCSV warns that an older file at the output path is not of this run.
const noCSV = "No transaction to write: no CSV was written, and an older file may stand at the output path"

// processFile processes a single file using the given parser with formatter support.
// Calls processFileWithErrorFormatted and calls log.Fatalf on error.
func processFile(ctx context.Context, p parser.FullParser, inputFile, outputFile string, validate bool, log logging.Logger, c *container.Container, format string) {
	if err := processFileWithErrorFormatted(ctx, p, inputFile, outputFile, validate, log, c, format); err != nil {
		log.Fatalf("%v", err)
	}
}

// processFileWithErrorFormatted processes a single file using the given parser with formatter support and returns an error on failure.
func processFileWithErrorFormatted(ctx context.Context, p parser.FullParser, inputFile, outputFile string, validate bool, log logging.Logger, c *container.Container, format string) error {
	// Set the logger on the parser using the new interface
	p.SetLogger(log)

	// Get formatter registry from container
	registry := c.GetFormatterRegistry()
	formatter, err := registry.Get(format)
	if err != nil {
		return fmt.Errorf("invalid format '%s': %w. Valid formats: standard, icompta, jumpsoft", format, err)
	}

	// Get delimiter from formatter
	delimiter := formatter.Delimiter()
	log.WithField("format", format).WithField("delimiter", string(delimiter)).Info("Using output format")

	if validate {
		log.Info("Validating format...")
		valid, err := p.ValidateFormat(inputFile)
		if err != nil {
			return fmt.Errorf("error validating file: %w", err)
		}
		if !valid {
			return errInvalidFormat
		}
		log.Info("Validation successful.")
	}

	// Open and parse the input file
	file, err := os.Open(inputFile) // #nosec G304 -- CLI tool requires user-provided file paths
	if err != nil {
		return fmt.Errorf("error opening input file: %w", err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			log.WithError(err).Warn("Failed to close file")
		}
	}()

	// Parse transactions
	parsed, err := p.Parse(ctx, file)
	if err != nil {
		return fmt.Errorf("error parsing file: %w", err)
	}

	// Write transactions using the selected formatter
	if err := internalcommon.WriteTransactionsToCSVWithFormatter(parsed.Transactions, outputFile, log, formatter, delimiter); err != nil {
		return fmt.Errorf("error writing CSV: %w", err)
	}

	n := len(parsed.Rejected)
	if parsed.Unproven {
		// Written all the same; the exit status says that it is to be checked.
		parser.WarnUnproven(log, inputFile, parsed)
		root.SetExitCode(1)
	}
	if n == 0 {
		switch {
		case !parsed.Unproven:
			log.Info("Conversion completed successfully!")
		case len(parsed.Transactions) == 0:
			log.Warn(noCSV)
		}
		return nil
	}

	// The CSV holds the other rows; the exit status says that some are missing.
	parser.WarnRejected(log, inputFile, parsed.Rejected)
	message := "Some rows could not be read"
	if len(parsed.Transactions) == 0 {
		message = noCSV
	}
	log.Warn(message, logging.Field{Key: "rejected", Value: n})
	root.SetExitCode(1)
	return nil
}
