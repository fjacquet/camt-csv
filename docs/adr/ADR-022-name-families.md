# ADR-022: Name Families

## Status

Accepted — 2026-12-30. Extends ADR-002 (Hybrid Categorization Approach).

## Context

The direct mappings hold one line per branch of a chain: `coop-2231 montreux`, `coop pronto 3521, montreux ch`
and so on, all with one category. Every new branch missed the direct tier, then relied on a keyword or cost
an AI request, and added one more line.

Keywords have a flaw of their own: a card payment ends with the town of the shop, so `…, zurich ch` was
filed under the insurance of that name.

## Decision

A tier between direct mapping and keywords, `FamilyStrategy`, deduces the category from the mappings:

1. a known name that is the same once the shop number, the town and the payment intermediary are left out,
   when all such names agree;
2. else the longest run of first words shared by at least three known names, 90 % of which have one category.

A run made only of articles or of one or two letters counts for nothing, nor does a name with an unknown
category (`Non Classé`, `Divers`…). The two directions stay apart. Keywords no longer read the town.

The cleaning of names (`statement.Alike`, `statement.WithoutTown`) is imported from
`github.com/fjacquet/talent`, which reads the same bank texts: one list of rules for both programs.

Note of 2 January 2027: since then the cleaning comes from `github.com/fjacquet/go-bankfiles`, package `payee`,
which talent uses too; camt-csv no longer depends on talent.

Second note of 2 January 2027: the filing by families and by words is go-bankfiles' too (`payee.Families`,
`payee.WordsOf`), with the same rules for families. For keywords, accents and signs no longer count (a sign reads
as a space), and the town at the end of a description is left out, as it already was for a party.

## Consequences

- Good: a branch never seen needs no line and no AI request.
- Good: an exception is still one exact line, which wins.
- Good: results have the source `family`, and `recategorize` treats them like keywords: they fill an empty or
  unknown category and never replace a chosen one.
- Less good: a dependency on another repository, to update for new cleaning rules.
- Less good: a name learnt during a run counts for families from the next run only.

## Alternatives Considered

- **A keyword per brand**: works, but is a list to maintain, and a brand does not always tell the category.
- **Copying the cleaning rules**: no dependency, but two lists that drift apart.
- **Shortening the mapping files**: loses which branches were seen, and exceptions with them.
