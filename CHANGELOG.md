# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [5.3.0] - 2027-01-02

### Security

- go-bankfiles v1.1.0: a hostile PDF of a few MB could take hundreds of MB of memory. It is now refused as too large.

## [5.2.0] - 2027-01-02

### Security

- The API key of one AI provider is no longer sent to the other. Before, with `ai.provider: openrouter` and only
  `GEMINI_API_KEY` set, the Google key went to OpenRouter, and the other way round.
- **Breaking**: with AI enabled, the command now refuses to start unless `CAMT_AI_API_KEY` or the variable of the
  selected provider is set (`GEMINI_API_KEY` for `gemini`, `OPENROUTER_API_KEY` for `openrouter`).

### Fixed

- A CAMT.053 entry that is only information (`INFO`) or a future one is no longer written as `cleared`: it is left out
  and counted in "Rows left out".
- A warning says that no category was loaded when AI is off too: without `categories.yaml` every keyword rule is off.

## [5.1.0] - 2027-01-02

### Changed

- Use go-bankfiles v1.0.0; the output does not change.
- Account numbers in the docs and tests are made-up examples.

## [5.0.0] - 2027-01-02

### Changed

#### Every CSV and CAMT.053 export

- The seven readers of CSV and CAMT.053 files (Viseca, Revolut, Revolut Invest, Revolut Crypto, CAMT.053, Selma,
  Visa Debit) are those of the library [go-bankfiles](https://github.com/fjacquet/go-bankfiles)
  ([ADR-023](docs/adr/ADR-023-readers-from-go-bankfiles.md)).
- **Breaking**: a row that cannot be read is named by its line and reason, and the command ends with status 1. The CSV
  holds the other rows. A folder lists the rows under `rejected` in its manifest, and a folder with no transaction at
  all still ends with status 2. Before, such a row was skipped, written with a made-up value, or failed the whole file,
  as each format says below.
- A file above 10 MB or 5,000 rows is refused.
- Rows that are deliberately not written are counted in the log, by reason.

#### Crédit Agricole and Lendosphere

- The two XLSX files are read by go-bankfiles too, with the same limits: 10 MB and 5,000 rows.
- **Breaking**: a row that cannot be read or is of an unknown kind is rejected with its line, the others are written and
  the command ends with status 1. Before, the whole file was refused, or the row skipped without a word.
- A Crédit Agricole operation whose credit is written with a minus sign is rejected; before, it was written as money in,
  without its sign.
- A Crédit Agricole operation of amount zero is left out and counted; before, the whole file was refused.
- With `--validate`, or a folder with `--from`, a workbook over the limits is said to be too large.
- The opening balance of a Crédit Agricole account with a rejected row is no longer logged: it could only be wrong.
- Nor is it when the period of the file is not known to reach the day of the printed balance: before, the wrong one was
  logged.
- A section of a Crédit Agricole file in another currency than the euro is rejected; before, its plain numbers were
  written as euros.
- The balance that was computed and logged for a Lendosphere export is no longer: the export prints none.

#### CAMT.053

- An entry is rejected when its amount, currency, direction or a date of it cannot be read: an amount that is not
  written as ISO 20022 asks (`1'234,50`) and a `CdtDbtInd` that is neither `DBIT` nor `CRDT` (before, the amount was
  read anyway and the entry written as money in), a booking date with an unreadable value date, and an unreadable
  original amount or exchange rate. One with no amount or currency was skipped with a warning before.
- An entry in another currency than its account is rejected.
- A file with a document type, or declared in another encoding than UTF-8, ISO-8859-1, ISO-8859-15, Windows-1252 or
  US-ASCII, is refused. A file in ISO-8859-1 is now recognised.
- An entry without a status is pending: `PDNG`, and `pending` in the iCompta `Status` column. Before, the status was
  empty, and iCompta's column said `cleared`.
- The status and the name of the party of version 001.08 are read.
- Money out with no payment method in the text is named after the creditor, no longer after the debtor, who is the
  customer. A mapping learnt under the former name no longer applies.
- `PartyIBAN` is the account of the other party, or empty; before, it could be the customer's own.
- An entry whose date has a time or a time zone, or that has a value date only, is written; before, it was skipped.
- An entry of several payments gives the name, IBAN, message and reference only when all its payments share them;
  before, those of the last one were given.
- A message written on several lines is whole; only the last line was kept.

#### Viseca

- A row whose exchange rate or original amount cannot be read is rejected; before, it was written without it.
- A row without `ValutaDate`, dropped before, is written and dated by its operation.
- A row with an empty `Details` takes the merchant as its description.

#### Revolut

- A row with an unreadable fee, written with no fee before, or an unreadable balance is rejected.
- A completed row with an empty `Description`, dropped before, is written.
- Rows of a transfer to a pocket are no longer renamed, in a French export neither: they are written `To CHF <pocket>`
  as in the file, so that they match the mapping of that name.
- Products are written in capitals (`CURRENT`, `SAVINGS`). French kinds and products that were left in French are
  written in English (`CARD_REFUND`, `DEPOSIT`), also in the name of the account's CSV; a type written `Card Payment`
  is `CARD_PAYMENT`.
- An exchange of an English export now has its original amount.
- Rows of one day in a folder may come in another order.

#### Revolut Invest

- A sale or a fee of 1,000 or more, written with its thousands apart, is written; before, the sale was dropped and the
  fee read as zero.
- A row is rejected when its amount or date cannot be read, its kind is unknown, its amount is in another currency than
  the row's, a trade, dividend or top-up is negative, or a trade has no readable quantity. Before, it was dropped,
  written as zero, as money out, the other way round or without shares.
- A price that cannot be read, or is in another currency, is left empty; before, the row was dropped with a warning. An
  unreadable rate is still written as 1.
- A custody fee written negative has positive `Fees`; before, negative.
- A ticker is written in capitals.
- A file with a header only gives no rows and no error; before, it was an error.

#### Revolut Crypto

- **Breaking**: a sale is money in, with its fees in `Fees`; before, it was written as money out, without them. A
  mapping learnt for the sale of a coin belongs in the creditors now.
- Coins put at stake or taken back are left out; before, they were written as money out.
- A row is rejected when it is of another kind than a buy, a sale, a staking reward or a stake; when its symbol, date,
  quantity, value or fees cannot be read; when its value names no known currency or its fee is in another; or when it
  is a reward of no coins. Before, it was dropped, or written as money out, without the fees, in CHF, or with a made-up
  amount.
- An amount whose thousands are parted by a no-break space is read; before, the row was dropped.
- A symbol is written in capitals.
- A buy or a sale of no value that has a fee is written as the fee alone, money out, with `Fees` empty; before, the
  purchase was dropped.
- A file with a header only gives no rows and no error; before, it was an error.

#### Selma

- A duty that no trade can take is a row of its own, `stamp_duty`, in « Impôts »; before, one without a trade of its
  day was dropped.
- Several duties of one day for one security go each to their trade; before, every trade of the day was given the last
  one. A duty is found by the day, the security and the number of shares; the legal rate, 0.15 % or 0.075 % of the
  trade, is used only for a duty that this leaves alone. Several duties of one trade are summed in `Fees`. A duty that
  cannot be told apart is a row of its own.
- A row is rejected when its date, amount, currency or number of shares cannot be read, its number of shares is
  negative, its kind is unknown or missing, its security is no valid ISIN (except for a cash transfer or a Selma fee),
  a trade has no shares or no amount, or it has a column more or less than the header. Before, it was dropped, or
  written with zero shares, padded or cut.
- A number of shares or an amount with its thousands apart (`1'000`), and a date with a time, are read; before, the
  shares were written as zero and the other two rows were dropped.

#### Visa Debit

- A row is rejected when its date or amount is empty or cannot be read, or its currency is empty or unknown. Before, it
  was skipped, or written with the date of the day.
- A file has one date format and one way to write amounts; a row that differs is rejected, where each row was read on
  its own. The date format is the one that fits the most dates, day first when several fit equally, so that one date
  that can only be month first makes the other slash dates month first. Dates are read as `02.01.2006`, `2006-01-02`,
  `02/01/2006`, `01/02/2006`, `2006/01/02`, `02.01.06` or `02/01/06`; other forms (a time of day, `1.7.2026`, a month
  by name) are rejected.
- An amount cell that holds a currency code or sign is rejected; before, it was read without it.
- The file must be UTF-8; one with other bytes is refused.
- Spaces around a cell are trimmed, a currency is written in capitals, and a separator followed by three digits parts
  thousands (`1,500` in a file with decimal points).
- A row with more cells than the header, or with a bad quote, no longer fails the whole file.
- `--from debit` on a file without the columns of the export is an error, where it gave no rows.

#### PDF

- The setting `parsers.pdf.ocr_enabled`, which did nothing, is removed. A configuration file that has it still loads.
- PDF statements are read by go-bankfiles too; `--from pdf` covers Viseca, Reka and the statements of other banks.
  `pdftotext` (poppler) is no longer needed.
- **Breaking**: a PDF whose rows nothing proves ends with status 1, the CSV being written: one of a bank that is not
  known, a total or balance that does not agree with the rows, or a document that prints none. The log and the manifest
  of a folder (`unproven`, `guessed`, `gaps`) say which.
- **Breaking**: a row that cannot be read is rejected with its line and reason. An encrypted PDF, a scan, and a file
  above 10 MB, 50 pages or 5,000 rows are refused with what to do.
- A Reka balance that does not follow no longer refuses the file: the rows are written and the gap is reported.
- A Viseca statement is recognised by the heading of its table, no longer by a card name alone.
- Statements of other banks, whose reading changes in most rows:
  - The amount is no longer taken from the date, and is never guessed: a row where it is not clear which number is the
    amount is rejected, and so is a row with no amount or an impossible date.
  - Payee and description hold no date or amount; money in is named after who paid. A learnt mapping may now match, or no
    longer match.
  - Two equal payments on one day are both kept, and rows keep the order of the document.
  - The currency is the one printed, not always CHF; a minus sign means money out.
  - A document with no payment is an error.
- A Viseca row whose exchange rate, fee or original amount cannot be read is rejected; before, it was written without it.
- A Viseca statement is in the currency that it prints; before, always CHF. One that prints none has its rows rejected.
- The direction of every Reka row, the first one included, is that of its column; before, it came from the balance, and
  was guessed from the words for the first row.

## [4.8.0] - 2027-01-02

### Changed

- Names are cleaned by the library go-bankfiles instead of the talent module; the output does not change.
- Names are filed by go-bankfiles too. The category of a transaction can differ from before, through keywords only:
  accents no longer count (`café` is found in `CAFE`), a sign reads as a space (`b&b` is found in `B B`), so that a sign
  at the end of a word no longer counts, and the town at the end of a description is ignored, as
  that of a party already was. A transaction may move to another category, not only gain one.
- Keywords: `disney+` is `disney plus`, so that `disney` stays in Loisirs; `compte epargne` leaves Transferts for
  `compte épargne` of Épargne; `prêt` is `prêt hypothécaire`, `prêt personnel` and `prêt bancaire`.

## [4.7.1] - 2027-01-02

### Fixed

- Viseca PDF: an amount of 1,000 or more lost its thousands, so that `1'234.56` was read as 234.56. Amounts converted from a PDF before this version need a check.

### Changed

- Names are compared with the cleaning rules of talent v0.28.3, the same in both programs.

## [4.7.0] - 2026-12-30

### Added

- Convert the PDF statement of a Reka-Pay account, in French. The balance after each row tells debit from credit and proves the amount.

## [4.6.0] - 2026-12-30

### Added

- Convert the XLSX download of the French bank Crédit Agricole (`credit-agricole`): several accounts in one sheet, each transaction with the number of its account, and the opening balance of each account in the log.
- Convert the XLSX export of the lending platform Lendosphere (`lendosphere`): money paid in and interest only, since lending does not change what the account is worth.

## [4.5.0] - 2026-12-30

### Added

- Categorize a shop never seen from the known names that read like it: the same name under another number or town, else at least three names that begin alike and agree at 90 %. This tier, `family`, runs between direct mappings and keywords (ADR-022).

### Fixed

- Leave out the town at the end of a card payment when matching keywords: `…, zurich ch` is no longer filed under the insurance of that name.

## [4.4.4] - 2026-12-30

### Changed

- Update dependencies: `gocarina/gocsv` v1.0.3 (tagged release instead of a pseudo-version), `modernc.org/libc` 1.83.6, `ncruces/go-strftime` 1.3.0, `stretchr/objx` 0.9.0.

### Removed

- Stop tracking `database/creditors.yaml` and `database/debtors.yaml`, which hold personal payee mappings. They are now git-ignored and no longer shipped in the Docker images; the application starts with empty mappings when they are absent. Back up your local copies before pulling this version, as git deletes the tracked files.

## [4.4.3] - 2026-12-25

### Changed

- Update to Go 1.27.5 and refresh dependencies.
- Run the Security workflow weekly and on demand.
- Stop ignoring `go.mod` in git.

## [4.4.2] - 2026-11-02

### Fixed

- Attach Viseca PDF continuation lines (category, conversion rate, processing fee) to their own transaction instead of the next one, which shifted descriptions, fees and downstream categories by one row.

### Security

- Update dependencies (`go get -u`): `golang.org/x/net` 0.62.0, `go.yaml.in/yaml/v3` 3.0.6, `modernc.org/sqlite` 1.61.1, `modernc.org/libc` 1.80.0, `gocarina/gocsv`.

## [4.4.1] - 2026-11-01

### Fixed

- Fold the Revolut fee into the amount on every non-investment row, so the imported balance matches the statement (`Solde = Montant - Frais`). The fee was left in `Fees`, which the iCompta plugin reads only on investments, so card-payment fees were dropped on import.

## [4.4.0] - 2026-11-01

### Added

- Add `convert --icompta-db <ic25.cdb>` (or `parsers.selma.icompta_db`): name Selma rows after the existing iCompta security (`ISIN-name`) so they attach to it and its ticker. The database is opened read-only, safe while iCompta runs. An ISIN with no matching security is left bare and logged as `NEW SECURITY NEEDED`; nothing is ever created.

### Fixed

- Accept the French Selma CSV export (`Tenue des comptes n°`, `ISIN`, `Montant`, `Devise`, `Nombre d’actions`); it was rejected as an unrecognized format.

## [4.3.0] - 2026-10-09

### Added

- Add `link-transfers preview|apply` to link both sides of transfers between your own iCompta accounts, so budgets and reports stop counting them as spending and income. Scope is the iCompta folder(s) given with `--folder`; pairs at most 2 days apart with no competing candidate are pre-approved, others are listed for review; apply backs the database up and writes only the links.

### Security

- Build with Go 1.27.2 and golang.org/x/net v0.60.0, fixing standard-library vulnerabilities reported by govulncheck in net/http, net/http/internal/http2, crypto/tls and mime/multipart (GO-2026-6603, -6605, -6607, -6608, -6610, -6611, -6613, -6617).
- Update dependencies: shopspring/decimal v1.5.0, golang.org/x/sys v0.49.0, dustin/go-humanize v1.1.0, ncruces/go-strftime v1.1.0.
- Makefile tool pin: golangci-lint v2.13.2 -> v2.14.0 (v2.13.2 cannot type-check against the Go 1.27.2 standard library).

## [4.2.1] - 2026-10-08

### Fixed

- Name CSV rows that have no counterparty after the bank's entry text. Older CAMT card payments name the merchant only in `AddtlNtryInf`, and the CSV writer replaced any name with the (empty) payee or payer, so these rows exported with no name and iCompta imported them as "Nouvelle opération" (about 2,200 rows in five years of BCV statements). A known payee or payer still sets the name.
- Never learn or stage an AI answer that is itself an "unknown" category (Non Classé, Divers, Autre, Uncategorized). "Non Classé" is a valid entry in categories.yaml, so the AI could pick it and auto-learn pinned the merchant to it for good. Staged suggestions already holding one of these are ignored, so those merchants go back to the AI. The list of unknown categories now lives in `models.IsUnknownCategory`, shared with `recategorize`.

## [4.2.0] - 2026-10-08

### Changed

- Reuse staged AI suggestions as a categorization tier (after direct mappings and keywords), so a merchant the AI already classified is not sent to it again on later runs. Staged entries are matched case-insensitively and only kept if their category exists in categories.yaml. The tier is active when AI is enabled and auto-learn is off (staging mode).
- Learn and stage only AI answers, and write mapping and staging files once per run instead of once per transaction. Semantic matches are no longer learned or staged.
- Cache uncategorized results for the run, so an unknown merchant reaches the AI once. A failed AI call (for example a rate limit) also stays uncategorized for the rest of that run.
- All parsers share one categorization loop: the categorizer now gets ISO dates and the transaction description for debit, Revolut, Revolut crypto, Revolut investment and CAMT statements, and a transaction with no party is categorized from its description. For CAMT statements the bank's entry text is now that context, so keyword rules can match it and some previously uncategorized rows (for example TWINT or e-banking payments) become Virements.
- Ask the AI about up to 25 merchants per request instead of one; a merchant missing from the answer is asked again on its own. One request counts once against ai.requests_per_minute; an unparseable answer falls back to single requests. With auto-learn on, a misleading transaction description can now influence the categories learned for the other merchants in the same request, so review learned mappings.
- Run pdftotext once per PDF, start semantic embedding warm-up only when a command categorizes (the first semantic lookup waits for it), and recognize CSV headers with a byte-order mark or surrounding spaces in every CSV parser. The first categorizing run after the category list changes waits for the category embeddings.

### Removed

- Remove unused compliance scaffolding, the constitution config keys (CAMT_CONSTITUTION_FILE_PATHS, now ignored if still set), legacy batch aggregation and filename helpers, and test-only methods.

### Fixed

- Skip CAMT entries the transaction builder rejects instead of writing an empty row for them.
- Key learned and loaded creditor/debtor mappings by the trimmed, lowercased party name, so padded names match; padded keys in the mapping files are normalized on the next save.

### Security

- Accept an AI category only if it names a category from categories.yaml (when categories.yaml defines categories; otherwise a warning says answers are not validated).
- Escape every text column (all but dates and amounts) that a spreadsheet would evaluate as formulas in the standard and jumpsoft CSV formats and in every text column of the recategorize report. iCompta output is unchanged.

## [4.1.0] - 2026-10-06

### Added

- Add `camt-csv recategorize preview|apply` to recategorize transactions stored in an
  iCompta database: a read-only preview writes a reviewable CSV report, and apply
  writes the approved rows with a backup and a log line per change.
- `recategorize preview` stops cleanly on Ctrl-C and keeps the rows decided so far, opens
  its report before the run, and refuses to overwrite an existing report without `--force`.
- Add `Categorizer.CategorizeLocal`, which runs only the network-free tiers.
- Add the `modernc.org/sqlite` dependency (pure Go, no CGO).
- Split a Revolut directory conversion by sub-account. Revolut now exports one file per
  currency and product under a random name, so each row's Product and Currency name the
  account (`revolut-chf`, `revolut-eur`, `revolut-chf-savings`) instead of the file name,
  which used to merge every Revolut export into `_unknown.csv`.

### Changed

- `recategorize` replaces an already chosen category only on a direct mapping (an exact
  party-name match); keyword, semantic and AI results only fill empty or "unknown"
  categories, and the preview report is sorted by category move.
- Match category keywords as whole words instead of substrings. `ai` no longer fires
  inside `SAINT` and `rc` no longer fires inside `ARRCO`, which filed supermarkets under
  Pension and Assurances. Plural or glued forms (`assurances`, `migroscity`) no longer
  match a singular keyword: list the form you want as its own keyword.

### Fixed

- Keep Revolut rows whose money sits in `Fee` with a zero `Amount` (a Metal subscription
  and its refund). They were dropped with "transaction amount is required", so the
  converted account no longer matched Revolut's balance.
- `recategorize` no longer proposes an "unknown" category (Divers, Non Classé, Autre,
  Uncategorized) as a suggestion: swapping one for another was noise in the report.
- Keep the semantic embeddings computed before a short run ends, and resume from
  that partial cache next time instead of starting over. A run shorter than the
  warm-up used to discard everything, so the semantic tier never became active.
- Stop logging a `Failed to generate embedding for category ... context canceled`
  warning when a conversion finishes before the semantic embedding warm-up does;
  the cancellation is an orderly stop, not a provider failure.

## [4.0.1] - 2026-10-03

### Added

- CI: security workflow added, calling the shared `go-security` reusable workflow from `fjacquet/ci`.

### Changed

- Go 1.26 -> 1.27.1 (`go` directive in `go.mod`).
- Makefile tool pins: golangci-lint v2.8.0 -> v2.13.2, goreleaser v2.7.0 -> v2.18.0, govulncheck v1.4.0 -> v1.8.0.
- SLSA provenance workflow (`go-ossf-slsa3-publish.yml`): `go-version` 1.24 -> 1.27.1.
- Dependencies refreshed with `go get -u ./...`: `sirupsen/logrus` 1.9.4 -> 1.10.2, `stretchr/testify` 1.11.1 -> 1.12.1,
  `golang.org/x/net` 0.57.0 -> 0.59.0, `golang.org/x/time` 0.15.0 -> 0.16.0, `gocarina/gocsv` to 20260926.

## [4.0.0] - 2026-08-19

### Changed

- **Breaking**: write one CSV per account on a directory conversion instead of
  a single merged one, and carry the account as a suffix on every output:
  `-o releves.csv` produces `releves_87654321.csv`, `releves_12345678.csv`,
  and so on. Accounts are read from file names (`CAMT.053_87654321_...`, or a
  leading account number); files carrying none are written together to
  `releves_unknown.csv`. A folder downloaded from a bank routinely covers
  several accounts, and one merged CSV mixed rows an accounting import must
  keep apart — invisibly, in the output.
- Run duplicate detection per account rather than across the whole batch: the
  same amount on the same day in two accounts is what a transfer between them
  looks like, not a duplicate.
- Add an `accounts` section to the `.manifest.json` run report, naming every
  CSV written and how many transactions it holds, and record on each file
  result the account it was attributed to. Log each CSV `convert` wrote.

### Added

- Read the account a CAMT.053 statement covers from `<Stmt><Acct>` and carry it
  on every transaction as `IBAN` (the reader's own account, as distinct from
  `PartyIBAN`), so a directory of renamed exports still splits by account
  instead of merging into `<output>_unknown.csv`.
- Attribute transactions individually rather than whole files, so one CAMT
  document covering several statements is split across their CSVs.

### Fixed

- Warn when several files carry no account number in their name and are merged
  into `<output>_unknown.csv` — the mixing per-account output exists to
  prevent, reachable silently when statements have been renamed.
- Do not read a leading `YYYYMMDD` date as an account number
  (`20260401_releve.pdf`), which split one account into one CSV per month.
- Name in the log every file skipped as this run's own output; a wrong guess
  was invisible, appearing in neither the file count nor the manifest.
- Skip an unsuffixed `<output>.csv` left in the input directory by a release
  before per-account naming, instead of offering it to every parser as input.
- Detect stale outputs by reading the directory rather than globbing, so an
  output path containing `[`, `*`, or `?` no longer silences the warning.
- Name the account CSVs that were written before reporting a failed write, so
  a partial failure no longer hides which outputs exist.

### Security

- Stop leaking the Gemini API key through transport errors. The key travelled
  as a `?key=` query parameter, and `net/http` embeds the request URL in every
  transport error (timeout, refused connection, cancelled request), so it was
  printed in cleartext wherever such an error was logged — routinely, since the
  background embedding warm-up is cancelled whenever a conversion finishes
  first. The key now travels in the `x-goog-api-key` header, and transport
  errors are reported without the URL. **Rotate any key used with a previous
  release: it may be in terminal scrollback and log files.**

## [3.0.0] - 2026-08-19

### Removed

- Remove the `camt`, `pdf`, `selma`, `viseca`, `revolut`, `revolut-crypto`,
  `revolut-investment` and `debit` commands. Use `convert`, which detects the
  format, with `--from <format>` to pin one.

### Added

- Add `--from <format>` to `convert`, pinning the parser and bypassing
  auto-detection. On a directory it pins every file to that parser rather than
  filtering to files it recognizes; files it cannot read fail individually and
  are recorded in the manifest. It is an escape hatch for a misdetecting
  batch, not a filter that selects matching files.
- Promote `--keep-payments` from the removed `viseca` command to `convert`.
- Report the detected format for every file `convert` processes, including in
  directory mode, which never had this before.

### Changed

- **BREAKING:** A directory input now produces a single consolidated CSV
  sorted by date, instead of one CSV per input file. `--output` always names
  a file; pointing it at an existing directory generates a name inside it.
- **BREAKING:** Write the batch run report beside the output
  (`<output-basename>.manifest.json`, e.g. `releves.manifest.json` for
  `releves.csv`) rather than as a fixed `.manifest.json` inside the output
  directory.
- **BREAKING:** Exit 2 when files were read but produced zero transactions.
  Previously such a run exited 0 with no output file — a silent success on a
  failed conversion, which is exactly what a wrong `--from` produces.
- **BREAKING:** Exit 1 where PDF directory conversion used to exit 0. The
  removed `pdf` command filtered a directory to `*.pdf` before parsing, so a
  stray `README.txt` was invisible. `convert` offers every non-hidden file to
  the detector and records the stray as a failure. The CSV content is
  unchanged; only the exit status differs.
- **BREAKING:** `convert` on a directory now routes `manifest.ExitCode()`:
  exit 1 on partial failure, exit 2 when nothing converted. The pre-restructure
  `convert` command's directory mode never set an exit code at all — an
  unrecognized file only counted as "skipped" in the summary log, and the
  process always exited 0 regardless of how many files failed.
- Group the help output, separating conversion from diagnostic tools.
- Correct the root command description, which described the tool as a
  CAMT.053 converter three formats after it stopped being one.

### Fixed

- Refuse an `--output` path inside the input directory, where a later
  `--recursive` run would read its own output back as input.
  `ProcessDirectory` independently excludes its own output and manifest from
  discovery.
- Anchor the `specs/` ignore rule to the repository root; a bare pattern also
  matched nested `specs/` directories.

## [2.7.0] - 2026-08-18

### Fixed

- Stop the Viseca import double-counting the monthly card payment. Viseca's export carries a `Votre paiement - Merci` row for every statement settlement, which is the same money movement as the `Viseca Payment Services SA` debit on the bank statement; with both imported, an accounting tool that books the bank debit as a transfer credits the card account twice. On a real 26-month export that drifted the card balance up by 49,625.50 CHF. Settlement rows are now dropped, recognised by an empty `MerchantName`, an issuer-credit amount and the localised payment descriptor (fr/de/en/it) — a refund or a merchant row without a merchant name is unaffected. Pass `--keep-payments` (or `parsers.viseca.keep_payments: true`) to import them, for a setup that does not import the bank side.
- Apply command flags that shadow configuration. `InitializeConfig` builds its own Viper instance, so the `viper.BindPFlag` calls registered against the global one were never read; flags are now copied onto the loaded config before the container is built.
- Stop commands that end early losing learned category mappings. Anything that terminated a run before it unwound to the root `PersistentPostRun` hook — `FolderConvert` calling `os.Exit` on a non-zero run manifest (any failed file, an all-failed run, or an empty input directory), and the fifteen-odd `Fatal`/`Fatalf` call sites across `cmd/` — skipped the save of `creditors.yaml`/`debtors.yaml` and left the embedding warm-up issuing API calls. The save now also runs as a logrus exit handler, which covers every fatal path, and the batch exit code is recorded and applied by `main` after `Execute` returns.
- Apply the `backup.*` configuration. `CategoryStore.SetBackupConfig` had no production caller, so `backup.enabled`, `backup.directory` and `backup.timestamp_format` were silently ignored and the store always used its built-in defaults. The container now wires them from the loaded config. An empty `timestamp_format` keeps the default rather than collapsing every backup onto one filename.

### Added

- Add backup retention. Every mapping save wrote a timestamped `.backup` file and nothing ever removed them, so `database/` accumulated hundreds of copies. The newest `backup.retention` backups per file are kept (default 10); set it to `0` to keep all of them.

## [2.6.0] - 2026-08-18

### Fixed

- Stop `InvestmentType` being emitted on transactions that are not investments. `Transaction.Investment` is back-filled from `Type` for every parser, so an ordinary Revolut card payment carries `Investment="CARD_PAYMENT"`; the three `CSV-Revolut*` plugins map `investmentTransactionInfo.type` to that column, so all 221 rows of a Revolut export would have imported into iCompta as investment transactions. The column is now emitted only for rows that name a security.
- Stop the `icompta` output format discarding every investment and identity field. It emitted a fixed 10-column projection that had no `NumberOfShares`, `Fund`, `InvestmentType` or `Fees`, so Selma conversions lost share quantities entirely, and no parser's `ValueDate` or `CreditDebit` ever reached iCompta even though all eleven configured import plugins reference them. The header now carries ten further columns; the original ten keep their names and positions, so existing plugins resolve unchanged.
- Stop truncating fractional share counts. `Transaction.NumberOfShares` was an `int`, so the Selma parser's `int(sharesFloat)` and the Revolut Investment parser's `int(quantity.IntPart())` silently discarded any fraction — a holding of `0.4523` units was recorded as `0`, and a Revolut buy of `39.81059277` shares as `39`. Shares are now `decimal.Decimal`, matching every other numeric field on `Transaction`.
- Populate `BookkeepingNumber`, which no parser set despite being read back in the Selma stamp-duty pass. The CAMT parser now sources it from the account servicer reference and the Selma parser from the `Bookkeeping No.` column, giving iCompta a stable `externalID` to deduplicate re-imported statements. Revolut and the Viseca PDF statements have no identifier in their source data and are left empty.

- Stop an unreadable Selma share count discarding the whole trade. The share count is cosmetic next to the money movement, so the row is now kept with zero shares and a warning naming the offending value.

### Added

- Add a `viseca` command and parser for the CSV transaction export from the Viseca One portal. It reads structured fields instead of recovering them from laid-out PDF text, so it carries the merchant name, the foreign-currency original and exchange rate, and `TransactionId` — a stable per-transaction identifier the PDF statements never had, which becomes the `BookkeepingNumber` iCompta uses to deduplicate re-imported statements. The `pdf` command and parser are unchanged and remain the route for historical statements.
- Add `TestIComptaHeaderCoversPluginMappings` and `TestIComptaPluginsUseFormatterDelimiter`, which assert that every column and separator the iCompta import plugins reference is actually produced by the formatter. iCompta resolves columns by name and silently drops a mapping that finds no matching column, so this class of loss was previously invisible.
- Add `docs/icompta-plugin-setup.md` covering plugin configuration, safe editing of the iCompta document, and per-parser `externalID` coverage.
- Add `TransactionBuilder.WithBookkeepingNumber`.

### Changed

- Regenerate `.planning/reference/icompta-import-plugins.txt` from the iCompta document. The checked-in copy was stale: it recorded the wrong separator for `CSV-Selma` and `CSV-Revolut-CHF` and omitted five plugins.

## [2.5.0] - 2026-08-15

### Added

- Add a `convert` command that detects the input format instead of requiring you to name it. Each parser is asked in turn whether it recognizes the file and the first one that does performs the conversion, covering CAMT.053 XML, PDF, and the Revolut, Revolut Crypto, Revolut Investment, Selma and Visa Debit CSV exports. Pointed at a directory it detects each file independently, so a folder holding a mix of formats converts in one pass; unrecognized files are skipped with a warning rather than guessed at.
- Add `Categorizer.Shutdown` and `Container.Close`, called from the command post-run hook, so an in-flight embedding warm-up is cancelled at shutdown instead of continuing to issue rate-limited API calls. The warm-up now checks for cancellation between categories.
- Add a `--recursive` flag to the directory-processing commands, so a tree of statements can be converted in one run. Hidden files and directories are skipped at every level.

### Changed

- Fix `BatchProcessor` recursion being settable after construction: `SetRecursive` is replaced by a constructor parameter, since `ProcessDirectory` reads it and a late change could alter a run already under way.
- Replace the package-level `geminiAPIBaseURL`, which existed only so tests could redirect the client, with a `baseURL` constructor parameter matching `OpenRouterClient`. The detection order and the Revolut Investment header list become functions returning fresh slices, so no caller can alter them for the next one.
- Split `camtparser/adapter.go` (648 lines, with a single 380-line `Parse`) into three files: `camt053_schema.go` for the CAMT.053 XML types, which were declared inline inside `Parse`; `entry_mapping.go` for the entry-to-`Transaction` mapping and its helpers; and a 156-line `adapter.go` that now only drives the decode-map-categorize loop. Output is byte-identical, verified against nine real CAMT.053 files. Package coverage rises from 85.5% to 87.0%.
- Replace the copy-pasted `cmd/revolut` convert handler with `common.RunConvert`, the shared path already used by camt, selma, debit, revolut-crypto, and revolut-investment. Behaviour is unchanged; the command drops from 118 to 21 lines.
- Deprecate the `--date-format` flag. It was registered and threaded through five functions but never read by any writer — output dates have always been `DD.MM.YYYY`. The flag is still accepted so existing invocations keep working, and now reports that it has no effect.
- Unify `GeminiClient` and `OpenRouterClient` onto a shared `baseAIClient`. The two were near-forks: an identical 165-line categorization prompt, an identical 70-entry synonym table, and an identical `cleanCategory` were maintained twice, so a fix to one silently left the other behind. Prompt construction, response cleaning, rate limiting, retry/backoff and credential gating now have a single implementation; each provider supplies only its own HTTP call. The prompt text, synonym table and cleaning behaviour are unchanged.

### Fixed

- Fix `--recursive` destroying converted output. Output files were named from the input basename alone, so a recursive run over `jan/statement.xml` and `feb/statement.xml` wrote both to one `statement.csv` — the second silently replacing the first while the manifest reported both as successful. Output now mirrors the input tree. Inputs in one directory differing only by extension take the source extension into their name rather than colliding.
- Fix `convert` accepting `--recursive` without acting on it; nested files were never converted.
- Fix a directory that cannot be read being treated as empty. `discoverFiles` logged the failure and returned a short list, so the manifest reported success for whatever it happened to find. It is now an error.
- Fix cancellation being missed on rows that fail to convert, and a cancelled `Categorize` being recorded as an ordinary categorization failure. Every parser now checks for cancellation at the top of its row loop and returns `ctx.Err()` instead of filing the remaining transactions as Uncategorized.
- Fix the semantic categorization tier being silently disabled, and a data race, when `ai.provider` is `openrouter`. The container built the categorizer with the chat client and then swapped in the embedding client via `SetEmbeddingClient`, while a warm-up goroutine started by the constructor was already reading that field — an unsynchronized write confirmed by `go test -race`. Worse, that warm-up ran against `OpenRouterClient`, whose `GetEmbedding` always errors: it logged a warning per category and then marked the tier initialized with an empty embedding map, so tier 3 returned nothing while the startup log reported `Semantic tier: active`. `NewCategorizer` now takes the chat and embedding clients as separate parameters and wires both before any goroutine starts; `SetEmbeddingClient` is removed.
- Fix `revolutinvestmentparser.ValidateFormat` accepting any readable CSV. It only checked that a header row could be parsed, so it claimed Revolut, Selma and Visa Debit exports as its own, and `--validate` on those files passed against the wrong parser. It now verifies the eight expected column names, matching the check the parser itself already performed.
- Fix `OpenRouterClient` not retrying request timeouts. Its `isRetryableError` was missing the `os.IsTimeout` check that `GeminiClient` had, so a timed-out OpenRouter request failed outright instead of being retried. Both providers now share one retry policy.
- Stop writing `.manifest.json` twice per batch run — `BatchProcessor.ProcessDirectory` already writes it, and `FolderConvert` was immediately rewriting the same file.
- Add missing `#nosec G304` justifications in `batch/processor.go` and `pdfparser.go`, matching the convention used at every other file-open site; `gosec` now reports zero issues.
- Propagate `context.Context` through categorization. `common.ProcessTransactionsWithCategorizationStats` hardcoded `context.Background()`, and six of the seven parsers accepted a `ctx` on `Parse` and discarded it, so cancelling a run (Ctrl-C, a deadline, a cancelled batch) had no effect once categorization started — a several-thousand-transaction AI run could not be interrupted. Every parser now threads its `ctx` to `Categorize`, and the categorization loops check for cancellation between transactions and return `ctx.Err()` instead of a partially categorized slice.

### Removed

- Reduce `models/iso20022.go` from 427 lines to 32, and its tests from 824 lines to 108. Despite describing most of CAMT.053, the file had a single production use: `ISO20022Parser.ValidateFormat` unmarshalled a candidate file into `ISO20022Document` and checked that at least one statement came back. All ten helper methods on `models.Entry` (`GetPayer`, `GetPayee`, `GetIBAN`, `BuildDescription` and the rest) had no caller outside their own tests. This was not duplication of `camtparser/camt053_schema.go` in the DRY sense — the two answer different questions — but dead weight around a yes/no check. Validation verdicts are unchanged across 23 files, and CAMT conversion output is byte-identical.

- Remove `BatchConverter` from the `parser.FullParser` interface and drop all seven adapter `BatchConvert` implementations. The method had no callers: directory processing has gone through `batch.BatchProcessor` since it was introduced, and the seven implementations had silently diverged (Selma returned `not implemented`, Visa Debit delegated to a legacy helper, the rest hand-rolled incompatible loops). Parsers now parse; `batch.BatchProcessor` handles directories.
- Remove the legacy package-level `debitparser.BatchConvert` and `debitparser.BatchConvertWithLogger` helpers, whose only caller was the deleted adapter method.


## [2.4.0] - 2026-04-06

### Added

- Add `revolut-crypto` command to parse Revolut Crypto account statement CSV exports (French locale numbers and dates, supports `Achat` and `Récompense de staking` transaction types)
- Add `revolut` parser support for French-localized CSV exports (headers and values normalized to English before parsing)

### Fixed

- Fix `revolut-investment` parser failing on amounts with ISO 4217 currency prefix (e.g. `USD 2.84`)
- Fix `revolut` command ignoring `output.format` config when `--format` flag is not passed

- Fix all parsers outputting only positive amounts — debit transactions now correctly have negative amounts in CSV output (CAMT, PDF, Revolut, Visa Debit, Selma, Revolut Investment). The sign is applied in `TransactionBuilder.Build()` based on debit/credit direction.
- Fix AI rate limiter dropping requests instead of throttling — replace non-blocking `Allow()` with blocking `Wait(ctx)` in both OpenRouter and Gemini clients so batch processing naturally paces requests at the configured rate instead of rejecting them
- Increase rate limiter burst size from 1 to `requestsPerMinute` to allow natural request bursts within the configured limit
- Fix PDF consolidation failing when `--output` is a directory — auto-generate filename from input directory name (e.g., `-o work/out/viseca` now writes `viseca.csv` inside that directory)

### Changed

- Increase default `requests_per_minute` from 5 to 60 in config

## [2.3.2] - 2026-03-24

### Fixed

- Fix Selma parser losing `Name` field — Fund ISIN now mapped to `PartyName` for trade, dividend, withholding_tax transactions; `Selma` used for fees and transfers
- Fix Selma trade descriptions — `trade` replaced with `Buy <ISIN>` or `Sell <ISIN>` based on amount sign
- Fix Selma withholding_tax category — now correctly set to `Impôts` internally without relying on AI
- Fix `cleanCategory` to extract `**text**` from anywhere in a single-line verbose AI response (not just at string edges)
- Fix `categorization_helper` to preserve categories set by parser-internal logic — skips external categorizer when category already determined

## [2.3.1] - 2026-03-24

### Fixed

- Fix AI response parsing — `cleanCategory` now handles verbose multi-line responses and markdown bold formatting (`**Category**`) returned by some models (e.g., `mistral-small-2603`); previously the full explanation was stored as the category value
- Fix `math/rand` usage in `GeminiClient` retry jitter — replaced with time-based jitter (`time.Now().UnixNano()`) to resolve Semgrep CWE-338 warning; retry jitter is not security-sensitive
- Fix config test expectations for API key error message — updated to match current wording after v1.6 unified key refactor
- Add `OPENROUTER_API_KEY` env var as dedicated fallback for OpenRouter users (between `CAMT_AI_API_KEY` and `GEMINI_API_KEY`)

### Changed

- Lower default `ai.requests_per_minute` from 20 to 5 for cost control on personal finance workloads

### Added

- Add `ai.provider` config field (default `gemini`, supports `openrouter`) to select AI backend; validated at startup
- Add `ai.base_url` config field (default empty) to override provider endpoint for OpenAI-compatible providers
- Add `CAMT_AI_API_KEY` as unified API key env var; `GEMINI_API_KEY` retained as backward-compatible fallback
- Add `OpenRouterClient` implementing `AIClient` interface — enables any OpenRouter-hosted model (e.g., `mistralai/mistral-small-2603`) for transaction categorization via OpenAI-compatible chat/completions API
- Add split chat/embedding client architecture — OpenRouter handles chat categorization (tier 4), Gemini handles embeddings (tier 3) when `GEMINI_API_KEY` is set alongside OpenRouter
- Add `Categorizer.SetEmbeddingClient()` method for independent embedding provider wiring
- Add provider and semantic tier status logging at startup (e.g., "AI provider: openrouter", "Semantic tier: active (Gemini embeddings)")
- Add `categorization.semantic_threshold` config key (default 0.70, env `CAMT_CATEGORIZATION_SEMANTIC_THRESHOLD`) to tune semantic matching sensitivity
- Add persistent embedding cache (`~/.camt-csv/embedding_cache.json`) — eliminates ~50 Gemini API calls on startup when categories haven't changed
- Add in-batch deduplication cache — identical party names within a single run are categorized once and reused, reducing redundant API calls by ~90%
- Add per-transaction embedding cache within SemanticStrategy — avoids duplicate Gemini embedding calls for the same party name
- Add near-miss logging for semantic scores just below threshold (debug level) to help tune threshold

### Changed

- Refactor `NewGeminiClient` to accept `apiKey` as constructor parameter instead of reading `GEMINI_API_KEY` from environment — enables multi-provider key management
- Refactor container AI wiring to use provider-based switch with split chat/embedding clients
- Merge hardcoded keyword patterns from Go source into `database/categories.yaml` — single source of truth for all keyword rules
- Remove `categorizeWithHardcodedPatterns` method from KeywordStrategy — all keyword matching now driven by YAML configuration

### Fixed

- Fix `ai.model` config key being ignored — GeminiClient now uses the configured model instead of reading `GEMINI_MODEL` env directly
- Fix `ai.timeout_seconds` config key being ignored — HTTP client timeout is now configurable instead of hardcoded to 30s
- Fix non-deterministic keyword matching — hardcoded merchant patterns used Go map iteration (random order), causing less-specific keywords to sometimes win over more-specific ones

## [1.5.1] - 2026-03-02

### Added

- Configure default output format via `CAMT_OUTPUT_FORMAT` environment variable (or `.env` file); `--format` flag still overrides when passed explicitly

## [1.5.0] - 2026-03-02

### Added

- Add `--format jumpsoft` output option to all parser commands (camt, pdf, revolut, selma, debit, revolut-investment), producing 7-column comma-delimited CSV (Date, Description, Amount, Currency, Category, Type, Notes) compatible with Jumpsoft Money import

## [1.4.0] - 2026-02-23

### Added

- Add `FolderConvert` to `cmd/common/convert.go`: modern batch path using `BatchProcessor` with formatter support for camt, debit, selma, and revolut-investment parsers
- Add unit tests for folder routing in `cmd/common/convert_test.go` (empty dir, invalid format, non-FullParser guard)
- Add SBOM generation to GoReleaser release pipeline using syft (CycloneDX JSON format, per-archive and source)

### Changed

- Change default output format from `standard` to `icompta` — iCompta-compatible semicolon-delimited output requires no `--format` flag
- `RunConvert` now logs a fatal error and exits when `--input` is a directory and `--output` is not set
- `RunConvert` delegates to `FolderConvert` (instead of `BatchConvertLegacy`) when folder input is given with `--output`
- Add `osExitFn` package variable to `cmd/common` for testable exit-code handling in `FolderConvert`
- All 6 parser commands (camt, debit, revolut, revolut-investment, selma, pdf) now accept file or folder as input automatically — no separate batch command needed (Input Auto-Detection)
- Folder input requires `--output` flag; clear error message is shown if omitted
- PDF folder mode always consolidates all PDFs into a single CSV (removed `--batch` flag)
- Non-PDF folder mode (camt, debit, revolut, revolut-investment, selma) outputs one CSV per input file using BatchProcessor with formatter support

### Removed

- Remove `batch` subcommand — all parser commands accept folder input directly via auto-detected folder mode
- Remove deprecated `BatchConvertLegacy` internal function from cmd/common
- Remove `--batch` flag from `pdf` command (folder mode now always consolidates)
- Remove `pdfBatchConvert` function from `cmd/pdf/convert.go` (superseded by consolidation-only folder mode)

## [2.3.0] - 2026-02-21

### Fixed

- Skip output file generation when 0 transactions are parsed (all parsers and modes)

## [2.2.3] - 2026-02-21

### Fixed

- Skip output file generation when 0 transactions are parsed (all parsers and modes)

## [2.2.2] - 2026-02-21

### Changed

- Simplify string normalization: replace hand-rolled ASCII fast-path with `strings.ToLower`/`strings.ToUpper`
- Make CSV writers non-mutating: copy transaction slices before modifying derived fields
- Make strategy constructors pure: `NewDirectMappingStrategy` and `NewKeywordStrategy` accept pre-loaded data instead of performing I/O
- Extract shared `RunConvert` handler and `RegisterFormatFlags` helper for CLI commands (-327 lines)
- Extract shared `ConvertToCSVDefault` into `BaseParser` for adapter DRY (-40 lines)

### Fixed

- Race condition in `MockLogger` lazy initialization using `sync.Once`

### Removed

- Delete dead `models.Parser` interface (replaced by `parser.FullParser`)
- Delete unused `TransactionParty` and `CategorizerTransaction` types from models
- Delete unused `Config` interface, `aiFactory` field, and `SetAIClientFactory` from categorizer
- Delete thin wrapper functions `ExportTransactionsToCSV` and `ExportTransactionsToCSVWithLogger`
- Delete dead `loadMappings` method from `DirectMappingStrategy`

## [2.2.1] - 2026-02-21

### Changed

- Simplify CI: merge duplicate test runs, remove Go 1.23 matrix, use `go-version-file: go.mod`
- Upgrade `actions/setup-go@v4` to `@v5` across all workflows
- Remove duplicate SBOM generation from CI (SLSA workflow handles it for releases)
- Improve test coverage from 64.3% to 70.5%

### Removed

- Dead code cleanup: remove 112+ unreachable functions detected by `deadcode` (golang.org/x/tools)
- Remove unused utility packages: `currencyutils`, `fileutils`, `validation`, `textutils`, `xmlutils`, `factory`
- Remove unused model types: `Money`, `Party` (and their tests)
- Remove `strategy_result.go` from categorizer
- Remove dead ISO20022 methods (`ParseFile`, `extractTransactions`, `entryToTransaction`, `categorizeTransactions`, `ConvertToCSV`, `CreateEmptyCSVFile`) and `concurrent_processor.go`
- Remove dead standalone parser wrappers (`Parse`, `WriteToCSV`, `ConvertToCSV`, `BatchConvert` + `*WithLogger` variants) from all parsers
- Remove dead builder methods (`WithBookkeepingNumber`, `WithAmountFromFloat`, `WithBankTxCode`, `WithFeesFromFloat`, `WithIBAN`, `Reset`, `Clone`)
- Remove dead container methods (`GetParsers`, `GetConfig`, `GetStore`, `GetAIClient`, `Close`)
- Remove dead utility functions from `dateutils`, `git`, `common`, `formatter`, `categorizer`, `parsererror`

## [2.2.0] - 2026-02-17

### Added

- Multi-arch Docker images published to `ghcr.io/fjacquet/camt-csv` on release
- Homebrew tap: `brew tap fjacquet/homebrew-tap && brew install camt-csv`

### Fixed

- Resolve all open gosec code scanning alerts (G117, G204, G702, G703, G704)
- Sanitize git ref inputs to prevent command injection (G204)

## [2.1.0] - 2026-02-17

### Added

- GoReleaser workflow for automated multi-platform releases on tag push
- `--version` flag now shows version, commit, and build date injected via ldflags
- AI categorization staging: when `--auto-learn` is off, AI suggestions are saved to `database/staging_creditors.yaml` and `database/staging_debtors.yaml` for manual review instead of being discarded
- Staging configuration: `staging.enabled`, `staging.creditors_file`, `staging.debtors_file`

### Changed

- Makefile LDFLAGS aligned with GoReleaser: `main.version`, `main.commit`, `main.date`
- Dockerfile updated with version ldflags injection and Alpine 3.21

### Removed

- Unused AI tool configs: `.specify/`, `.kiro/`, `.gemini/`, `specs/`

## [2.0.0] - 2026-02-17

### Removed

- **Deprecated Transaction methods**: `GetPayee()`, `GetPayer()`, `GetAmountAsFloat()`, `GetDebitAsFloat()`, `GetCreditAsFloat()`, `GetFeesAsFloat()`, `ToBuilder()`, `SetPayerInfo()`, `SetPayeeInfo()`, `SetAmountFromFloat()` — use `GetCounterparty()`, `*AsDecimal()` variants, and `TransactionBuilder` instead
- **Deprecated process functions**: `ProcessFileLegacy()`, `ProcessFileLegacyWithError()`, `SaveMappings()` — use `ProcessFileWithError()` and container-based categorizer
- **Deprecated root command function**: `GetConfig()` — use `GetContainer().GetConfig()`
- **Deprecated mock logger field**: `Entries` on `MockLogger` — use `GetEntries()`
- **Deprecated XPath constants**: `Camt053XPaths` var — use `DefaultCamt053XPaths()`

### Changed

- **README.md slimmed down** from ~287 lines to ~107 lines; detailed content moved to docs site
- **Documentation restructured**: 7 stale docs deleted (3 migration guides, deprecation timeline, 3 meta-docs), migration content consolidated into developer guide
- **All documentation updated** to reflect current codebase:
  - `api-specifications.md`: Corrected Transaction struct, Categorizer interface, added OutputFormatter
  - `architecture.md`: Added SemanticStrategy (4th categorization tier), Formatter system, context.Context
  - `design-principles.md`: Added Registry Pattern, updated method signatures
  - `developer-guide.md`: Fixed interface signatures, added v1.x→v2.0.0 migration guide
  - `user-guide.md`: Complete configuration reference with all flags, env vars, and YAML options
  - `testing-strategy.md`: Removed stale `SetTestCategoryStore()` refs, added DI-based testing patterns
  - `operations.md`: Removed fictional Prometheus/health check sections, updated CI/CD pipeline
  - `coding-standards.md`: Added context.Context convention, strategy pattern reference

## [1.3.0] - 2026-02-16

### Changed

- **Standard CSV Format Trimmed to 29 Columns** (Phase 10): Remove 6 redundant/dead fields from standard CSV output
  - Remove BookkeepingNumber (never populated by any parser)
  - Remove IsDebit/DebitFlag (redundant with CreditDebit field)
  - Remove Debit (derived from Amount + CreditDebit)
  - Remove Credit (derived from Amount + CreditDebit)
  - Remove Recipient (redundant with Name/PartyName)
  - Remove AmountTax (never populated by any parser)
  - Update MarshalCSV/UnmarshalCSV for 29-column format
  - Update StandardFormatter header from 35 to 29 columns
  - Fix hardcoded header in common/csv.go WriteTransactionsToCSVWithLogger

### Added

- **End-to-End Format Tests** (Phase 11): Integration tests verifying both output formats
  - TestEndToEndConversion_StandardFormat validates 29-column standard CSV output
  - TestEndToEndConversion_iComptaFormat validates 10-column semicolon-delimited output
  - Explicit 29-column assertions in TestCrossParserConsistency

## [1.2.0] - 2026-02-16

### Added

- **Output Formatter Framework** (Phase 5): Pluggable CSV output formatting with strategy pattern
  - `OutputFormatter` interface with `StandardFormatter` (29-column, comma-delimited) and `iComptaFormatter` (10-column, semicolon-delimited, dd.MM.yyyy dates)
  - `FormatterRegistry` for managing formatters by name
  - `--format` CLI flag on all parser commands (camt, pdf, revolut, selma, debit, revolut-investment)
  - `ProcessFile()` refactored to use `Parse()` + `WriteTransactionsToCSVWithFormatter` pipeline
  - DI container exposes `FormatterRegistry` for consistent formatter access

- **Product Field** (Phase 6): Transaction model expanded from 34 to 35 columns
  - New `Product` field (Current/Savings) positioned after Currency
  - Builder pattern updated with `WithProduct()` method
  - All formatters and CSV writers updated for 35-column output

- **Revolut Investment Parser Enhancements** (Phase 6): Complete transaction type coverage
  - SELL transaction support (credit/incoming money from sales)
  - CUSTODY_FEE transaction support (debit/outgoing fees with fee tracking)
  - Batch conversion mode for investment CSV files

- **Revolut Parser Field Population** (Phase 6): Full 35-field standardized output
  - All transaction fields populated via builder pattern
  - Exchange transactions preserve OriginalAmount/OriginalCurrency metadata
  - Product field populated from source data
  - REVERTED and PENDING transactions logged when skipped

- **Batch Infrastructure** (Phase 7): Universal batch processing with error reporting
  - Reusable `BatchProcessor` using composition pattern (wraps any parser)
  - `BatchManifest` with JSON serialization and semantic exit codes (0=all success, 1=partial, 2=all failed)
  - PDF parser `--batch` flag for individual file conversion mode
  - All 6 CLI commands generate `.manifest.json` and exit with semantic codes
  - Batch processing continues after individual file failures

- **AI Safety Controls** (Phase 8): Safety gates for AI categorization
  - `--auto-learn` flag controls auto-save of AI categorizations (default: OFF)
  - Gemini API rate limiting via token bucket (configurable RPM, default 10)
  - Exponential backoff with jitter for transient API failures (429, 503, timeouts)
  - Confidence metadata on all categorizations (direct=1.0, keyword=0.95, semantic=0.90, AI=0.8-0.9)
  - Pre-save audit logging with confidence scores and source strategy

### Previously added

- **PDF Directory Consolidation**: The `pdf` command now accepts a directory as input, consolidating all PDF files into a single CSV output
  - Single file mode: `camt-csv pdf -i file.pdf -o output.csv` (existing behavior)
  - Directory mode: `camt-csv pdf -i pdf_dir/ -o consolidated.csv` (new feature)
  - Automatically detects and processes all PDF files in the specified directory
  - Consolidates all transactions from multiple PDFs into a single chronologically-sorted CSV
  - Failed PDFs are skipped with warning logs (graceful degradation)
  - Context cancellation support for interrupting long operations with Ctrl+C
  - Validation flag (`--validate`) applies to each PDF file individually
  - Case-insensitive PDF file detection (.pdf, .PDF, .Pdf all supported)
  - No source file metadata in output - pure transaction data for clean consolidation

- **Development Infrastructure**:

  - `CLAUDE.md` - AI-assisted development guidance with coding principles (KISS, DRY, FP)
  - `Dockerfile` - Multi-stage Alpine container build for containerized deployments
  - `Makefile` - Development commands (build, test, lint, coverage, security)
  - `codecov.yml` - Code coverage configuration and thresholds
  - `plan.md` - Senior architect review with action plan and production readiness checklist

- **Documentation**:

  - CAMT.053 ISO 20022 format documentation in CLAUDE.md
  - Coding principles: KISS, DRY, Functional Programming guidelines
  - Dependency injection patterns and interface design guidelines

- **Category YAML Backup System**: Automatic timestamped backups of category mapping files before auto-learn overwrites
  - Backup enabled by default (`backup.enabled: true` in config)
  - Configurable backup directory (defaults to same directory as original file)
  - Configurable timestamp format (default: `YYYYMMDD_HHMMSS`)
  - Atomic behavior: failed backup prevents save, protecting original file
  - Supports both creditor and debtor mapping files

- **Test Coverage Improvements**:
  - Add tests for `cmd/batch` package
  - Add tests for `cmd/common` package with mock parser implementation
  - Add tests for `internal/fileutils` package
  - Add tests for `internal/textutils` package
  - Add tests for `internal/validation` package
  - Add nil container error verification tests for camt, debit, and pdf commands
  - Add 8 concurrent processing edge case tests: context cancellation (before, during, inflight), race conditions, partial result data integrity
  - Add 14 PDF Viseca format detection edge case tests: partial markers, false positives, ambiguous formats
  - Add 20+ error message validation tests across all parsers (CAMT, Debit, Revolut, Selma, PDF) verifying file path and field context
  - Add 5 category backup tests: backup creation, custom location, failure prevention, disabled mode, multiple timestamps
  - Add `MockLogger.VerifyFatalLog()` and `VerifyFatalLogWithDebug()` helper methods for test verification

### Removed

- **Deprecated Config Functions**: Remove `LoadEnv()`, `GetEnv()`, `MustGetEnv()`, `GetGeminiAPIKey()`, `ConfigureLogging()`, `InitializeGlobalConfig()` from `internal/config/config.go`; all configuration now flows through Viper/Container
- **Global Mutable State**: Remove `Logger`, `globalConfig`, and `sync.Once` globals from config package; all state flows through DI container
- **Fallback Categorizer Creation**: Remove silent fallback in `PersistentPostRun` that bypassed dependency injection; nil container now logs warning and returns early

### Security

- **No Credential Logging**: API key values never appear in log output at any level; only presence/absence is logged
- **Secure Temp Files**: All temporary files use `os.CreateTemp()` with random naming; no predictable temp file paths
- **File Permission Standardization**: Non-secret files (YAML category mappings, CSV output) use 0644; secrets use 0600; directories use 0750

### Changed

- **PDF Parser Temp File Consolidation**: Replace individual temp file with single temp directory (`os.MkdirTemp`) for all PDF processing; cleanup uses single `os.RemoveAll` call
- **PDF Parser ExtractText Optimization**: Eliminate duplicate `ExtractText` call (was called twice: once for validation, once for extraction)
- **Categorize Command Init**: Replace `panic(err)` with graceful error handling; Cobra framework handles missing required flags at runtime

### Fixed

- **PDF Debug File Leak**: Remove `debug_pdf_extract.txt` file that accumulated in working directory after PDF parsing
- **PDF Context Propagation**: `Parse()` and `ParseWithExtractor()` now accept and propagate `context.Context` instead of discarding it for `context.Background()`
- **PDF Temp File Cleanup**: Consolidate two separate defer blocks into single close-then-remove defer for correct cleanup ordering
- **MockLogger State Isolation**: `WithError()` and `WithFields()` now create properly isolated instances using shared pointer pattern; tests can verify specific log messages at correct levels
- **Context Propagation**: Fix context propagation throughout application for proper cancellation support
  - CLI commands now extract context from `cmd.Context()` and propagate through all layers
  - Parser interfaces now accept `context.Context` parameter for cancellation and timeout support
  - `TransactionCategorizer.Categorize()` now accepts `context.Context` for AI operations
  - `ConcurrentProcessor` properly handles context cancellation with partial result returns
  - Fix index out of range panic in `ConcurrentProcessor.processConcurrent()` when context cancelled
  - Add context cancellation tests for sequential and concurrent processing paths
  - Enables graceful shutdown with Ctrl+C in batch operations
- **Race Condition in DirectMappingStrategy**: Fix race condition in `ReloadMappings()` method
  - Build new mappings outside lock to eliminate vulnerability window
  - Atomic pointer swap ensures readers never see empty maps during reload
  - Add concurrent test verifying no race conditions with `-race` detector
  - All tests pass with race detector: `make test-race` clean
- **Batch Command Categorization**: Fix batch command not categorizing transactions
  - Batch command now uses DI container instead of factory directly
  - Transactions are now properly categorized using all 3 tiers (direct mapping, keyword, AI)

### Changed

- **BREAKING: Parser Interfaces**: Add `context.Context` parameter to all parser methods
  - `Parser.Parse()` now requires `context.Context` as first parameter
  - `CSVConverter.ConvertToCSV()` now requires `context.Context` as first parameter
  - `BatchConverter.BatchConvert()` now requires `context.Context` as first parameter
  - Custom parser implementations must be updated to accept context
- **BREAKING: TransactionCategorizer Interface**: Add `context.Context` parameter to categorization
  - `TransactionCategorizer.Categorize()` now requires `context.Context` as first parameter
  - Enables proper cancellation propagation through AI categorization calls
- **BatchConverter Interface**: Add `BatchConverter` interface to `parser.FullParser`
  - Follows Interface Segregation Principle (ISP)
  - Enables batch conversion through the DI container
- Update `CLAUDE.md` to reflect refactored parser interface (segregated interfaces, new factory location)
- Update dependencies: cobra v1.10.2, golang.org/x/net v0.47.0, golang.org/x/sys v0.38.0, golang.org/x/text v0.31.0
- **Type-safe Categorizer Interface**: Replace `interface{}` with `models.TransactionCategorizer` for compile-time type safety
  - Add `TransactionCategorizer` interface to models package
  - Update `CategorizerConfigurable` interface to use type-safe signature
  - Modify `Categorize` method to include auto-learning functionality
- **Immutable Container**: Make `Container` struct fields private for immutability
  - All fields now accessed through getter methods only
  - Add `GetParsers()` method returning a copy of the parser map
  - Prevents accidental modification after initialization

### Deprecated

- **Legacy Configuration Functions** (`internal/config/config.go`):
  - `LoadEnv()` - Use `InitializeConfig()` instead
  - `GetEnv()` - Use `Config` struct fields instead
  - `MustGetEnv()` - Use `Config` struct with validation instead
  - `GetGeminiAPIKey()` - Use `Config.AI.APIKey` instead
  - `ConfigureLogging()` - Use `ConfigureLoggingFromConfig()` instead
  - `InitializeGlobalConfig()` - Use `InitializeConfig()` with DI container instead
  - Global `Logger` variable - Use `container.GetLogger()` instead
  - All deprecated functions will be removed in v3.0.0

### Fixed

- Remove redundant `config.LoadEnv()` call in `cmd/categorize/categorize.go`
- Fix unchecked `file.Close()` return values in `internal/fileutils/fileutils_test.go`
- Fix SLSA workflow: update Go version to 1.24, upgrade to slsa-github-generator v2.0.0
- Add missing `.slsa-goreleaser.yml` configuration for SLSA provenance builds

## [2.0.0] - 2025-11-02

### Added

- **Dependency Injection Architecture**: Complete refactoring to use dependency injection pattern

  - New `Container` type for managing all application dependencies
  - Elimination of global mutable state for better testability
  - All parsers now receive dependencies through constructors

- **Interface Segregation for Parsers**:

  - Segregated parser interfaces (`Parser`, `Validator`, `CSVConverter`, `LoggerConfigurable`)
  - `BaseParser` foundation providing common functionality to all parsers
  - Composition-based architecture eliminating code duplication

- **Framework-Agnostic Logging**:

  - New `logging.Logger` interface for structured logging abstraction
  - `LogrusAdapter` implementation with dependency injection support
  - Structured logging with `Field` type for key-value pairs

- **Transaction Builder Pattern**:

  - Fluent API for constructing complex transactions with validation
  - Type-safe transaction creation with sensible defaults
  - Automatic field population and validation at build time

- **Strategy Pattern for Categorization**:

  - Modular categorization strategies (`DirectMappingStrategy`, `KeywordStrategy`, `AIStrategy`)
  - Priority-based strategy execution with independent testing
  - Extensible architecture for adding new categorization methods

- **Comprehensive Error Handling**:

  - Custom error types (`ParseError`, `ValidationError`, `CategorizationError`, `DataExtractionError`)
  - Detailed error context with parser, field, and value information
  - Proper error wrapping with `fmt.Errorf` and `%w` verb

- **Performance Optimizations**:

  - String operations optimization with `strings.Builder` and pre-allocation
  - Lazy initialization for expensive resources (AI client)
  - Pre-allocated slices and maps with capacity hints

- **Constants-Based Design**:

  - Comprehensive constants in `internal/models/constants.go`
  - Elimination of magic strings and numbers throughout codebase
  - Type-safe transaction directions and status values

- **Enhanced Documentation**:
  - Comprehensive architecture documentation
  - Developer guide with patterns and best practices
  - Migration guide for upgrading from v1.x
  - Godoc comments for all public APIs

### Changed

- **File Naming Convention**: `debitors.yaml` renamed to `debtors.yaml` for standard English spelling
- **Configuration Structure**: Hierarchical YAML structure with nested sections (`log`, `csv`, `ai`)
- **Date Handling**: Internal use of `time.Time` instead of strings with proper CSV marshaling
- **Parser Architecture**: All parsers now embed `BaseParser` and use dependency injection
- **Error Messages**: More detailed and structured error information with custom types

### Removed

- **Global Singleton Functions** (BREAKING CHANGES):

  - `categorizer.GetDefaultCategorizer()` - Use `container.NewContainer()` and access `Categorizer`
  - `categorizer.CategorizeTransaction()` - Use `categorizer.Categorize()` with context
  - `categorizer.UpdateDebitorCategory()` - Use `categorizer.UpdateDebtorMapping()`
  - `categorizer.UpdateCreditorCategory()` - Use `categorizer.UpdateCreditorMapping()`
  - `config.GetGlobalConfig()` - Use `config.LoadConfig()` with dependency injection
  - `config.GetCSVDelimiter()` - Access through configuration object
  - `config.GetLogLevel()` - Access through configuration object
  - `config.IsAIEnabled()` - Access through configuration object
  - `factory.GetParser()` - Use `factory.GetParserWithLogger()` or container
  - `logging.GetLogger()` - Use `logging.NewLogrusAdapter()` with dependency injection

- **Deprecated Methods** (BREAKING CHANGES):

  - `CategoryStore.LoadDebitorMappings()` - Use `LoadDebtorMappings()`
  - `CategoryStore.SaveDebitorMappings()` - Use `SaveDebtorMappings()`
  - `DirectMappingStrategy.UpdateDebitorMapping()` - Use `UpdateDebtorMapping()`
  - `Transaction.GetAmountAsFloat()` - Use `Transaction.Amount.Float64()` or decimal operations
  - `Transaction.GetPayee()` - Access `Transaction.Payee` field directly
  - `Transaction.GetPayer()` - Access `Transaction.Payer` field directly
  - Legacy transaction conversion methods - Use `TransactionBuilder` for new transactions

- **Internal Deprecated Methods**:
  - `Categorizer.categorizeWithGemini()` - Replaced by `AIStrategy`

### Deprecation Timeline

See [DEPRECATION_TIMELINE.md](docs/DEPRECATION_TIMELINE.md) for complete deprecation schedule and migration guidance.

**Current Status (v2.0.0):**

- ✅ Global singleton functions removed
- ⚠️ Transaction backward compatibility methods deprecated (removal in v3.0.0)
- ✅ New dependency injection architecture available
- ✅ TransactionBuilder pattern available
  - `Categorizer.categorizeByCreditorMapping()` - Replaced by `DirectMappingStrategy`
  - `Categorizer.categorizeByDebitorMapping()` - Replaced by `DirectMappingStrategy`
  - `Categorizer.categorizeLocallyByKeywords()` - Replaced by `KeywordStrategy`

### Migration Guide

#### Configuration Migration

**Old configuration** (`~/.camt-csv/config.yaml`):

```yaml
log_level: "info"
csv_delimiter: ","
ai_enabled: true
```

**New configuration**:

```yaml
log:
  level: "info"
  format: "text"
csv:
  delimiter: ","
ai:
  enabled: true
  model: "gemini-2.0-flash"
```

#### Code Migration

**Old code**:

```go
// Global singleton usage (removed)
categorizer := categorizer.GetDefaultCategorizer()
result := categorizer.CategorizeTransaction(tx)
```

**New code**:

```go
// Dependency injection
container, err := container.NewContainer(config)
if err != nil {
    log.Fatal(err)
}
result, err := container.Categorizer.Categorize(ctx, tx)
```

#### File Migration

```bash
# Rename debtor mapping file
mv database/debitors.yaml database/debtors.yaml
```

### Security

- Improved input validation with custom error types
- Better error message sanitization
- Proper file permissions constants usage

### Performance

- Reduced memory allocations in hot paths
- Optimized string operations with pre-allocation
- Lazy initialization of expensive resources

### Testing

- Achieved 80%+ test coverage
- Mock dependencies for all external interactions
- Integration tests for end-to-end workflows
- Benchmark tests for performance-critical paths

---

## [1.x.x] - Previous Versions

See Git history for changes in previous versions.

### Breaking Changes Summary

This major version (2.0.0) removes all deprecated global singleton functions and methods that were marked for removal. The new architecture is based on dependency injection and provides better testability, maintainability, and performance.

**Key Migration Steps:**

1. Update configuration file structure
2. Rename `debitors.yaml` to `debtors.yaml`
3. Replace global function calls with dependency injection pattern
4. Update error handling to use new custom error types
5. Use `TransactionBuilder` for creating new transactions

For detailed migration instructions, see [docs/migration-guide.md](docs/migration-guide.md).
