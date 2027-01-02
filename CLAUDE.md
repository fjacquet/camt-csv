# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

camt-csv is a Go CLI that converts bank and broker statements (CAMT.053 XML, PDF, Revolut, Selma, Viseca and Visa Debit CSV, Crédit Agricole and Lendosphere XLSX) into CSV, with transaction categorization. Module `fjacquet/camt-csv`; the Go version is in `go.mod`.

## Commands

```bash
make build            # binary ./camt-csv
make test             # all tests, with race detector and coverage profile
make lint             # golangci-lint
make vuln             # govulncheck
make security         # Semgrep, advisory (never fails)
make ci               # lint, test, build, vuln
make coverage         # HTML coverage report
make sbom             # CycloneDX SBOM in dist/
make tools            # install golangci-lint, govulncheck, goreleaser
go test -v -run TestName ./path/to/package   # one test
```

## Shared code is in go-bankfiles

The readers of bank files (CAMT.053, the CSV exports, XLSX, PDF) and the cleaning and filing of payees live in [go-bankfiles](https://github.com/fjacquet/go-bankfiles), shared with talent (ADR-023). PDF text comes from go-pdf, through that library. What has moved is no longer changed here: a fault of reading is fixed in go-bankfiles, with a test. `internal/bankparser` only chooses what to write. The categorizer uses the library's `payee` package for name cleaning, families and words. iCompta, output formats, AI and batch stay here.

CAMT.053 only (001.02 to 001.08, matched by local names; `statement/camt.go` of go-bankfiles), not CAMT.052 or 054. A file with a document type declaration, above 10 MB or 5,000 entries is refused.

## Architecture

- `cmd/`: Cobra commands: `convert` (detects the format, or pin one with `--from`), `categorize`, `recategorize`, `linktransfers`. Hooks in `cmd/root/root.go`: load config and build the container before a command, save learned mappings after it (also on a fatal exit).
- `internal/container/`: all dependency injection. Parsers are registered in `container.go` (`NewContainer`), which wires each with the categorizer; commands get them from `root.GetContainer()`.
- `internal/parser/parser.go`: the parser interfaces (`FullParser`). `Parse` returns `Parsed` (transactions and rejections); an error never comes with transactions. A rejection holds line and reason, never the content of the row.
- `internal/container/detect.go`: each `ValidateFormat` is tried in `detectionOrder`, which also defines the valid `--from` values: a parser missing from it is unreachable. A validator must reject other formats (`TestDetectParser_ValidatorsDoNotOverlap`).
- `internal/batch/processor.go`: directory input. One date-sorted CSV per account plus one run report (`releves.csv` gives `releves_<account>.csv` and `releves.manifest.json`), never the unsuffixed name, never one CSV per input file. The account comes from the file content first (statement IBAN for CAMT, PDF, XLSX; product and currency for Revolut), from the file name only otherwise; content wins, because a renamed file must not send rows to the wrong account. Both normalize to the trailing digit run. Neither gives `releves_unknown.csv`.
- `internal/categorizer/`: tiers in order: direct mapping (`database/creditors.yaml`, `debitors.yaml`), name families (ADR-022), keywords from `database/categories.yaml` (whole words, accents ignored), semantic (Gemini embeddings), AI (Gemini or OpenRouter, behind `AIClient`). With auto-learn, AI results are saved to the mapping files; without it (default) they go to `database/staging_*.yaml` for review.
- `internal/formatter/`: output registry: `icompta` (default, semicolon, `dd.MM.yyyy`), `standard` (29 columns, comma), `jumpsoft` (7 columns). Add one by implementing `OutputFormatter` and registering it. `--date-format` is deprecated and has no effect.
- `internal/icompta/`: recategorizes an iCompta database and links own-account transfers (preview, then apply with backup). See `docs/icompta-recategorize.md` and `docs/icompta-link-transfers.md`. Real-category splits run only the local tiers (`CategorizeLocal`) and only a direct mapping may override them; family, keyword, semantic and AI only fill empty or "unknown" ones. `link-transfers` apply writes only `linkedSplit` and modification dates, within `--folder`. Tests build fixture databases, never the real file.

## Configuration

- File `config.yaml` in `~/.camt-csv/`, `.camt-csv/` or the current directory (first found), then `CAMT_*` environment variables (`ai.model` is `CAMT_AI_MODEL`). A `.env` in the current directory is loaded.
- The tracked `.camt-csv/config.yaml` turns AI and auto-learn on (OpenRouter): a run from the repository root uses it unless `~/.camt-csv/config.yaml` exists.
- The API key comes from the environment only: `GEMINI_API_KEY` or `OPENROUTER_API_KEY` by provider, or `CAMT_AI_API_KEY`. The key of one provider is never sent to the other.
- Only `--keep-payments` and `--icompta-db` override the configuration. `--config`, `--log-level`, `--log-format`, `--csv-delimiter`, `--ai-enabled` and `--auto-learn` are declared but have no effect.
- OpenRouter model IDs have no `openrouter/` prefix: `mistralai/mistral-small-2603`.
- The low default of `ai.requests_per_minute` is deliberate (cost control).

## Rules and traps

- **iCompta output contract**: iCompta resolves CSV columns by name, and a mapping naming a column that is not emitted resolves to nothing with no error. Appending columns is safe; renaming or removing breaks imports silently. Keep `TestIComptaHeaderCoversPluginMappings` passing. The plugin configuration is the `ICImportPlugin` table of `ic25.cdb`: regenerate `.planning/reference/icompta-import-plugins.txt` from it rather than trusting the checked-in copy, and quit iCompta before any write. Investment columns are blank, never `0` (iCompta reads `0` as real data). See `docs/icompta-plugin-setup.md`.
- Categories set by a reader (e.g. Selma investment types) are kept: the categorizer is skipped when `tx.Category` is non-empty. Selma `trade`: `PartyName` is the fund ISIN, `Description` is `Buy/Sell <ISIN>`.
- `IBAN` is the reader's own account; `PartyIBAN` is the counterparty's.
- `AmountExclTax`, `TaxRate` and `BankTxCode` are never populated.
- `TransactionBuilder` puts a random UUID in `Number`: never assert on it or use it as an external ID. `BookkeepingNumber` is the stable one.
- To localize a field-loss bug, convert the same file with `--format standard` (the lossless dump) and compare: it separates parser bugs from formatter bugs.
- Never use `math/rand` (Semgrep, CWE-338); use `time.Now().UnixNano()` for non-security jitter.
- Tests: `t.TempDir()` for files, made-up data only, and no real AI calls. In config tests, assert short substrings of error messages (`assert.Contains`).

## Adding a parser

1. Add the reader to go-bankfiles (its `docs/architecture.md`, « Adding a format ») and update the dependency.
2. Write a `Converter` in `internal/bankparser/`.
3. Register `bankparser.New(logger, "<name>", <Converter>)` in `internal/container/container.go`.
4. Add the type to `detectionOrder` in `internal/container/detect.go` (there is no per-format CLI command).
5. Add a made-up file to `internal/integration/testdata`.

See `docs/developer-guide.md`.

## Coding principles

Detailed patterns: `.claude/skills/golang-expert/`.

1. **KISS**: the simplest solution, no abstraction until needed (rule of three).
2. **DRY**: single source of truth; extract after three repetitions.
3. **No global mutable state**: inject dependencies through the `Container`.
4. **Immutability**: private fields with getters, return new values.
5. **Pure functions** and small composed interfaces.
6. **Decimal, never float or int**: every numeric `Transaction` field is `shopspring/decimal` (an `int` turned a 39.81 share buy into 39).

## Changelog and releases

**IMPORTANT**: update `CHANGELOG.md` under `## [Unreleased]` for every significant change (feature, fix, breaking change, configuration, public API, dependency, security), in the Keep a Changelog categories, imperative mood, with issue or PR references when relevant.

Release: rename `[Unreleased]` to `[X.Y.Z] - YYYY-MM-DD`, add an empty `[Unreleased]` above, update the comparison links, follow semver. Pushing a `v*` tag runs the release workflow.
