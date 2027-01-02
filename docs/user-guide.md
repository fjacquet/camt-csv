# CAMT-CSV User Guide

## Table of Contents

1. [Introduction](#introduction)
2. [Installation](#installation)
3. [Configuration](#configuration)
4. [Basic Usage](#basic-usage)
5. [Advanced Features](#advanced-features)
6. [File Format Support](#file-format-support)
7. [Transaction Categorization](#transaction-categorization)
8. [Troubleshooting](#troubleshooting)
9. [Examples](#examples)

## Introduction

CAMT-CSV is a powerful command-line tool that converts various financial statement formats into standardized CSV files with intelligent transaction categorization. It supports multiple input formats and uses a hybrid approach combining local rules with AI-powered categorization.

### Key Features

- **Multi-format Support**: CAMT.053 XML, PDF bank statements, Revolut CSV (English and French locales), Revolut Crypto CSV, Revolut Investment CSV, Selma investment CSV, Viseca CSV, Crédit Agricole XLSX, Lendosphere XLSX, and generic debit CSV
- **Smart Categorization**: Five-tier strategy pattern using direct mapping, name families, keyword matching, semantic search, and AI fallback with auto-learning
- **Dependency Injection Architecture**: Clean architecture with explicit dependencies, eliminating global state
- **Hierarchical Configuration**: Viper-based configuration system with config files, environment variables, and CLI flags
- **Format Auto-Detection**: A single `convert` command offers each file to every parser in turn and uses the first that recognizes it; `--from <format>` pins one explicitly
- **Directory Conversion**: Point `convert` at a directory to merge every file's transactions into one date-sorted CSV, with `--recursive` to descend into subdirectories
- **Investment Support**: Dedicated parser for Revolut investment transactions with specialized categorization
- **Extensible Architecture**: Standardized parser interfaces with BaseParser foundation and segregated interfaces
- **Nothing Guessed**: A row that cannot be read is named by its line and reason, and the command ends with status 1
- **Framework-Agnostic Logging**: Structured logging abstraction with dependency injection and configurable backends
- **Performance Optimized**: String operations optimization, lazy initialization, and pre-allocation for efficient processing

## Installation

### Homebrew (macOS / Linux) — Recommended

```bash
brew tap fjacquet/homebrew-tap
brew install camt-csv
```

### Docker

Multi-arch images (amd64/arm64) are available on GitHub Container Registry:

```bash
docker pull ghcr.io/fjacquet/camt-csv:latest

# Run directly
docker run --rm -v $(pwd):/data ghcr.io/fjacquet/camt-csv:latest convert -i /data/statement.xml -o /data/output.csv
```

### Binary Download

Download pre-built binaries from [GitHub Releases](https://github.com/fjacquet/camt-csv/releases/latest) for linux/darwin/windows (amd64/arm64).

### Building from Source

Prerequisites:
- **Go, at least the version of the `go` line in `go.mod`**: [Download Go](https://golang.org/dl/)

```bash
git clone https://github.com/fjacquet/camt-csv.git
cd camt-csv
make build
```

### Verify Installation

```bash
camt-csv --version
camt-csv --help
```

## Configuration

CAMT-CSV uses a hierarchical configuration system, allowing you to manage settings flexibly. Settings are applied in the following order of precedence (highest to lowest):

1.  **CLI Flags**: Options passed directly on the command line (e.g., `--log-level debug`).
2.  **Environment Variables**: Variables prefixed with `CAMT_` (e.g., `CAMT_LOG_LEVEL=debug`).
3.  **Configuration File**: A `config.yaml` file located in `~/.camt-csv/` or `.camt-csv/`.

### Setting Up Configuration

Create and edit the configuration file for persistent settings:

```bash
mkdir -p ~/.camt-csv
nano ~/.camt-csv/config.yaml  # or your preferred editor
```

### Global Configuration Options

All commands support these global flags and configuration options:

#### Core Options

| YAML Key | Environment Variable | CLI Flag | Default | Description |
|----------|---------------------|----------|---------|-------------|
| - | - | `--config` | `$HOME/.camt-csv/config.yaml` | Config file path |
| - | - | `-i, --input` | - | Input file or directory |
| - | - | `-o, --output` | - | Output file or directory |
| - | - | `-v, --validate` | `false` | Validate format before conversion |

#### Logging

| YAML Key | Environment Variable | CLI Flag | Default | Description |
|----------|---------------------|----------|---------|-------------|
| `log.level` | `CAMT_LOG_LEVEL` | `--log-level` | `info` | Log level (debug, info, warn, error) |
| `log.format` | `CAMT_LOG_FORMAT` | `--log-format` | `text` | Log format (text, json) |

#### CSV Output

| YAML Key | Environment Variable | CLI Flag | Default | Description |
|----------|---------------------|----------|---------|-------------|
| `csv.delimiter` | `CAMT_CSV_DELIMITER` | `--csv-delimiter` | `,` | CSV delimiter character |
| `csv.date_format` | `CAMT_CSV_DATE_FORMAT` | - | `DD.MM.YYYY` | Date format for CSV output |
| `csv.include_headers` | `CAMT_CSV_INCLUDE_HEADERS` | - | `true` | Include CSV header row |
| `csv.quote_all` | `CAMT_CSV_QUOTE_ALL` | - | `false` | Quote all CSV fields |

#### AI Categorization

| YAML Key | Environment Variable | CLI Flag | Default | Description |
|----------|---------------------|----------|---------|-------------|
| `ai.enabled` | `CAMT_AI_ENABLED` | `--ai-enabled` | `false` | Enable AI categorization |
| `ai.provider` | `CAMT_AI_PROVIDER` | - | `gemini` | `gemini` or `openrouter` |
| `ai.api_key` | `CAMT_AI_API_KEY`, else the provider's `GEMINI_API_KEY` or `OPENROUTER_API_KEY` | - | - | API key of the provider; the key of one provider is never sent to the other |
| `ai.model` | `CAMT_AI_MODEL` | - | `gemini-2.0-flash` | AI model to use |
| `ai.requests_per_minute` | `CAMT_AI_REQUESTS_PER_MINUTE` | - | `10` | API rate limit |
| `ai.timeout_seconds` | `CAMT_AI_TIMEOUT_SECONDS` | - | `30` | API request timeout |
| `ai.fallback_category` | `CAMT_AI_FALLBACK_CATEGORY` | - | `Uncategorized` | Category when AI fails |

#### Categorization

| YAML Key | Environment Variable | CLI Flag | Default | Description |
|----------|---------------------|----------|---------|-------------|
| `categorization.auto_learn` | `CAMT_CATEGORIZATION_AUTO_LEARN` | `--auto-learn` | `false` | Auto-save AI categorizations to YAML |
| `categorization.confidence_threshold` | `CAMT_CATEGORIZATION_CONFIDENCE_THRESHOLD` | - | `0.8` | Minimum confidence threshold |
| `categorization.case_sensitive` | `CAMT_CATEGORIZATION_CASE_SENSITIVE` | - | `false` | Case-sensitive matching |

**Auto-Learn Behavior**:
- **`--auto-learn` enabled**: AI categorizations are saved directly to `creditors.yaml`/`debtors.yaml`. Backups are created automatically before each write.
- **`--auto-learn` disabled** (default): AI categorizations are saved to staging files (`staging_creditors.yaml`/`staging_debtors.yaml`) for manual review. You can copy approved entries to the main files.

#### Staging

| YAML Key | Environment Variable | CLI Flag | Default | Description |
|----------|---------------------|----------|---------|-------------|
| `staging.enabled` | `CAMT_STAGING_ENABLED` | - | `true` | Save AI suggestions to staging files when auto-learn is off |
| `staging.creditors_file` | `CAMT_STAGING_CREDITORS_FILE` | - | `staging_creditors.yaml` | Staging file for creditor suggestions |
| `staging.debtors_file` | `CAMT_STAGING_DEBTORS_FILE` | - | `staging_debtors.yaml` | Staging file for debtor suggestions |

#### Data and Backup

| YAML Key | Environment Variable | CLI Flag | Default | Description |
|----------|---------------------|----------|---------|-------------|
| `data.directory` | `CAMT_DATA_DIRECTORY` | - | - | Custom data directory |
| `data.backup_enabled` | `CAMT_DATA_BACKUP_ENABLED` | - | `true` | Enable backups |
| `backup.enabled` | `CAMT_BACKUP_ENABLED` | - | `true` | Enable backup system |
| `backup.directory` | `CAMT_BACKUP_DIRECTORY` | - | - | Backup directory |
| `categories.file` | `CAMT_CATEGORIES_FILE` | - | `categories.yaml` | Categories file |
| `categories.creditors_file` | `CAMT_CATEGORIES_CREDITORS_FILE` | - | `creditors.yaml` | Creditors mapping file |
| `categories.debtors_file` | `CAMT_CATEGORIES_DEBTORS_FILE` | - | `debtors.yaml` | Debtors mapping file |

#### Parser-Specific Settings

| YAML Key | Environment Variable | CLI Flag | Default | Description |
|----------|---------------------|----------|---------|-------------|
| `parsers.camt.strict_validation` | `CAMT_PARSERS_CAMT_STRICT_VALIDATION` | - | `true` | Strict CAMT validation |
| `parsers.revolut.date_format_detection` | `CAMT_PARSERS_REVOLUT_DATE_FORMAT_DETECTION` | - | `true` | Auto-detect date format |

### Command-Specific Flags

#### `convert` Command

| CLI Flag | Default | Description |
|----------|---------|-------------|
| `-f, --format` | `icompta` | Output format: `icompta` (semicolon-delimited), `standard` (29-col, comma), or `jumpsoft` (7-col, comma) |
| `--from` | - | Pin the input format instead of auto-detecting it: `camt`, `pdf`, `revolut`, `revolut-crypto`, `revolut-investment`, `selma`, `viseca`, `credit-agricole`, `lendosphere`, `debit`. On a directory this pins every file; files it cannot read fail individually |
| `--recursive` | `false` | When the input is a directory, also process files in its subdirectories |
| `--keep-payments` | `false` | Import the monthly Viseca card settlement rows (dropped by default because the bank statement carries the same payments) |
| `--date-format` | `DD.MM.YYYY` | Deprecated, has no effect — output dates are always `DD.MM.YYYY` |

#### Categorize Command

| CLI Flag | Default | Description |
|----------|---------|-------------|
| `-p, --party` | - | Party name (required) |
| `-d, --debtor` | `false` | Whether party is debtor |
| `-a, --amount` | - | Transaction amount |
| `-t, --date` | - | Transaction date |
| `-n, --info` | - | Additional info |

### Example Configuration

Complete example of `~/.camt-csv/config.yaml`:

```yaml
# Logging configuration
log:
  level: "info"
  format: "text"

# CSV output settings
csv:
  delimiter: ";"
  date_format: "DD.MM.YYYY"
  include_headers: true
  quote_all: false

# AI categorization
ai:
  enabled: true
  model: "gemini-2.0-flash"
  requests_per_minute: 10
  timeout_seconds: 30
  fallback_category: "Uncategorized"

# Categorization behavior
categorization:
  auto_learn: false
  confidence_threshold: 0.8
  case_sensitive: false

# Data management
data:
  backup_enabled: true

# Category files
categories:
  file: "categories.yaml"
  creditors_file: "creditors.yaml"
  debtors_file: "debtors.yaml"

# Staging (AI suggestions when auto-learn is off)
staging:
  enabled: true
  creditors_file: "staging_creditors.yaml"
  debtors_file: "staging_debtors.yaml"

# Parser-specific settings
parsers:
  camt:
    strict_validation: true
  revolut:
    date_format_detection: true
```

To set the API key, use the environment variable:

```bash
export GEMINI_API_KEY=your_api_key_here
```

## Basic Usage

### Command Structure

CAMT-CSV has two commands:

```bash
./camt-csv convert -i [input_file_or_directory] -o [output_file]
./camt-csv categorize -p [party_name]
```

### Supported Commands

| Command | Description |
|---------|-------------|
| `convert` | Convert a statement, or a directory of statements, to CSV. The format is auto-detected per file; pass `--from <format>` to pin one |
| `categorize` | Categorize a single party name using the AI model, without converting a file |

`convert` recognizes: CAMT.053 XML, PDF bank statements (including Viseca card statements), Revolut CSV, Revolut Crypto CSV, Revolut Investment CSV, Selma CSV, Viseca CSV, Crédit Agricole XLSX, Lendosphere XLSX, and generic debit CSV.

### Quick Start Examples

1. **Convert a CAMT.053 XML file:**

   ```bash
   ./camt-csv convert -i bank_statement.xml -o transactions.csv
   ```

2. **Process a PDF bank statement:**

   ```bash
   ./camt-csv convert -i statement.pdf -o transactions.csv
   ```

3. **Convert Revolut export:**

   ```bash
   ./camt-csv convert -i revolut_export.csv -o processed.csv
   ```

4. **Process Revolut Crypto transactions:**

   ```bash
   ./camt-csv convert -i crypto_export.csv -o processed.csv
   ```

5. **Process Revolut investment transactions:**

   ```bash
   ./camt-csv convert -i investment_export.csv -o processed.csv
   ```

6. **Convert a directory of mixed-format statements, one CSV per account:**

   ```bash
   ./camt-csv convert -i statements/ -o processed.csv --recursive
   ```

## Advanced Features

### Directory (Batch) Processing

Process every file in a directory by pointing `convert` at the directory instead of a file:

```bash
./camt-csv convert -i input_directory -o output.csv
```

**Features:**

- Automatically detects each file's format
- Groups transactions by account and writes one date-sorted CSV per account, named from `-o`: `output.csv` produces `output_87654321.csv`, `output_12345678.csv`, and so on
- Reads the account from the statement itself for CAMT.053 files, so renamed exports still split correctly; for formats that carry no account (PDF, Revolut, Selma) it reads the file name (`CAMT.053_87654321_...`, or a leading account number)
- The statement wins when the two disagree — a file renamed or copied under the wrong name does not send its rows to another account
- A single CAMT document covering several accounts is split across their CSVs, not merged into one
- Files with neither source are written together to `output_unknown.csv`, and a run merging several of them says so
- Runs duplicate detection per account, so a transfer between two of your own accounts is not reported as a duplicate
- Writes one run report beside the outputs, named after `-o` (e.g. `output.csv` → `output.manifest.json`), recording per-file success/failure and naming every CSV written with its transaction count
- `--recursive` also processes files in subdirectories
- `--from <format>` pins every file to one parser instead of auto-detecting, for a directory where detection guesses wrong
- `-o` pointing at an existing directory generates a filename inside it from the input directory's name
- `-o` may not point inside the input directory — a later `--recursive` run would read its own output back as input
- Exits `0` only if every file succeeded and transactions were produced, `1` on partial success, `2` if every file failed or the run produced zero transactions

### Transaction Categorization

CAMT-CSV uses a sophisticated five-tier categorization system:

1. **Direct Mapping** (fastest): Exact matches from learned patterns
2. **Name Families**: Known names that read alike, whatever the shop number and the town
3. **Keyword Matching**: Local rules from `database/categories.yaml`
4. **Semantic Search**: Categories close in meaning, through embeddings
5. **AI Categorization** (fallback): Gemini AI for unknown transactions

#### Customizing Categories

Edit `database/categories.yaml` to add custom categories:

```yaml
categories:
  - name: "Groceries"
    keywords:
      - "supermarket"
      - "grocery"
      - "food store"
  
  - name: "Transportation"
    keywords:
      - "uber"
      - "taxi"
      - "bus"
      - "train"
```

#### AI Categorization Setup

1.  Get a Google AI API key from [Google AI Studio](https://makersuite.google.com/app/apikey)
2.  Set your API key as an environment variable:

    ```bash
    export GEMINI_API_KEY=your_api_key_here
    ```

3.  Enable AI categorization in `~/.camt-csv/config.yaml`:

    ```yaml
    ai:
      enabled: true
    ```

### Custom Output Formats

#### Change CSV Delimiter

For European Excel compatibility, set the delimiter in `~/.camt-csv/config.yaml`:

```yaml
csv:
  delimiter: ";"
```

#### Custom Data Directory

Store configuration files in a custom location by setting the `CAMT_DATA_DIRECTORY` environment variable:

```bash
export CAMT_DATA_DIRECTORY="/path/to/custom/data"
./camt-csv convert -i input.xml -o output.csv
```

## File Format Support

### CAMT.053 XML Files

**Description**: ISO 20022 standard bank statement format
**Features**:

- Complete transaction details
- Multi-currency support
- Reference numbers and codes
- Party information (payer/payee)

**Example Usage**:

```bash
./camt-csv convert -i bank_statement.xml -o transactions.csv
```

### PDF Bank Statements

**Description**: Extracts transactions from PDF bank statements
**Supported Types**:

- Viseca credit card statements: the printed « Total » proves the rows
- Reka-Pay account statements, in French: the column says which way the money went, and the balance after each row proves it. The account is logged, with its opening and closing balance (`opening_balance`, `closing_balance`) when every balance follows; otherwise no balance is said
- Statements of other banks: the reading is a guess, from the lines that begin with a date

The CSV of a PDF is written even when its rows are not proven, and the command then ends with status 1: the bank is not
known, a total or balance does not agree with the rows (the log gives both and the gap), or the document prints none.
Compare the CSV with the statement. If the reading of another bank is wrong, [open an issue](https://github.com/fjacquet/go-bankfiles/issues)
with the name of the bank and what went wrong, and never attach a real statement. A folder names these files in its
manifest (`unproven`, `guessed`, `gaps`).

A PDF that needs a password, a scan, and a file above 10 MB, 50 pages or 5,000 rows are refused.

**Example Usage**:

```bash
./camt-csv convert -i statement.pdf -o transactions.csv
```

### Viseca CSV Export

**Description**: Processes the CSV transaction export from the Viseca One portal

**Prefer this over the PDF statement when both are available**: the CSV export
carries the merchant name, the foreign-currency detail (original amount and
exchange rate), and a stable per-transaction identifier that the PDF
statements do not have. The identifier becomes the transaction's
`BookkeepingNumber`, which iCompta uses to deduplicate re-imported statements.
The PDF parser remains the route for historical statements you only have as
PDF.

**Features**:

- Merchant name and foreign-currency detail
- Stable `TransactionId` used as `BookkeepingNumber`
- Drops the monthly card settlement row by default (`--keep-payments` to keep it) — the bank statement already carries that same payment, and importing both double-counts it

**Example Usage**:

```bash
./camt-csv convert -i viseca_export.csv -o transactions.csv

# Keep the monthly settlement row (only if you are not also importing the bank statement)
./camt-csv convert -i viseca_export.csv -o transactions.csv --keep-payments
```

### Crédit Agricole XLSX

**Description**: Processes the Excel download of the French bank Crédit Agricole, which puts every account of the customer in one sheet

**Features**:

- Every transaction carries the number of its account. Give a directory as input to get one CSV per account
- The balance of each account before its first transaction is computed and logged (`opening_balance`): the file only gives the last one. An account without transactions is logged too. A balance that cannot be told is not logged: no opening one for an account with a rejected row
- A row that cannot be read, such as a credit written with a minus sign, is rejected with its line; the others are written and the command ends with status 1
- The other party is read from the label (`Virement émis`, `Prélèvement`…). A message is never taken for a name: such a transfer is from `Virement reçu`

**Example Usage**:

```bash
./camt-csv convert --format standard -i credit-agricole/ -o releves.csv
```

### Lendosphere XLSX

**Description**: Processes the export « Mes transactions » of the lending platform Lendosphere

**Features**:

- The account is worth the money available plus the capital lent. The export prints no balance, and none is computed
- Loans made and capital paid back are left out: they do not change that value, and would read as spending and income
- Interest is filed under `Revenus Financiers`, money paid in under `Transferts`
- A row of an unknown kind, or that cannot be read, is rejected with its line; the others are written and the command ends with status 1

**Example Usage**:

```bash
./camt-csv convert --format standard -i transactions.xlsx -o lendosphere.csv
```

### Revolut CSV Files

**Description**: Processes the CSV export of a Revolut account, in English or in French

**Features**:

- The fee is inside the amount
- Products are written in capitals, kinds of transaction in English
- A transfer to a pocket keeps the name of the file, such as `To CHF <pocket>`
- Rows that are not completed are left out

**Example Usage**:

```bash
./camt-csv convert -i revolut_export.csv -o processed.csv
```

### Revolut Crypto CSV Files

**Description**: Processes the export of a Revolut crypto account, in French

**Features**:

- A buy is money out and a sale money in, each with its fees in `Fees`
- A buy or a sale of no value that has a fee is written as the fee alone, money out
- The amount of a staking reward is the number of coins
- Coins put at stake or taken back are left out: they stay yours, and no money moves

### Revolut Investment CSV Files

**Description**: Processes Revolut investment transaction CSV exports

**Supported Transaction Types**:

- **BUY**, **SELL**: trades, with the number of shares
- **DIVIDEND**: dividend payments from holdings
- **CASH TOP-UP**, **CASH WITHDRAWAL**: money paid in or out
- **CUSTODY FEE**, **CUSTODY_FEE**, **ROBO MANAGEMENT FEE**: fees
- A row of another kind is rejected

**Example Usage**:

```bash
./camt-csv convert -i investment_export.csv -o processed.csv
```

### Selma Investment CSV

**Description**: Processes Selma investment platform exports, in English or in French

**Features**:

- A stamp duty goes to the fees of its trade, found by the day, the security and the number of shares. The legal rate
  (0.15 % or 0.075 % of the trade) is used only for a duty that this leaves alone. One that no trade can take is a row of
  its own, in « Impôts »
- A withholding tax is a row of its own, and the dividend is gross
- Trades, dividends, fees and cash transfers

**Example Usage**:

```bash
./camt-csv convert -i selma_transactions.csv -o processed.csv
```

### Visa Debit CSV

**Description**: Processes the Visa Debit export, separated by semicolons, with the columns `Bénéficiaire`, `Date`,
`Montant` and `Monnaie`

**Features**:

- The file must be UTF-8
- One date format for the whole file, the one that fits the most dates, day first when several fit equally
- One way to write amounts for the whole file

**Example Usage**:

```bash
./camt-csv convert -i debit_transactions.csv -o processed.csv
```

## Rows That Cannot Be Read, and Rows Left Out

This applies to every format above.

A row that cannot be read is never guessed. The log names it by its line and reason, never by its content, the CSV holds
the other rows, and the command ends with status 1. Check the exit status in your scripts. On a directory, the report
lists these rows under `rejected`. When no row of a single file can be read, no CSV is written, and an older file may
stand at the output path.

| Reason | What could not be read, or was refused |
|---|---|
| `amount` | an amount, a fee or a rate |
| `date` | a date |
| `currency` | a currency, or one that is not that of the account |
| `quantity` | a number of shares or coins |
| `kind` | a kind of transaction that is not known |
| `row` | a row of the wrong width, or with no valid security |

A file above 10 MB or 5,000 rows is refused.

Some rows are deliberately not written. The log counts them by reason:

| Format | Left out |
|---|---|
| All | rows of amount zero |
| Viseca | the monthly card settlement, unless `--keep-payments` |
| Revolut | rows that are not completed |
| Revolut Crypto | coins put at stake or taken back |
| CAMT.053 | pending entries without any date |

## Transaction Categorization

### How Categorization Works

CAMT-CSV uses a sophisticated **Strategy Pattern** with five-tier categorization:

1. **Direct Mapping Strategy** (Fastest):
   - Checks `database/creditors.yaml` and `database/debtors.yaml`
   - Exact, case-insensitive matches for known payees/payers
   - Instant recognition for recurring transactions
   - No processing overhead

2. **Family Strategy** (Local Processing):
   - Compares names without shop number, town or payment intermediary: `coop pronto 9999, sion ch` reads like `coop pronto 3521`
   - Else takes the category of at least three known names that begin alike, when 90 % of them agree
   - For an exception, add its exact name to the mapping file: it wins

3. **Keyword Strategy** (Local Processing):
   - Uses pattern matching rules from `database/categories.yaml`
   - Matches against transaction descriptions and party names
   - Configurable keyword patterns and rules
   - No API calls required, fully local processing

4. **Semantic Strategy** (Advanced Matching):
   - Advanced pattern matching using semantic analysis
   - Handles variations in transaction descriptions
   - More intelligent than simple keyword matching
   - Still local processing, no external API calls

5. **AI Strategy** (Optional Fallback):
   - Fallback to Gemini AI when local methods fail
   - Context-aware analysis of transaction details
   - With `--auto-learn`: saves results directly to main YAML files
   - Without `--auto-learn`: saves results to staging files for review
   - Rate limiting to prevent API quota exceeded
   - Lazy initialization for optimal performance

### Strategy Pattern Benefits

- **Independent Testing**: Each strategy can be tested and optimized separately
- **Easy Extension**: New categorization algorithms can be added as strategies
- **Flexible Configuration**: Strategies can be enabled/disabled or reordered
- **Performance Optimization**: Strategies execute in order of efficiency

### Managing Categories

#### View Current Categories

```bash
cat database/categories.yaml
```

#### Add New Category

Edit `database/categories.yaml`:

```yaml
categories:
  - name: "New Category"
    keywords:
      - "keyword1"
      - "keyword2"
```

#### View Learned Mappings

```bash
cat database/creditors.yaml  # For money received
cat database/debtors.yaml    # For money spent (renamed from debitors.yaml)
```

**Migration Note**: The debtor mapping file has been renamed from `debitors.yaml` to `debtors.yaml` for standard English spelling. The application maintains backward compatibility with the old filename, but it's recommended to rename your existing file.

### Categorization Best Practices

1. **Start with Keywords**: Define common patterns in `categories.yaml`
2. **Use AI Sparingly**: Enable AI for unknown transactions only
3. **Review and Clean**: Periodically review learned mappings
4. **Case Sensitivity**: All matching is case-insensitive
5. **Rate Limiting**: Respect API limits with `GEMINI_REQUESTS_PER_MINUTE`

## Troubleshooting

### Common Issues

#### 1. "the text of the PDF cannot be read reliably"

**Problem**: The PDF is a scan, or its text is damaged
**Solution**: Download the statement from the bank again, or use another export

#### 2. "Invalid file format"

**Problem**: File not recognized or validation fails
**Solutions**:

- Verify the file is actually one of the supported formats
- If auto-detection guesses wrong (or the format can't be told apart from another), pin it with `--from <format>` (e.g. `--from camt`, `--from pdf`)
- Check file isn't corrupted
- Try with a sample file first
- Look for `Row not read` in the log: it gives the line and the reason (see [Rows That Cannot Be Read](#rows-that-cannot-be-read-and-rows-left-out))

#### 3. "API quota exceeded"

**Problem**: Too many AI categorization requests
**Solutions**:

- Reduce `GEMINI_REQUESTS_PER_MINUTE`
- Add more keywords to `categories.yaml`
- Process files in smaller batches

#### 4. "Permission denied"

**Problem**: Cannot write output file
**Solutions**:

- Check output directory exists and is writable
- Verify file isn't open in another application
- Use absolute paths if relative paths fail

### Debug Mode

Enable detailed logging for troubleshooting by setting the log level as a CLI flag:

```bash
./camt-csv --log-level debug convert -i input.xml -o output.csv
```

### Understanding Error Messages

- `Row not read`, with `file`, `line` and `reason`: the other rows of the file are written
- `error parsing file: ...`: the whole file failed and nothing is written
- `no parser recognizes this file format`: pin the format with `--from`, or check the header of the file

### Logging Configuration

Configure logging output format and level:

```bash
# JSON format for structured logging
./camt-csv --log-format json --log-level info convert -i input.xml -o output.csv

# Text format for human-readable output
./camt-csv --log-format text --log-level debug convert -i input.xml -o output.csv
```

### Getting Help

1.  **Command Help**: `./camt-csv [command] --help`
2.  **General Help**: `./camt-csv --help`
3.  **Version Info**: `./camt-csv --version`

## Examples

### Example 1: Basic CAMT.053 Conversion

```bash
# Convert XML bank statement to CSV
./camt-csv convert -i samples/camt053/statement.xml -o output/transactions.csv

# View the results
head -5 output/transactions.csv
```

### Example 2: Batch Processing with Custom Delimiter

1.  **Set the delimiter in `~/.camt-csv/config.yaml`**:

    ```yaml
    csv:
      delimiter: ";"
    ```

2.  **Process all files in a directory, one CSV per account**:

    ```bash
    ./camt-csv convert -i input_files/ -o output.csv
    ```

### Example 3: AI-Powered Categorization

1.  **Configure AI categorization in `~/.camt-csv/config.yaml`**:

    ```yaml
    ai:
      enabled: true
    ```

2.  **Set your API key as an environment variable**:

    ```bash
    export GEMINI_API_KEY=your_api_key
    ```

3.  **Process with AI categorization**:

    ```bash
    ./camt-csv convert -i revolut_export.csv -o categorized.csv
    ```

### Example 4: Custom Categories

1.  **Edit categories file**:

    ```bash
    nano database/categories.yaml
    ```

2.  **Add custom category**:

    ```yaml
    categories:
      - name: "Online Shopping"
        keywords:
          - "amazon"
          - "ebay"
          - "online"
          - "e-commerce"
    ```

3.  **Process transactions**:

    ```bash
    ./camt-csv convert -i statement.xml -o categorized.csv
    ```

### Example 5: Processing Revolut Investment Transactions

```bash
# Process Revolut investment CSV with detailed transaction categorization
./camt-csv convert -i revolut_investment_export.csv -o investment_transactions.csv

# View the processed investment transactions
head -10 investment_transactions.csv
```

**Sample Input (Revolut Investment CSV)**:
```csv
Date,Ticker,Type,Quantity,Price per share,Total Amount,Currency,FX Rate
2024-01-15T10:30:00.000Z,AAPL,BUY,10,$150.00,$1500.00,USD,1.0
2024-01-20T09:15:00.000Z,AAPL,DIVIDEND,,,$25.50,USD,1.0
2024-01-25T14:45:00.000Z,,CASH TOP-UP,,,$1000.00,USD,1.0
```

### Example 6: Debugging Failed Processing

```bash
# Process with detailed logging enabled via CLI flag
./camt-csv --log-level debug --log-format text convert -i problematic.pdf -o debug.csv 2>&1 | tee debug.log

# Review debug information
less debug.log
```

---

## Next Steps

- **Explore Samples**: Check the `samples/` directory for example files
- **Customize Categories**: Edit `database/categories.yaml` for your needs
- **Set Up AI**: Configure Gemini API for intelligent categorization
- **Automate Processing**: Create scripts for regular batch processing

For technical details and development information, see the [Codebase Documentation](codebase_documentation.md).
