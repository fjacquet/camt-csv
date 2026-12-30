// Package container provides dependency injection for the camt-csv application.
// It centralizes the creation and wiring of all application dependencies,
// making them explicit and testable.
package container

import (
	"context"
	"fmt"
	"os"

	"fjacquet/camt-csv/internal/camtparser"
	"fjacquet/camt-csv/internal/categorizer"
	"fjacquet/camt-csv/internal/config"
	"fjacquet/camt-csv/internal/creditagricoleparser"
	"fjacquet/camt-csv/internal/debitparser"
	"fjacquet/camt-csv/internal/formatter"
	"fjacquet/camt-csv/internal/icompta"
	"fjacquet/camt-csv/internal/lendosphereparser"
	"fjacquet/camt-csv/internal/logging"
	"fjacquet/camt-csv/internal/parser"
	"fjacquet/camt-csv/internal/pdfparser"
	"fjacquet/camt-csv/internal/revolutcryptoparser"
	"fjacquet/camt-csv/internal/revolutinvestmentparser"
	"fjacquet/camt-csv/internal/revolutparser"
	"fjacquet/camt-csv/internal/selmaparser"
	"fjacquet/camt-csv/internal/store"
	"fjacquet/camt-csv/internal/visecaparser"
)

// ParserType defines the types of parsers available.
type ParserType string

const (
	CAMT              ParserType = "camt"
	PDF               ParserType = "pdf"
	Revolut           ParserType = "revolut"
	RevolutInvestment ParserType = "revolut-investment"
	RevolutCrypto     ParserType = "revolut-crypto"
	Selma             ParserType = "selma"
	Debit             ParserType = "debit"
	Viseca            ParserType = "viseca"
	CreditAgricole    ParserType = "credit-agricole"
	Lendosphere       ParserType = "lendosphere"
)

// Container holds all application dependencies and provides methods to access them.
// It acts as the central registry for dependency injection, ensuring that all
// components receive their required dependencies through constructors.
//
// Container is immutable after creation - all fields are private and can only
// be accessed through getter methods. This prevents accidental modification
// of dependencies after initialization.
type Container struct {
	// Core dependencies (private for immutability)
	logger      logging.Logger
	config      *config.Config
	store       *store.CategoryStore
	aiClient    categorizer.AIClient
	categorizer *categorizer.Categorizer

	// Parser registry (private for immutability)
	parsers map[ParserType]parser.FullParser

	// Formatter registry (lazily initialized)
	formatterRegistry *formatter.FormatterRegistry
}

// NewContainer creates and wires all application dependencies.
// This is the main entry point for dependency injection in the application.
//
// Parameters:
//   - cfg: Application configuration
//
// Returns:
//   - *Container: Fully wired container with all dependencies
//   - error: Any error encountered during dependency creation
func NewContainer(cfg *config.Config) (*Container, error) {
	if cfg == nil {
		return nil, fmt.Errorf("configuration cannot be nil")
	}

	// Create logger first as it's needed by other components
	logger := logging.NewLogrusAdapter(cfg.Log.Level, cfg.Log.Format)

	// Create category store
	categoryStore := store.NewCategoryStore(
		cfg.Categories.File,
		cfg.Categories.CreditorsFile,
		cfg.Categories.DebtorsFile,
	)
	// Apply the backup settings: without this the store silently ignores the
	// backup.* configuration and always uses its built-in defaults.
	categoryStore.SetBackupConfig(
		cfg.Backup.Enabled,
		cfg.Backup.Directory,
		cfg.Backup.TimestampFormat,
		cfg.Backup.Retention,
	)

	// Create AI clients based on provider selection
	var chatClient categorizer.AIClient
	var embeddingClient categorizer.AIClient

	if cfg.AI.Enabled && cfg.AI.APIKey != "" {
		switch cfg.AI.Provider {
		case "openrouter":
			chatClient = categorizer.NewOpenRouterClient(
				logger,
				cfg.AI.RequestsPerMinute,
				cfg.AI.Model,
				cfg.AI.TimeoutSeconds,
				cfg.AI.APIKey,
				cfg.AI.BaseURL,
			)
			logger.WithFields(
				logging.Field{Key: "provider", Value: "openrouter"},
				logging.Field{Key: "model", Value: cfg.AI.Model},
			).Info("AI provider: openrouter")

			// Embedding client: use Gemini if GEMINI_API_KEY is available
			geminiKey := os.Getenv("GEMINI_API_KEY")
			if geminiKey != "" {
				embeddingClient = categorizer.NewGeminiClient(logger, cfg.AI.RequestsPerMinute, "gemini-embedding-001", cfg.AI.TimeoutSeconds, geminiKey, "")
				logger.Info("Semantic tier: active (Gemini embeddings)")
			} else {
				logger.Info("Semantic tier: skipped (no embedding provider available)")
			}

		default: // "gemini" or unrecognized falls back to Gemini
			chatClient = categorizer.NewGeminiClient(logger, cfg.AI.RequestsPerMinute, cfg.AI.Model, cfg.AI.TimeoutSeconds, cfg.AI.APIKey, cfg.AI.BaseURL)
			embeddingClient = chatClient
			logger.WithFields(
				logging.Field{Key: "provider", Value: "gemini"},
				logging.Field{Key: "model", Value: cfg.AI.Model},
			).Info("AI provider: gemini")
			logger.Info("Semantic tier: active (Gemini embeddings)")
		}
	} else {
		logger.Info("AI categorization disabled")
	}

	// Create categorizer with chat client
	semanticThreshold := cfg.Categorization.SemanticThreshold
	if semanticThreshold <= 0 {
		semanticThreshold = 0.70
	}
	// chatClient and embeddingClient are passed separately: with the openrouter
	// provider they are different services, and giving the semantic tier a
	// client that cannot embed leaves it silently empty.
	cat := categorizer.NewCategorizer(chatClient, embeddingClient, categoryStore, logger, cfg.Categorization.AutoLearn, float32(semanticThreshold))

	// Wire staging store when AI is enabled but auto-learn is off
	if cfg.AI.Enabled && !cfg.Categorization.AutoLearn && cfg.Staging.Enabled {
		stagingStore := store.NewStagingStore(cfg.Staging.CreditorsFile, cfg.Staging.DebtorsFile)
		cat.SetStagingStore(stagingStore)
		logger.Info("AI staging enabled: suggestions will be saved to staging files for review")
	}

	// Create parsers with dependency injection
	parsers := make(map[ParserType]parser.FullParser)

	// CAMT parser
	camtParser := camtparser.NewAdapter(logger)
	camtParser.SetCategorizer(cat)
	parsers[CAMT] = camtParser

	// PDF parser - needs special handling for extractor
	pdfParser := pdfparser.NewAdapter(logger, nil) // nil for real extractor
	pdfParser.SetCategorizer(cat)
	parsers[PDF] = pdfParser

	// Revolut parser
	revolutParser := revolutparser.NewAdapter(logger)
	revolutParser.SetCategorizer(cat)
	parsers[Revolut] = revolutParser

	// Revolut Investment parser
	revolutInvestmentParser := revolutinvestmentparser.NewAdapter(logger)
	revolutInvestmentParser.SetCategorizer(cat)
	parsers[RevolutInvestment] = revolutInvestmentParser

	// Revolut Crypto parser
	revolutCryptoParser := revolutcryptoparser.NewAdapter(logger)
	revolutCryptoParser.SetCategorizer(cat)
	parsers[RevolutCrypto] = revolutCryptoParser

	// Selma parser
	selmaParser := selmaparser.NewAdapter(logger)
	selmaParser.SetCategorizer(cat)
	if dbPath := cfg.Parsers.Selma.ICComptaDB; dbPath != "" {
		names, err := icompta.SecurityNames(context.Background(), dbPath)
		if err != nil {
			logger.WithError(err).Warn("Cannot read iCompta securities; Selma rows keep the bare ISIN")
		} else {
			selmaParser.SetSecurityNames(names)
		}
	}
	parsers[Selma] = selmaParser

	// Debit parser
	debitParser := debitparser.NewAdapter(logger)
	debitParser.SetCategorizer(cat)
	parsers[Debit] = debitParser

	// Viseca parser
	visecaParser := visecaparser.NewAdapter(logger)
	visecaParser.SetCategorizer(cat)
	visecaParser.SetKeepPayments(cfg.Parsers.Viseca.KeepPayments)
	parsers[Viseca] = visecaParser

	// XLSX parsers
	creditAgricoleParser := creditagricoleparser.NewAdapter(logger)
	creditAgricoleParser.SetCategorizer(cat)
	parsers[CreditAgricole] = creditAgricoleParser

	lendosphereParser := lendosphereparser.NewAdapter(logger)
	lendosphereParser.SetCategorizer(cat)
	parsers[Lendosphere] = lendosphereParser

	logger.Info("Container initialized successfully",
		logging.Field{Key: "parsers_count", Value: len(parsers)},
		logging.Field{Key: "ai_enabled", Value: cfg.AI.Enabled})

	return &Container{
		logger:      logger,
		config:      cfg,
		store:       categoryStore,
		aiClient:    chatClient,
		categorizer: cat,
		parsers:     parsers,
	}, nil
}

// GetParser returns a parser for the given type.
// This method provides type-safe access to parser instances.
//
// Parameters:
//   - pt: The type of parser to retrieve
//
// Returns:
//   - parser.FullParser: The requested parser instance
//   - error: Error if parser type is unknown
func (c *Container) GetParser(pt ParserType) (parser.FullParser, error) {
	p, ok := c.parsers[pt]
	if !ok {
		return nil, fmt.Errorf("unknown parser type: %s", pt)
	}
	return p, nil
}

// GetLogger returns the container's logger instance.
// This is a convenience method for accessing the logger.
func (c *Container) GetLogger() logging.Logger {
	return c.logger
}

// GetCategorizer returns the container's categorizer instance.
// This is a convenience method for accessing the categorizer.
func (c *Container) GetCategorizer() *categorizer.Categorizer {
	return c.categorizer
}

// GetFormatterRegistry returns the formatter registry for output format selection.
// The registry is lazily initialized on first access with built-in formatters
// ("standard" and "icompta") pre-registered.
//
// Returns:
// - *formatter.FormatterRegistry: registry containing available output formatters
func (c *Container) GetFormatterRegistry() *formatter.FormatterRegistry {
	if c.formatterRegistry == nil {
		c.formatterRegistry = formatter.NewFormatterRegistry()
	}
	return c.formatterRegistry
}

// GetConfig returns the application configuration.
// Close releases background work held by the container. Call it when a command
// has finished; it is safe to call more than once.
func (c *Container) Close() {
	if c.categorizer != nil {
		c.categorizer.Shutdown()
	}
}

// GetConfig returns the configuration.
func (c *Container) GetConfig() *config.Config {
	return c.config
}
