# Architecture

Lattice is one Go module with no dependencies outside the standard library,
plus a small TypeScript UI. This page explains how the pieces fit and where
the hard parts are.

```
             load script (.lsc)                 generator (seeded)
                    │                                   │
             internal/script                       internal/gen
         lexer → parser → executor                      │
                    └──────────────┬────────────────────┘
                                   ▼
                           internal/model
           fields + shared symbol tables, tables of packed pointers
                     (internal/value, internal/bitpack)
                                   │
                  ┌────────────────┼────────────────────┐
                  ▼                                     ▼
          internal/engine                       internal/reference
   fast propagation, bitmaps,           virtual table, full scans,
   multithreaded (in progress)          obviously correct, slow
                  │                                     │
                  └──────────────┬──────────────────────┘
                                 ▼
                       internal/conformance
          fixtures (hand-verified) · random differential · model checks
                                 │
              internal/api  ─────┴────  cmd/latconform, cmd/latbench
                   │
                 web/ (list boxes)
```

## Packages

| Package | Role | State |
|---|---|---|
| `value` | Dual text/number values, identity, ordering | done |
| `bitpack` | Fixed-width packed integer vectors | basic; word-level decoding is LT-402 |
| `bitmap` | Plain bitsets | basic; compressed bitmaps are LT-411 |
| `model` | Fields, symbol tables, tables, association checks | detection only; synthetic keys and loop errors are LT-231, LT-235 |
| `script` | Load-script lexer, parser, executor | subset (§6.11) |
| `selection` | Selection sets, states, operations | done |
| `reference` | Executable definition of §5 | done |
| `engine` | Fast state computation | single table only |
| `gen` | Seeded synthetic models | done |
| `conformance` | Suites and runner | done |
| `api` | HTTP API and static UI | basic |

## Data layout

A field owns its symbol table. Every column that carries the field stores a
bit-packed pointer per row into that table. A key field therefore has one
symbol id space across all tables that contain it, which is what makes
propagation cheap: moving a selection from table A to table B through key
k is "take the set of k-symbols present in A's active rows, then keep the
B rows whose k-symbol is in that set". Both halves are scans over packed
pointers with a symbol bitmap on the side.

Symbol tables today are a slice of `value.Value` plus a Go map. That costs
about 60–80 bytes per symbol and is the main reason the M02 memory budget
fails; LT-103 replaces it with an arena layout.

## The reference implementation

`internal/reference` materialises the virtual table of SPEC §5.3: the full
outer natural join of each group's tables. It then answers any selection by
one scan over that table, noting for every row which selections it fails.
A row that fails nothing contributes to every field's possible values; a
row that fails only field f's selection contributes to f's alternatives.

This is exponential in the worst case and slow in every case. That is the
point: there is nothing clever in it to get wrong. Keep it that way. If the
fast engine and the reference disagree, the reference is assumed right
unless a hand-worked fixture proves otherwise.

## The fast engine (target design)

For one group (a tree in the bipartite table graph):

1. **Seed.** Each table containing a selected field gets a row bitmap: rows
   whose value is selected in every selected field the table holds.
2. **Connecting subtree.** Find the minimal subtree S of the table graph that
   connects all seeded tables.
3. **Reduce inside S.** Run a semi-join reduction over S: two passes
   (leaves to root, root to leaves) along S's edges, each step converting a
   row bitmap into a symbol bitmap of the key and back. After the passes,
   a row of a table in S is active iff it takes part in some virtual row
   that satisfies all selections.
4. **Propagate outward.** For each table outside S, in BFS order from S:
   rows are active iff their key symbol is in the symbol bitmap coming from
   the neighbour nearer S. A key field's possible symbols are taken from
   the side nearer S.
5. **Collect.** For each field, the possible symbols are those present in
   the active rows of the table that decides it.
6. **Alternatives.** For each selected field f, repeat with f's selection
   removed. Most of the work is shared; caching per-seed bitmaps (LT-431)
   avoids recomputing everything per field.

Islands are processed independently. All scans split rows into blocks of
64K and run on a worker pool sized to `GOMAXPROCS`; bitmaps are merged per
block so results do not depend on the number of workers.

Why this is hard to get exactly right: orphans and dangling keys on both
sides of every key, selected-excluded values, hub keys shared by three or
more tables, and alternatives that need the reduction redone without one
field. The random differential suite exists because hand-written tests
miss these combinations.

## Load script pipeline

`script.Parse` produces a list of statements; `script.Exec` runs them
against a model under construction. The executor streams CSV rows straight
into `TableBuilder`, which interns values into the shared symbol tables.
When the script ends the model is checked (§6.6). Control flow, variables
and expressions are parsed into the same AST; the executor will grow an
expression evaluator (LT-205) and a variable store (LT-221).

## Web UI

`web/src/main.ts` fetches `/api/fields` and renders one list box per field.
Each click posts one operation to `/api/select`. The UI holds no state of
its own beyond what the last response said, so reloading the page always
shows the server's current selection.

## Testing layers

| Layer | Where | Runs in `go test` |
|---|---|---|
| Unit tests | `internal/*/..._test.go` | yes |
| Reference vs fixtures | `internal/conformance` | yes, must pass |
| Fast engine vs fixtures | `latconform` | no, scored |
| Fast engine vs reference | `latconform` | no, scored |
| Budgets | `latbench` | no, scored |
