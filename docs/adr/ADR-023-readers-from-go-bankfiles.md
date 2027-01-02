# ADR-023: The Readers of Bank Files Come from go-bankfiles

## Status

Accepted — 2027-01-02. Extends ADR-001 (Parser Interface Standardization), supersedes the package of ADR-005.

## Context

camt-csv and [talent](https://github.com/fjacquet/talent) read the same bank files, each with readers of its own. A
fault found by one program stayed in the other, and the two did not apply the same rules. The readers of camt-csv also
skipped rows, or wrote a guessed value, without a word.

## Decision

[go-bankfiles](https://github.com/fjacquet/go-bankfiles) reads the files and camt-csv chooses what to write. Its
package `statement` replaces the nine readers of CAMT.053, Viseca, Revolut, Selma, Revolut Invest, Revolut Crypto,
Visa Debit, the XLSX of Crédit Agricole and Lendosphere, and PDF (Viseca, Reka and other banks).

- `internal/bankparser` holds one `Adapter`, which implements `parser.FullParser`, and one `Converter` per format, which
  turns a row of the library into transactions. Visa Debit is a CSV read through a column mapping.
- The first bytes of an XLSX do not say which bank it is of: to recognize Crédit Agricole or Lendosphere, the adapter
  reads the whole workbook. A workbook of another bank is refused as an unrecognized file.
- camt-csv keeps what it chooses: the categories of Lendosphere, by the kind of row, and the log of the balances of
  each account of Crédit Agricole.
- `Parse` returns `parser.Parsed`: the transactions, and the rows that could not be read.
- A rejected row is named by its line and reason, never by its content. The CSV holds the other rows and the command
  ends with status 1. A folder lists them under `rejected` in its manifest; with no transaction at all it ends with
  status 2.
- A row that is deliberately not written is counted in the log, by reason: `card settlement` (Viseca), `not completed`
  (Revolut), `staking` (crypto), `no date` (CAMT.053) and `amount zero`.
- A fault of reading, naming or filing is fixed in the library, with a test.

- Of a PDF, `parser.Parsed` also says whether the rows are proven, whether their reading is a guess, and each total or
  balance that does not agree. An unproven file is written, warned about, named in the manifest and ends with status 1.
  A guess invites to open an issue with the name of the bank, and never to attach a real statement.
- The text of a PDF comes from [go-pdf](https://github.com/fjacquet/go-pdf), through the library: no subprocess.

What stays here: the categorizer, the formatters, iCompta, the AI and the batch.

## Accepted differences of output

| Format | Before | Now |
|---|---|---|
| Every format | a row that cannot be read is skipped, guessed, or fails the file | rejected with its line and reason, status 1 |
| Every format | any size | a file above 10 MB or 5,000 rows is refused |
| PDF | `pdftotext` | go-pdf; above 50 pages refused; encrypted or unreliable text refused |
| PDF | no total checked | unproven, or a total that disagrees: warned, in the manifest, status 1 |
| Reka | a balance that does not follow: file refused | rows written, gap reported |
| Viseca PDF | recognised by a card name | by the heading of its table |
| PDF of another bank | amount taken from the date | the only amount after the date; rejected when it is not clear which number it is |
| PDF of another bank | payee and description with date and amount; money in has no name | without them; named |
| PDF of another bank | the second of two equal payments dropped; rows sorted by date | both kept, in the order of the document |
| PDF of another bank | always CHF; direction from words | the currency printed; a minus sign means money out |
| PDF of another bank | no or uncertain amount, impossible date: a made-up value | rejected: an amount is never guessed, so a row where it is not clear which number is the amount is rejected |
| PDF of another bank | no payment: empty result | error |
| CAMT.053 | money out with no payment method names the debtor | names the creditor |
| CAMT.053 | `PartyIBAN` may be the customer's own | that of the other party, or empty |
| CAMT.053 | an entry without status has none (`cleared` in iCompta) | `PDNG` (`pending`) |
| CAMT.053 | status and party of version 001.08 not read | read |
| CAMT.053 | a date with a time or zone, or a value date only: entry skipped | written |
| CAMT.053 | a grouped entry takes the name, IBAN, message and reference of its last payment | only what all share |
| CAMT.053 | only the last line of a message | the whole message |
| CAMT.053 | unreadable amount, direction, date, original amount or rate, or another currency than the account | rejected |
| CAMT.053 | a document type, or any other encoding | refused; UTF-8, ISO-8859-1 and -15, Windows-1252 and US-ASCII are read |
| Viseca | a row without `ValutaDate` dropped | written, dated by its operation |
| Viseca | an unreadable rate or original amount: written without it | rejected |
| Viseca | an empty `Details`: empty description | the merchant |
| Revolut | a pocket transfer renamed | named as in the file |
| Revolut | products as written, some French kinds left in French | products in capitals, kinds in English |
| Revolut | an unreadable fee: no fee; an unreadable balance; an empty description: row dropped | rejected; rejected; written |
| Revolut | an exchange of an English export has no original amount | it has one |
| Revolut | the order of the rows of one day in a folder | may differ |
| Invest | a sale of 1,000 or more dropped, a fee read as zero | written |
| Invest | unknown kind, negative amount, missing quantity, other currency: guessed or dropped | rejected |
| Invest | an unreadable price: row dropped | written without price |
| Invest | a negative custody fee: negative `Fees` | positive `Fees` |
| Invest, Crypto | a file with a header only: error | no rows, no error |
| Invest, Crypto | ticker or symbol as written | in capitals |
| Crypto | a sale is money out, without its fees | money in, with `Fees` |
| Crypto | staking is money out | left out |
| Crypto | unknown kind, unreadable cell, fee in another currency, reward of no coins: guessed or dropped | rejected |
| Crypto | an amount with a no-break space: row dropped | read |
| Crypto | a purchase of no value with a fee dropped | the fee alone, money out |
| Selma | a duty without its trade dropped | a row of its own |
| Selma | of several duties of a day, the last one on every trade | each with its trade, by day, security and shares, then by legal rate; summed in `Fees` |
| Selma | unknown kind, no valid ISIN, unreadable or negative shares, a trade without shares or amount, ragged row: guessed or dropped | rejected |
| Selma | thousands apart or a date with a time: zero shares or row dropped | read |
| Visa Debit | an empty or unreadable date or amount, an unknown currency: skipped, or the date of the day | rejected |
| Visa Debit | each row read on its own | one date format and amount writing per file |
| Visa Debit | currency code inside the amount accepted, any encoding of a cell | rejected; the file must be UTF-8 |
| Visa Debit | cells and currency as written, a separator before three digits read as decimals | trimmed, in capitals, thousands |
| Visa Debit | a row with more cells or a bad quote fails the file | the other rows are written |
| Visa Debit | `--from debit` on another file: no rows | error |
| Crédit Agricole | a credit written with a minus sign: written as money in | rejected |
| Crédit Agricole | an operation of amount zero: the file refused | left out, counted |
| Crédit Agricole, Lendosphere | an unreadable or unknown row: the file refused, or the row skipped | rejected, the others written |
| Crédit Agricole | the opening balance of an account logged, whatever was read | not logged for an account with a rejected row |
| Lendosphere | a balance computed from the rows and logged | not logged |
| Viseca PDF | an unreadable rate, fee or original amount: written without it | rejected |
| Viseca PDF | always CHF | the currency that is printed; none printed: rows rejected |
| Reka | direction from the balance, guessed from words for the first row | from the column, Débit or Crédit |

The [change log](https://github.com/fjacquet/camt-csv/blob/main/CHANGELOG.md) says each of them in full.

## Consequences

- Good: a fault is fixed once, and both programs apply the same rules.
- Good: nothing is skipped or guessed in silence.
- Good for iCompta: `BookkeepingNumber`, by which it recognises a line, never changes.
  `internal/integration/testdata/numbers.txt` holds those of every fixture, and `testdata/outputs` what is written.
- Less good: a new column or a new cell format needs a release of the library, then an update here.
- Less good: a script that expects status 0 now gets 1 for a file with a row that cannot be read.

## Alternatives Considered

- **Keeping the readers here**: two readers of one format drift apart.
- **The library returns camt-csv's `Transaction`**: brings the needs of iCompta into talent.
