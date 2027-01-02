# CAMT-CSV

[![License](https://img.shields.io/github/license/fjacquet/camt-csv)](https://github.com/fjacquet/camt-csv/blob/HEAD/LICENSE)

> Convert financial statements to CSV with intelligent transaction categorization

[![Go CI](https://github.com/fjacquet/camt-csv/actions/workflows/ci.yml/badge.svg)](https://github.com/fjacquet/camt-csv/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/fjacquet/camt-csv/graph/badge.svg?token=ST9KKUV81N)](https://codecov.io/gh/fjacquet/camt-csv)
[![Go Report Card](https://goreportcard.com/badge/github.com/fjacquet/camt-csv)](https://goreportcard.com/report/github.com/fjacquet/camt-csv)
[![Go Reference](https://pkg.go.dev/badge/github.com/fjacquet/camt-csv.svg)](https://pkg.go.dev/github.com/fjacquet/camt-csv)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![GitHub release](https://img.shields.io/github/v/release/fjacquet/camt-csv)](https://github.com/fjacquet/camt-csv/releases/latest)
[![Docker Pulls](https://img.shields.io/badge/docker-ghcr.io-blue)](https://github.com/fjacquet/camt-csv/pkgs/container/camt-csv)

CAMT-CSV converts financial statement formats (CAMT.053 XML, PDF, Revolut CSV, Revolut Crypto CSV, Revolut Investment CSV, Selma CSV, Viseca CSV, Crédit Agricole XLSX, Lendosphere XLSX, generic debit CSV) into standardized CSV files with AI-powered transaction categorization.

## Installation

```bash
# Homebrew (macOS/Linux)
brew tap fjacquet/homebrew-tap
brew install camt-csv

# Docker (multi-arch: amd64/arm64)
docker pull ghcr.io/fjacquet/camt-csv:latest

# Binary — download from GitHub Releases
# https://github.com/fjacquet/camt-csv/releases/latest

# Build from source
git clone https://github.com/fjacquet/camt-csv.git
cd camt-csv
make build
# For PDF support: brew install poppler (macOS) or apt-get install poppler-utils (Ubuntu)
```

## Usage

```bash
# Convert a statement — the format is auto-detected
camt-csv convert -i statement.xml -o output.csv
camt-csv convert -i revolut_export.csv -o output.csv
camt-csv convert -i statement.pdf -o output.csv

# Viseca card CSV export (preferred over the PDF statements — see below)
camt-csv convert -i transactions.csv -o output.csv

# Pin the format when detection can't tell two formats apart, or guesses wrong
camt-csv convert -i export.csv -o output.csv --from selma

# Convert a whole directory: one date-sorted CSV per account, named from -o
# (output_54293249.csv, output_53153547.csv, ...), plus a run report,
# output.manifest.json, beside them. The account is read from the statement
# where the format carries one, and from the file name otherwise; add
# --recursive to descend into subdirectories
camt-csv convert -i input_dir/ -o output.csv

# Use iCompta output format (semicolon-delimited, default)
camt-csv convert -i export.csv -o output.csv --format icompta

# Enable AI categorization (needs an API key, see Configuration)
CAMT_AI_ENABLED=true camt-csv convert -i statement.xml -o output.csv

# Check version
camt-csv --version
```

`convert` detects the format automatically by offering each file to every
parser in turn. Supported formats: CAMT.053 XML, PDF (including Viseca card
and Reka-Pay account statements), Revolut, Revolut Crypto, Revolut Investment, Selma, Viseca CSV,
Crédit Agricole XLSX, Lendosphere XLSX, and generic debit CSV. Prefer the Viseca CSV export over the PDF statement
when both are available — the export carries the merchant name, the
foreign-currency detail and a stable transaction identifier that the PDF
does not.

CAMT.053, the CSV exports and the XLSX workbooks are read by [go-bankfiles](https://github.com/fjacquet/go-bankfiles). A row that cannot
be read is never guessed: it is reported with its line and reason, the other rows are written, and the command ends with
status 1.

## Configuration

Settings come from a config file and from environment variables, which take precedence over the file.
The flags `--config`, `--log-level`, `--log-format`, `--csv-delimiter`, `--ai-enabled` and `--auto-learn` are
accepted but currently have no effect.

```bash
# Config file
mkdir -p ~/.camt-csv
cat > ~/.camt-csv/config.yaml << EOF
log:
  level: "info"
ai:
  enabled: true
categorization:
  auto_learn: false
EOF

# Environment variables
export GEMINI_API_KEY=your_api_key_here
export CAMT_AI_ENABLED=true
export CAMT_LOG_LEVEL=debug
```

See the [User Guide](https://fjacquet.github.io/camt-csv/user-guide/) for the complete configuration reference.

## Categorization

Five-tier strategy pattern for transaction categorization:

1. **Direct Mapping** - Exact match from `creditors.yaml`/`debtors.yaml`
2. **Name Families** - A branch never seen takes the category of the known names that read alike
3. **Keyword Matching** - Pattern rules from `categories.yaml`
4. **Semantic Search** - Vector embedding similarity matching
5. **AI Fallback** - Gemini API for unknown transactions (optional, requires `CAMT_AI_ENABLED=true`)

When `categorization.auto_learn` (`CAMT_CATEGORIZATION_AUTO_LEARN`) is enabled, AI results are saved directly to the main YAML files. When disabled (the default), AI suggestions are saved to staging files (`database/staging_creditors.yaml`, `database/staging_debtors.yaml`) for manual review.

## Documentation

Full documentation: **https://fjacquet.github.io/camt-csv/**

- [User Guide](https://fjacquet.github.io/camt-csv/user-guide/) - Usage, configuration, troubleshooting
- [Developer Guide](https://fjacquet.github.io/camt-csv/developer-guide/) - Contributing, architecture, adding parsers
- [API Specifications](https://fjacquet.github.io/camt-csv/api-specifications/) - Interfaces and data models
- [Architecture Decision Records](https://fjacquet.github.io/camt-csv/adr/ADR-001-parser-interface-standardization/) - Design decisions

## Development

```bash
make all              # Lint, test, and build
make test             # Run tests
make lint             # Run golangci-lint
make coverage         # Generate coverage report
make install-tools    # Install dev tools
```

## License

MIT License - see [LICENSE](LICENSE) file.
