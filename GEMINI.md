# camt-csv Development Guidelines

Project description, commands, architecture and rules are in `CLAUDE.md`: read it first.

## Security rules for Go code

- Never ignore a returned error (G104).
- Create directories with `0750` or less (G301) and files with `0600` by default (G306).
- Never trust a file path from user input or configuration: resolve it and check it stays inside the intended directory (G304).
- Never build a command line by concatenation: pass the arguments separately to `exec.Command` (G204).
- Never put credentials or keys in the source: read them from the environment or configuration (G101).
