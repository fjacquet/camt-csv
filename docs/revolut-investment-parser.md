# Revolut Investment Parser

## Overview

CAMT-CSV converts Revolut investment transaction CSV files. The library go-bankfiles reads them, and
`bankparser.Invest` writes their transactions ([ADR-023](adr/ADR-023-readers-from-go-bankfiles.md)). This parser handles the specific format used by Revolut for investment activities, which differs from the standard transaction format.

## Supported File Format

The parser supports Revolut investment CSV files with the following headers:

```csv
Date,Ticker,Type,Quantity,Price per share,Total Amount,Currency,FX Rate
```

### Field Descriptions

| Field | Description |
|-------|-------------|
| Date | Transaction date in ISO format (e.g., 2025-05-30T10:31:02.786456Z) |
| Ticker | Investment ticker symbol (e.g., AAPL, VUAA) |
| Type | Transaction type (e.g., BUY - MARKET, DIVIDEND, CASH TOP-UP) |
| Quantity | Number of shares for buy/sell transactions |
| Price per share | Price per share in the transaction currency |
| Total Amount | Total transaction amount including fees |
| Currency | Transaction currency (e.g., USD, EUR) |
| FX Rate | Foreign exchange rate for currency conversion |

## Transaction Types

1. **BUY - ...**: purchase of shares
2. **SELL - ...**: sale of shares
3. **DIVIDEND**: dividend payments received
4. **CASH TOP-UP**, **CASH WITHDRAWAL**: money paid in or out
5. **CUSTODY FEE**, **CUSTODY_FEE**, **ROBO MANAGEMENT FEE**: fees

A row is rejected, with its line and reason, when its kind is not one of these, its amount or date cannot be read, its
amount is in another currency than the row, a trade, dividend or top-up is negative, or a trade has no quantity. The
command then ends with status 1. A price that cannot be read is left empty; an unreadable rate is written as 1.

## Data Mapping

The parser maps Revolut investment CSV fields to the standard transaction model as follows:

| Revolut Investment Field | Standard Transaction Field | Notes |
|--------------------------|----------------------------|-------|
| Date | Date, ValueDate | The instant in UTC, written DD.MM.YYYY |
| Ticker | Investment, Fund | Investment ticker symbol |
| Type | Type, InvestmentType | BUY/SELL/DIVIDEND |
| Quantity | NumberOfShares | For buy/sell transactions |
| Price per share | AmountExclTax | Price per share |
| Total Amount | Amount | Total transaction amount |
| Currency | Currency, OriginalCurrency | Transaction currency |
| FX Rate | ExchangeRate | Foreign exchange rate |

## Command Line Usage

The Revolut Investment parser is accessible through `convert --from`, which
pins the parser instead of relying on format auto-detection:

```bash
./camt-csv convert --from revolut-investment -i input-file.csv -o output-file.csv
```

### Options

- `-i, --input string`: Path to the input Revolut investment CSV file
- `-o, --output string`: Path to the output standardized CSV file
- `-v, --validate`: Validate the input file format without processing
- `--from revolut-investment`: Pin the parser, bypassing auto-detection

### Examples

```bash
# Convert a Revolut investment CSV file
./camt-csv convert --from revolut-investment -i revolut-investments.csv -o transactions.csv

# Validate a Revolut investment CSV file format
./camt-csv convert --from revolut-investment -i revolut-investments.csv -v
```

## Implementation Details

The format is read by go-bankfiles (`statement`), and converted by `Invest` in `internal/bankparser/invest.go`.
`internal/container/container.go` registers it under `--from revolut-investment`.

### Categorization

Investment transactions are categorized using the existing hybrid approach:

1. Direct mapping from YAML databases (`creditors.yaml`, `debtors.yaml`)
2. Keyword matching from `categories.yaml`
3. AI fallback using Google Gemini API (when enabled)

Common investment-related categories include:

- "Investments" for BUY/SELL transactions
- "Dividends" for dividend payments
- "Transfers" for cash top-ups

## Testing

`internal/bankparser/invest_test.go`, on made-up rows, and `internal/integration/testdata/revolut_invest.csv`.
