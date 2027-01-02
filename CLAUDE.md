# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build and Test Commands

```bash
# Using Makefile (recommended)
make build            # Build the application
make test             # Run all tests
make test-race        # Run tests with race detector
make coverage         # Generate HTML coverage report
make lint             # Run golangci-lint
make security         # Run gosec security scan
make sbom             # Generate SBOM (CycloneDX format)
make all              # Lint, test, and build
make install-tools    # Install dev tools (golangci-lint, gosec, cyclonedx-gomod)

# Direct commands (for specific cases)
go test -v -run TestFunctionName ./path/to/package  # Single test
go test -v -coverprofile=coverage.txt ./...         # Coverage profile
```

## Module

- Module: `fjacquet/camt-csv`, Go 1.27.5+
- PDF support requires `poppler-utils` (`pdftotext` CLI)

## Shared code is moving to go-bankfiles

The readers of bank files and the cleaning and filing of payees move to [go-bankfiles](https://github.com/fjacquet/go-bankfiles),
in `/Users/fjacquet/Projects/go-bankfiles`, shared with talent in `/Users/fjacquet/Projects/talent`; its design is in `docs/superpowers/specs/` there.
PDF text will come from go-pdf, in `/Users/fjacquet/Projects/go-pdf`. What has moved is no longer changed here.
The readers of CAMT.053 and of the CSV exports have moved (ADR-023): `internal/bankparser` only chooses what to write, and
a fault of reading is fixed in go-bankfiles, with a test.
The filing of payees has moved: the categorizer uses its package `payee` for families and words. The cleaning of names has
moved for the categorizer and the reader of Crédit Agricole only. The PDF reader still cleans names here until it moves.
The readers of PDF, Crédit Agricole and Lendosphere have not moved yet: a fault there is fixed here, and looked for in
talent too. iCompta, output formats, AI and batch stay here.

## Architecture Overview

This is a Go CLI tool that converts financial statement formats (CAMT.053 XML, PDF, Revolut, Selma, Viseca and Visa Debit CSV, Crédit Agricole and Lendosphere XLSX) into standardized CSV with AI-powered categorization.

### CAMT File Format (ISO 20022)

go-bankfiles reads **CAMT.053** (Bank to Customer Statement) files:

- Standard: ISO 20022, versions 001.02 to 001.08, matched by local names
- Structure defined in: `statement/camt.go` of go-bankfiles

**Supported CAMT Types:**

```mermaid
graph TD
    A["<b>CAMT Types</b>"]
    B["<b>CAMT.052</b><br/>Bank to Customer Account Report<br/>❌ No"]
    C["<b>CAMT.053</b><br/>Bank to Customer Statement<br/>✓ Yes v001.02 to 001.08"]
    D["<b>CAMT.054</b><br/>Bank to Customer Debit/Credit Notification<br/>❌ No"]
    A --> B
    A --> C
    A --> D
```

**Known Limitations:**

- Swiss bank-specific extensions may not be fully supported
- A file with a document type declaration, above 10 MB or 5,000 entries is refused

### Key Design Patterns

**Segregated Parser Interfaces** (`internal/parser/parser.go`):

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

Directory processing is **not** a parser concern: `batch.BatchProcessor` (`internal/batch/processor.go`) composes a `FullParser` with an `OutputFormatter`, groups every file's transactions by account, and writes one date-sorted CSV per account plus a single run report (`batch.AccountOutputPathFor` names the CSVs, e.g. `releves.csv` → `releves_54293249.csv`; `batch.ManifestPathFor` names the report, `releves.manifest.json`). Accounts come from the statement itself where the format carries one — CAMT.053's `<Stmt><Acct>`, landing on `Transaction.IBAN` — from Revolut's Product and Currency columns (`Transaction.AccountKey`: `revolut-chf`, `revolut-eur`, `revolut-chf-savings`), and from the file name (`common.AccountKeyFromFilename`) only for formats that carry neither (PDF, Selma). Content wins over the name: a renamed or hand-edited file must not send rows to the wrong account. Both normalize to the same key, the trailing digit run (`CH1700767000K54293249` → `54293249`, `common.AccountKeyFromIBAN`), so one account never splits across two CSVs because of how a file was named. Attribution is per transaction, so one document covering several statements splits correctly. Rows with neither source go to `releves_unknown.csv`, and a merge of several such files is warned about. `cmd/convert.convertDirectory` is the single CLI entry point to it.

New parsers are registered inline in `internal/container/container.go` (`NewContainer`), which constructs each adapter, wires it with `SetCategorizer`, and adds it to the `parsers` map. CLI commands must get parsers from the DI Container (`root.GetContainer().GetParser()`) so categorizers are wired.

**Format Detection** (`internal/container/detect.go`): `Container.DetectParser(path)` asks each parser's `ValidateFormat` in turn and returns the first that accepts the file; it backs the `convert` command. Adding a parser means adding it to `detectionOrder` — and its `ValidateFormat` must be specific enough to reject other formats, or detection breaks for everyone. `TestDetectParser_ValidatorsDoNotOverlap` enforces this by running every sample past every validator. `detectionOrder` also defines the set of valid `--from` values (`cmd/common.ParserTypeNames`), so a parser missing from it is unreachable by any route, not just auto-detection.

**Five-Tier Categorization** (`internal/categorizer/`):

1. Direct mapping - exact match from `database/creditors.yaml` / `database/debitors.yaml`
2. Name families - the category of the known names that read alike without shop number and town, or that begin alike (`family.go`, ADR-022); the rules come from `github.com/fjacquet/go-bankfiles/payee`
3. Keyword matching - rules from `database/categories.yaml`, as whole words (`payee.WordsOf`): accents and signs do not count, the town is left out
4. Semantic search - vector embedding similarity via Gemini embeddings (`semantic_strategy.go`)
5. AI fallback - Gemini API via `AIClient` interface (testable abstraction)

When `--auto-learn` is enabled, AI results save directly to YAML files. When disabled (default), suggestions go to staging files (`database/staging_creditors.yaml`, `database/staging_debtors.yaml`) for manual review.

**Output Formatter Registry** (`internal/formatter/formatter.go`):
- **"standard"** - 29-column, comma-delimited (backward-compatible)
- **"icompta"** - 20-column, semicolon-delimited, dd.MM.yyyy dates (**default**, `output.format` in `viper.go`)
- **"jumpsoft"** - 7-column Jumpsoft Money CSV

CLI usage: `camt-csv convert -i <input> -o <output> --format standard|icompta|jumpsoft`. A directory input produces one date-sorted CSV per account (`-o releves.csv` → `releves_54293249.csv`, `releves_unknown.csv`) — never the unsuffixed name, and never one CSV per input file. The `--date-format` flag is deprecated and has no effect — output dates are always `DD.MM.YYYY` (`models.DateFormatCSV`). Directory input takes `--recursive` to descend into subdirectories. New formatters: implement `OutputFormatter` interface, register via `registry.Register("name", formatter)`.

**iCompta output contract**: iCompta resolves CSV columns **by name** (`CSV_hasHeader=1` on every plugin), and a mapping naming a column the formatter doesn't emit resolves to nothing **with no error**. Appending columns is safe; renaming/removing silently breaks imports. `TestIComptaHeaderCoversPluginMappings` guards this — keep it passing. Plugin config is the `ICImportPlugin` table in `~/Desktop/ic25.cdb`; regenerate `.planning/reference/icompta-import-plugins.txt` from it rather than trusting the checked-in copy, and quit iCompta before any write. Investment columns emit blank, never `0` — iCompta reads a literal `0` as real data. See `docs/icompta-plugin-setup.md`.

**Command Lifecycle** (Cobra hooks in `cmd/root/root.go`):
1. `PersistentPreRun` - Loads config, creates DI container
2. Command `RunE` - Gets parser via `root.GetContainer().GetParser(type)`
3. `PersistentPostRun` - Saves learned creditor/debtor mappings to YAML

### Directory Structure

- `cmd/` - Cobra CLI commands (`convert` — detects the format, or pin one with `--from`; `categorize`)
- `internal/` - Core application logic:
  - `bankparser/` - The formats read by go-bankfiles: one `Adapter`, one `Converter` per format
  - `pdfparser/`, `creditagricoleparser/`, `lendosphereparser/` - Readers that have not moved yet
  - `categorizer/` - Transaction categorization with AI integration
  - `models/` - Core data structures (`Transaction`, `Category`)
  - `config/` - Viper-based hierarchical configuration
  - `store/` - YAML category database management
  - `common/` - Shared CSV utilities
  - `icompta/` - Recategorize an iCompta database (`ic25.cdb`): read-only `store`, pure `policy`/`report`, `preview` loop, `apply` with backup. Command: `cmd/recategorize`. Real-category splits run only local tiers (`Categorizer.CategorizeLocal`) and only a direct mapping may override them; family/keyword/semantic/AI only fill empty or "unknown" ones. Tests build fixture databases, never the real file. See `docs/icompta-recategorize.md`. `link-transfers` (`cmd/linktransfers`) reuses the same store/backup/apply rails to link both sides of own-account transfers: scope is `--folder` only, pairs are matched by `MatchTransfers` (pure), and apply writes only `linkedSplit` and modification dates. See `docs/icompta-link-transfers.md`.
- `database/` - YAML configuration files for categorization rules

### Configuration Hierarchy

Configuration loads in order (later overrides earlier):

1. Config file: `~/.camt-csv/camt-csv.yaml` or `.camt-csv/config.yaml`
2. Environment variables (see mapping below)
3. CLI flags: `--log-level`, `--ai-enabled`, etc.

**Environment Variable Mapping:**

```mermaid
graph LR
    A["<b>Config Key</b>"]
    B["log.level<br/>→ CAMT_LOG_LEVEL<br/>→ --log-level"]
    C["ai.enabled<br/>→ CAMT_AI_ENABLED<br/>→ --ai-enabled"]
    D["ai.model<br/>→ CAMT_AI_MODEL"]
    E["ai.api_key<br/>→ GEMINI_API_KEY"]
    A --> B
    A --> C
    A --> D
    A --> E
```

Note: The `.env` file is auto-loaded from the current directory.

### Testing Conventions

- Use `t.TempDir()` for file system tests
- Set `TEST_MODE=true` to disable real AI API calls
- Use `SetTestCategoryStore()` to inject mock stores in categorizer tests
- Each converter and parser has `_test.go` tests, on made-up data

### Adding a New Parser

1. Add the reader to go-bankfiles (its `docs/architecture.md`, « Adding a format ») and update the dependency
2. Write a `Converter` in `internal/bankparser/`
3. Register `bankparser.New(logger, "<name>", <Converter>)` in `internal/container/container.go`
4. Add the parser type to `detectionOrder` in `internal/container/detect.go` — this is what makes it reachable, both by auto-detection and as a `--from` value; there is no per-format CLI command to add or wire
5. Add a made-up file to `internal/integration/testdata`

See `docs/developer-guide.md`.

## Coding Principles

> **Detailed patterns and examples**: See `.claude/skills/golang-expert/` for comprehensive Go patterns including functional programming, interface design, testing, concurrency, error handling, and performance optimization.

### Core Principles

1. **KISS** - Prefer the simplest solution. No abstraction until needed (Rule of Three).
2. **DRY** - Single source of truth. Extract after 3 repetitions.
3. **No Global Mutable State** - Use dependency injection via `Container`.
4. **Immutability** - Private fields with getters, return new values.
5. **Pure Functions** - Same input = same output, no side effects.
6. **Interface Segregation** - Small, focused interfaces composed when needed.
7. **Decimal, never float or int** - every numeric `Transaction` field is `shopspring/decimal`.
   An `int` amount/quantity silently truncates (a 39.81 share buy became 39).

### Dependency Injection

All dependencies flow through the `Container` (`internal/container/`):

```go
container, err := container.NewContainer(cfg)
logger := container.GetLogger()
parser, _ := container.GetParser(container.CAMT)
categorizer := container.GetCategorizer()
```

## Changelog Management

**IMPORTANT**: Update `CHANGELOG.md` for every significant change.

### When to Update

Update the changelog when you:

- Add new features or commands
- Fix bugs
- Make breaking changes
- Change configuration options
- Modify public APIs or interfaces
- Add/remove dependencies
- Make security-related changes

### How to Update

1. Add entries under `## [Unreleased]` section
2. Use the appropriate category:

   - **Added** - new features
   - **Changed** - changes in existing functionality
   - **Deprecated** - soon-to-be removed features
   - **Removed** - removed features
   - **Fixed** - bug fixes
   - **Security** - vulnerability fixes

3. Write entries in imperative mood: "Add feature" not "Added feature"
4. Reference issues/PRs when relevant: "Fix parsing error (#123)"

### Release Process

When creating a release:

1. Change `## [Unreleased]` to `## [X.Y.Z] - YYYY-MM-DD`
2. Add new empty `## [Unreleased]` section above
3. Update comparison links at bottom of file
4. Follow semver: breaking=major, features=minor, fixes=patch

## AI Provider Configuration

- OpenRouter model IDs have NO `openrouter/` prefix: use `mistralai/mistral-small-2603` not `openrouter/mistralai/...`
- Default `ai.requests_per_minute: 5` is correct for personal finance batch workloads (cost control)
- `cleanCategory` handles verbose AI responses: multi-line (takes last line) and `**bold**` anywhere in string

## Categorization Architecture

- Parser-internal categories (e.g., Selma investment types) are preserved — `categorization_helper` skips external categorizer when `tx.Category` is already set and non-empty
- Selma `trade` transactions: `PartyName = Fund ISIN`, Description = `Buy/Sell <ISIN>`

## Security / Linting

- Never use `math/rand` — Semgrep blocks it (CWE-338); use `time.Now().UnixNano()` for non-security jitter

## Testing Gotchas

- Config error message strings in tests go stale after refactors — use `assert.Contains` with short substrings
- `TransactionBuilder` mints a random UUID into `Number` (`builder.go:24`) — it changes every run, so never assert on it or use it as an external ID; `BookkeepingNumber` is the stable one
- To localize a field-loss bug, convert the same file with `--format standard` (the lossless debug dump) and compare — it separates parser bugs from formatter bugs in one step
- `IBAN` is the account the row belongs to (the reader's own), set by the CAMT parser from `<Stmt><Acct>` and used to group a batch by account; `PartyIBAN` is the counterparty's. No other parser populates it yet.
- Never populated by any parser: `AmountExclTax`, `TaxRate`, `EntryReference`, `BankTxCode`
