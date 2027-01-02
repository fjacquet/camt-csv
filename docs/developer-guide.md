# Developer Guide

## Table of Contents

1. [Getting Started](#getting-started)
2. [Development Environment](#development-environment)
3. [Architecture Overview](#architecture-overview)
4. [Adding New Parsers](#adding-new-parsers)
5. [Adding Categorization Strategies](#adding-categorization-strategies)
6. [Testing Guidelines](#testing-guidelines)
7. [Code Quality Standards](#code-quality-standards)
8. [Debugging and Troubleshooting](#debugging-and-troubleshooting)
9. [Performance Considerations](#performance-considerations)
10. [Contributing Guidelines](#contributing-guidelines)

## Getting Started

### Prerequisites

- **Go, at least the version of the `go` line in `go.mod`**: [Download Go](https://golang.org/dl/)
- **Git**: For version control
- **pdftotext**: For PDF processing (`brew install poppler` on macOS)
- **golangci-lint**: For code quality checks
- **IDE/Editor**: VS Code, GoLand, or similar with Go support

### Initial Setup

```bash
# Clone the repository
git clone https://github.com/fjacquet/camt-csv.git
cd camt-csv

# Install dependencies
go mod download
go mod tidy

# Build the application
go build -o camt-csv

# Run tests to verify setup
go test ./...

# Install development tools
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
```

### Project Structure

```
camt-csv/
├── cmd/                    # CLI command implementations
│   ├── root/              # Root cobra command
│   ├── convert/           # convert — detects the format, or pins one with --from
│   ├── categorize/        # categorize — categorizes a single party name
├── internal/              # Private application code
│   ├── models/            # Core data structures
│   ├── parser/            # Parser interfaces and base
│   ├── categorizer/       # Transaction categorization
│   ├── logging/           # Logging abstraction
│   ├── container/         # Dependency injection
│   ├── bankparser/        # Formats read by go-bankfiles
│   └── ...                # PDF and XLSX parsers, formatters, batch
├── database/              # Configuration YAML files
├── docs/                  # Documentation
├── samples/               # Sample input files
└── main.go               # Application entry point
```

## Development Environment

### IDE Configuration

**VS Code Settings (`.vscode/settings.json`):**
```json
{
    "go.lintTool": "golangci-lint",
    "go.lintOnSave": "package",
    "go.testFlags": ["-v"],
    "go.testTimeout": "30s",
    "editor.formatOnSave": true,
    "go.formatTool": "goimports"
}
```

**Recommended Extensions:**
- Go (Google)
- Go Test Explorer
- YAML (Red Hat)
- Markdown All in One

### Development Commands

```bash
# Format code
go fmt ./...
goimports -w .

# Run linters
golangci-lint run

# Run tests with coverage
go test -cover ./...
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out

# Build with debug info
go build -gcflags="all=-N -l" -o camt-csv-debug

# Run specific tests
go test -run TestCAMTEntry ./internal/bankparser/
go test -v ./internal/categorizer/ -run TestCategorizer

# Benchmark tests
go test -bench=. ./internal/categorizer/
```

## Architecture Overview

### Dependency Injection Pattern

The application uses dependency injection to eliminate global state and improve testability:

```go
// Container manages all dependencies
type Container struct {
    Logger      logging.Logger
    Config      *config.Config
    Store       *store.CategoryStore
    Categorizer *categorizer.Categorizer
    Parsers     map[parser.ParserType]parser.FullParser
}

// All components receive dependencies through constructors
func NewAdapter(logger logging.Logger) *Adapter {
    return &Adapter{
        BaseParser: parser.NewBaseParser(logger),
    }
}

// Usage example with container
func main() {
    // Load configuration
    cfg, err := config.Load()
    if err != nil {
        log.Fatal(err)
    }
    
    // Create container with all dependencies
    container, err := container.NewContainer(cfg)
    if err != nil {
        log.Fatal(err)
    }
    defer container.Close()
    
    // Use dependencies from container
    parser, err := container.GetParser(container.CAMT)
    if err != nil {
        log.Fatal(err)
    }
    
    // Process files
    parsed, err := parser.Parse(ctx, inputReader)
    if err != nil {
        container.GetLogger().Error("Parse failed", logging.Field{Key: "error", Value: err})
        return
    }
    // The transactions are already categorized; parsed.Rejected holds the rows that could not be read.
}
```

### Interface Segregation

Parsers implement only the interfaces they need:

```go
// Parsed is what a file holds: its transactions, and the rows that could not be read.
type Parsed struct {
    Transactions []models.Transaction
    Rejected     []Rejection // Line and Reason, never the content of the row
}

type Parser interface {
    Parse(ctx context.Context, r io.Reader) (Parsed, error) // an error never comes with transactions
}

type Validator interface {
    ValidateFormat(filePath string) (bool, error)
}

type LoggerConfigurable interface {
    SetLogger(logger logging.Logger)
}

type CategorizerConfigurable interface {
    SetCategorizer(categorizer models.TransactionCategorizer)
}

type FullParser interface {
    Parser
    Validator
    LoggerConfigurable
    CategorizerConfigurable
}
```

### BaseParser Foundation

All parsers embed `BaseParser` for common functionality:

```go
type MyParser struct {
    parser.BaseParser  // Provides the logger and the categorizer
    // parser-specific fields
}
```

## Transaction Model and Backward Compatibility

### Core Transaction Structure

The `models.Transaction` struct is the central data structure representing financial transactions:

```go
type Transaction struct {
    // Core fields
    Date              time.Time       `csv:"Date"`
    ValueDate         time.Time       `csv:"ValueDate"`
    Amount            decimal.Decimal `csv:"Amount"`
    Currency          string          `csv:"Currency"`
    Description       string          `csv:"Description"`
    
    // Party information
    Payer             string          `csv:"-"` // Internal field
    Payee             string          `csv:"-"` // Internal field
    PartyName         string          `csv:"PartyName"`
    PartyIBAN         string          `csv:"PartyIBAN"`
    
    // Transaction direction
    CreditDebit       string          `csv:"CreditDebit"`
    DebitFlag         bool            `csv:"IsDebit"`
    
    // Additional fields...
}
```

### Party Access Methods

Use `GetCounterparty()` to get the other party in a transaction:

```go
// Returns the "other party" based on transaction direction
counterparty := tx.GetCounterparty()
// For debit: returns payee (who receives money)
// For credit: returns payer (who sent money to us)
```

For direct field access when you know the direction: `tx.Payer` and `tx.Payee`.

> **v2.0.0 Breaking Change**: `GetPayee()`, `GetPayer()`, `GetAmountAsFloat()`, `SetPayerInfo()`, `SetPayeeInfo()`, `SetAmountFromFloat()`, and `ToBuilder()` were removed. Use `GetCounterparty()`, the `Amount` field, and the `TransactionBuilder` pattern instead.

### TransactionBuilder Pattern

For creating new transactions, use the builder pattern:

```go
tx, err := models.NewTransactionBuilder().
    WithDate("2025-01-15").
    WithAmountFromFloat(100.50, "CHF").
    WithDescription("Payment to supplier").
    WithPayer("John Doe", "CH1234567890").
    WithPayee("Acme Corp", "CH0987654321").
    WithCategory("Business Expenses").
    AsDebit().
    Build()

if err != nil {
    return fmt.Errorf("failed to build transaction: %w", err)
}
```

### Migration Guidelines

**Legacy Code (Still Works):**
```go
// These methods continue to work with enhanced logic
payee := tx.GetPayee()
payer := tx.GetPayer()
amount := tx.GetAmountAsFloat() // Deprecated but functional
```

**Modern Code (Recommended):**
```go
// Direct field access for clarity
payee := tx.Payee
payer := tx.Payer
amount := tx.Amount // Precise decimal arithmetic

// Or use counterparty for "other party" logic
counterparty := tx.GetCounterparty()

// Use builder for new transactions
tx, err := models.NewTransactionBuilder().
    // ... builder methods
    Build()
```

### Conversion Between Formats

The Transaction model supports conversion to/from the new decomposed structure:

```go
// Convert to new format
core := tx.ToTransactionCore()
withParties := tx.ToTransactionWithParties()
categorized := tx.ToCategorizedTransaction()

// Convert from new format
var tx models.Transaction
tx.FromCategorizedTransaction(categorized)
```

## Adding New Parsers

A bank file is read by [go-bankfiles](https://github.com/fjacquet/go-bankfiles), not here
([ADR-023](adr/ADR-023-readers-from-go-bankfiles.md)). A fault of reading is fixed there too, with a test.

### 1. Read the format in go-bankfiles

Add the reader to its package `statement`, following « Adding a format » in its `docs/architecture.md`, and release it.
Here, update the dependency:

```bash
go get github.com/fjacquet/go-bankfiles@latest
```

A CSV that a column mapping can describe needs no new reader: see `NewDebit` in `internal/bankparser/transaction.go`.

### 2. Write the converter

In `internal/bankparser`, one function turns a row into transactions. It holds only what camt-csv chooses:

```go
// Converter turns one row into transactions. leftOut says why a row is
// deliberately not written, and is "" for a row that is. An error is a fault of
// the converter, and never quotes the row.
type Converter func(statement.Statement, statement.Row) (txs []models.Transaction, leftOut string, err error)
```

The `Adapter` does the rest: order of the file, categorization, rejected rows, count of the rows left out.

### 3. Register the format

There is no per-format CLI command: the CLI has `convert` and `categorize`.

In `internal/container/container.go`, add a `ParserType` constant and the adapter, where `MyFormat` is the converter
and `"myformat"` the name the library gives the format:

```go
myFormatParser := bankparser.New(logger, "myformat", bankparser.MyFormat)
myFormatParser.SetCategorizer(cat)
parsers[MyFormat] = myFormatParser
```

In `internal/container/detect.go`, add it to `detectionOrder`. That list is both the order in which `convert` offers a
file to each `ValidateFormat` and the source of the `--from` values: a parser missing from it is unreachable.

### 4. Test it

- Unit tests of the converter in `internal/bankparser`, on made-up files.
- A made-up file in `internal/integration/testdata` and its case in `outputs_test.go`.
  `go test ./internal/integration/ -run TestOutputs -update` writes the expected CSV: read it before committing.
- `testdata/numbers.txt` holds the `BookkeepingNumber` of every fixture. iCompta keeps them, so a line there never
  changes; a new fixture adds lines by hand.

### 5. Update the documentation

`README.md`, `docs/user-guide.md` and `CHANGELOG.md`.

PDF and XLSX are still read here (`pdfparser`, `creditagricoleparser`, `lendosphereparser`) until they move to the
library. Their adapters embed `parser.BaseParser` and return `parser.Parsed`.

## Adding Categorization Strategies

### Strategy Interface

```go
type CategorizationStrategy interface {
    Categorize(ctx context.Context, tx Transaction) (Category, bool, error)
    Name() string
}
```

### Example Implementation

**File: `internal/categorizer/my_strategy.go`**
```go
package categorizer

import (
    "context"
    "strings"
    
    "github.com/fjacquet/camt-csv/internal/logging"
    "github.com/fjacquet/camt-csv/internal/models"
)

// MyStrategy implements a custom categorization strategy
type MyStrategy struct {
    logger logging.Logger
    rules  map[string]string
}

// NewMyStrategy creates a new instance of MyStrategy
func NewMyStrategy(logger logging.Logger) *MyStrategy {
    return &MyStrategy{
        logger: logger,
        rules:  make(map[string]string),
    }
}

// Name returns the strategy name for logging
func (s *MyStrategy) Name() string {
    return "MyStrategy"
}

// Categorize attempts to categorize a transaction using custom logic
func (s *MyStrategy) Categorize(ctx context.Context, tx models.Transaction) (models.Category, bool, error) {
    // Implement categorization logic
    description := strings.ToLower(tx.Description)
    
    for pattern, category := range s.rules {
        if strings.Contains(description, pattern) {
            s.logger.Debug("Transaction categorized",
                logging.Field{Key: "strategy", Value: s.Name()},
                logging.Field{Key: "pattern", Value: pattern},
                logging.Field{Key: "category", Value: category})
            
            return models.Category{Name: category}, true, nil
        }
    }
    
    return models.Category{}, false, nil
}
```

### Register Strategy

**File: `internal/categorizer/categorizer.go`**
```go
func NewCategorizer(store *store.CategoryStore, aiClient AIClient, logger logging.Logger) *Categorizer {
    c := &Categorizer{
        store:  store,
        logger: logger,
    }
    
    // Initialize strategies in priority order
    c.strategies = []CategorizationStrategy{
        NewDirectMappingStrategy(store, logger),
        NewKeywordStrategy(store, logger),
        NewMyStrategy(logger),  // Add your strategy
        NewAIStrategy(aiClient, logger),
    }
    
    return c
}
```

## Testing Guidelines

### Unit Testing Structure

```go
func TestMyFunction(t *testing.T) {
    tests := []struct {
        name        string
        input       InputType
        expected    ExpectedType
        expectError bool
    }{
        {
            name:        "valid case",
            input:       validInput,
            expected:    expectedOutput,
            expectError: false,
        },
        {
            name:        "error case",
            input:       invalidInput,
            expected:    ExpectedType{},
            expectError: true,
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            // Setup
            mockDeps := setupMocks()
            
            // Execute
            result, err := MyFunction(tt.input, mockDeps)
            
            // Assert
            if tt.expectError {
                assert.Error(t, err)
            } else {
                assert.NoError(t, err)
                assert.Equal(t, tt.expected, result)
            }
        })
    }
}
```

### Mock Dependencies

```go
type MockLogger struct {
    entries []LogEntry
}

type LogEntry struct {
    Level   string
    Message string
    Fields  []logging.Field
}

func (m *MockLogger) Info(msg string, fields ...logging.Field) {
    m.entries = append(m.entries, LogEntry{
        Level:   "INFO",
        Message: msg,
        Fields:  fields,
    })
}
```

### Integration Testing

`internal/integration` converts made-up files of each format and compares the CSV with `testdata/outputs`.
`TestBookkeepingNumbersNeverChange` holds the numbers iCompta knows the lines by.

### Test Coverage

```bash
# Generate coverage report
go test -coverprofile=coverage.out ./...

# View coverage in browser
go tool cover -html=coverage.out

# Check coverage percentage
go tool cover -func=coverage.out | grep total
```

## Code Quality Standards

### Linting Configuration

**File: `.golangci.yml`**
```yaml
linters-settings:
  govet:
    check-shadowing: true
  golint:
    min-confidence: 0
  gocyclo:
    min-complexity: 15
  maligned:
    suggest-new: true
  dupl:
    threshold: 100
  goconst:
    min-len: 2
    min-occurrences: 2

linters:
  enable:
    - bodyclose
    - deadcode
    - depguard
    - dogsled
    - dupl
    - errcheck
    - gochecknoinits
    - goconst
    - gocyclo
    - gofmt
    - goimports
    - golint
    - gosec
    - gosimple
    - govet
    - ineffassign
    - interfacer
    - maligned
    - misspell
    - nakedret
    - scopelint
    - staticcheck
    - structcheck
    - stylecheck
    - typecheck
    - unconvert
    - unparam
    - unused
    - varcheck
    - whitespace

run:
  timeout: 5m
```

### Code Formatting

```bash
# Format all Go files
go fmt ./...

# Organize imports
goimports -w .

# Run all linters
golangci-lint run
```

### Documentation Standards

```go
// Package mypackage provides functionality for handling MyFormat files.
//
// This package implements the parser interface for MyFormat financial data,
// supporting both parsing and validation of input files.
package mypackage

// MyFunction performs a specific operation on the input data.
//
// It takes an input parameter and returns the processed result along with
// any error that occurred during processing.
//
// Parameters:
//   - input: The data to be processed
//   - config: Configuration options for processing
//
// Returns:
//   - ProcessedData: The result of processing
//   - error: Any error that occurred during processing
//
// Example:
//
//   result, err := MyFunction(inputData, config)
//   if err != nil {
//       log.Fatal(err)
//   }
//   fmt.Printf("Result: %v\n", result)
func MyFunction(input InputData, config Config) (ProcessedData, error) {
    // Implementation
}
```

## Debugging and Troubleshooting

### Debug Logging

```go
// Enable debug logging
logger := logging.NewLogrusAdapter("debug", "text")

// Add debug information
logger.Debug("Processing entry",
    logging.Field{Key: "entry_id", Value: entry.ID},
    logging.Field{Key: "amount", Value: entry.Amount},
    logging.Field{Key: "raw_data", Value: string(rawData)})
```

### Common Issues

#### 1. Parser Not Found

**Error**: `unknown parser type: myformat`

**Solution**: Ensure the parser is added to the `parsers` map in `internal/container/container.go`.

#### 2. Dependency Injection Issues

**Error**: `nil pointer dereference`

**Solution**: Ensure all dependencies are properly injected:
```go
func NewMyParser(logger logging.Logger) *MyParser {
    if logger == nil {
        logger = logging.GetLogger() // Fallback
    }
    return &MyParser{
        BaseParser: parser.NewBaseParser(logger),
    }
}
```

#### 3. Test Failures

**Error**: Tests fail with mock dependencies

**Solution**: Ensure mocks implement all interface methods:
```go
// Verify interface compliance
var _ logging.Logger = (*MockLogger)(nil)
```

### Debugging Tools

```bash
# Run with race detection
go test -race ./...

# Profile CPU usage
go test -cpuprofile=cpu.prof -bench=.
go tool pprof cpu.prof

# Profile memory usage
go test -memprofile=mem.prof -bench=.
go tool pprof mem.prof

# Debug with delve
dlv debug
```

## Performance Considerations

### Memory Optimization

```go
// Pre-allocate slices with known capacity
transactions := make([]models.Transaction, 0, expectedCount)

// Use strings.Builder for string concatenation
var builder strings.Builder
builder.Grow(estimatedSize)
```

### CPU Optimization

```go
// Use sync.Pool for frequently allocated objects
var transactionPool = sync.Pool{
    New: func() interface{} {
        return &models.Transaction{}
    },
}

func getTransaction() *models.Transaction {
    return transactionPool.Get().(*models.Transaction)
}

func putTransaction(tx *models.Transaction) {
    // Reset transaction
    *tx = models.Transaction{}
    transactionPool.Put(tx)
}
```

### Benchmarking

```go
func BenchmarkMyFunction(b *testing.B) {
    input := setupBenchmarkInput()
    
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        _, err := MyFunction(input)
        if err != nil {
            b.Fatal(err)
        }
    }
}
```

## Contributing Guidelines

### Pull Request Process

1. **Fork and Clone**: Fork the repository and clone your fork
2. **Create Branch**: Create a feature branch from `main`
3. **Implement Changes**: Follow the coding standards and patterns
4. **Add Tests**: Ensure comprehensive test coverage
5. **Update Documentation**: Update relevant documentation
6. **Run Quality Checks**: Ensure all linters and tests pass
7. **Submit PR**: Create a pull request with clear description

### Commit Message Format

```
type(scope): description

Longer description if needed

Fixes #issue-number
```

**Types**: feat, fix, docs, style, refactor, test, chore

**Examples**:
```
feat(parser): add support for MyFormat files

Implements parser for MyFormat financial data with validation
and error handling following established patterns.

Fixes #123
```

### Code Review Checklist

- [ ] Follows established architecture patterns
- [ ] Uses dependency injection properly
- [ ] Implements proper error handling
- [ ] Includes comprehensive tests
- [ ] Updates documentation
- [ ] Passes all quality checks
- [ ] Maintains backward compatibility

## Migration from v1.x to v2.0.0

### Breaking Changes

v2.0.0 removes all deprecated APIs that were flagged for removal:

#### Removed Transaction Methods

| Removed | Replacement |
|---------|-------------|
| `GetPayee()` | `GetCounterparty()` or `tx.Payee` directly |
| `GetPayer()` | `GetCounterparty()` or `tx.Payer` directly |
| `GetAmountAsFloat()` | `Amount` field |
| `GetDebitAsFloat()` | `tx.Debit` (decimal.Decimal) |
| `GetCreditAsFloat()` | `tx.Credit` (decimal.Decimal) |
| `GetFeesAsFloat()` | `GetFeesAsDecimal()` |
| `ToBuilder()` | Create new `NewTransactionBuilder()` and copy fields |
| `SetPayerInfo()` | `TransactionBuilder.WithPayer()` |
| `SetPayeeInfo()` | `TransactionBuilder.WithPayee()` |
| `SetAmountFromFloat()` | `TransactionBuilder.WithAmountFromFloat()` |

#### Removed Functions

| Removed | Replacement |
|---------|-------------|
| `root.GetConfig()` | `root.GetContainer().GetConfig()` |
| `common.ProcessFileLegacy()` | `common.ProcessFileWithErrorFormatted()` |
| `common.SaveMappings()` | Use container-based categorizer |
| `mock.Entries()` | `mock.GetEntries()` |

#### Removed Constants

| Removed | Replacement |
|---------|-------------|
| `xmlutils.XPath*` constants | `xmlutils.DefaultCamt053XPaths()` struct |

### Configuration Migration

If migrating from environment variables to config file:

```yaml
# ~/.camt-csv/camt-csv.yaml
log:
  level: "info"      # was CAMT_LOG_LEVEL
  format: "text"     # was CAMT_LOG_FORMAT
csv:
  delimiter: ","      # was CAMT_CSV_DELIMITER
ai:
  enabled: false      # was CAMT_AI_ENABLED
  model: "gemini-2.0-flash"
categorization:
  auto_learn: false   # NEW in v1.2 — controls AI auto-learning
staging:
  enabled: true       # NEW — save AI suggestions to staging files when auto-learn is off
  creditors_file: "staging_creditors.yaml"
  debtors_file: "staging_debtors.yaml"
backup:
  enabled: true       # backups before YAML overwrites
```

Environment variables still work — config file is optional.

### Version Information

The binary embeds version info via ldflags. Variables defined in `main.go`:

- `main.version` — git tag (e.g., `v2.1.0`)
- `main.commit` — short commit hash
- `main.date` — build timestamp

Check with `./camt-csv --version`. GoReleaser injects these automatically during releases.

### Debtor File Rename

The debtor mapping file was renamed from `debitors.yaml` to `debtors.yaml` for standard English spelling. Rename your file if you have one. The application loads `debtors.yaml` by default.

This developer guide provides the foundation for contributing to the CAMT-CSV project while maintaining code quality and architectural consistency.