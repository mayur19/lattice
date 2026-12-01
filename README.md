# Lattice

Lattice is an associative analytics engine. You load a handful of tables,
it links them by field name, and then you explore by clicking. Pick a
value in any field and every other field, in every table, instantly shows
which of its values are still associated with what you picked (white),
which are not (grey), and which you could switch to (light grey). No
queries, no fixed drill paths.

It is written in Go with nothing but the standard library, keeps all data
in memory in compressed form, and comes with its own load-script language
and a small web UI.

> **Status: early.** The foundations are in place: the data model with
> shared symbol tables and bit-packed columns, a subset of the load-script
> language, single-table selection, a seeded data generator, and a slow but
> obviously correct reference implementation of the selection rules. The
> fast engine does not yet propagate selections between tables, which is
> the core of the whole thing. The work is broken down into 140 tasks in
> [`docs/TASKS.md`](docs/TASKS.md).

## Why

Most analytics tools make you decide the question before you ask it: write
a query, build a drill path, define a cube. The associative approach turns
that around. The model is just your tables; the questions are clicks. The
hard part moves into the engine, which has to recompute the state of
millions of values across a whole table graph in well under a second, and
get every edge case exactly right: orphans, dangling keys, values excluded
by one field but not another.

Lattice is an attempt to build that engine in the open, with the rules
written down precisely and checked by machine.

## How selection works

The precise rules are in [SPEC §5](docs/SPEC.md#5-selection-semantics). In
short, a group of linked tables stands for one virtual table: the full
outer join of all of them along their shared fields. A value is
**possible** if it occurs in a virtual row that satisfies every selection.
For a field that has a selection, values that would be possible without
that field's own selection are **alternative**. Selected values that the
other selections rule out are **selected-excluded**. Everything else is
**excluded**.

The reference implementation in `internal/reference` does exactly that,
literally: it builds the virtual table and scans it. It is far too slow for
real data, and that is fine: its only job is to be right. The fast engine
in `internal/engine` has to give the same answers without ever building
the virtual table.

## Quick start

You need Go 1.21 or newer. The UI also needs Node and npm.

```sh
make check          # format check, vet, unit tests
make conformance    # score the fast engine against fixtures and the reference
make bench-small    # performance budgets on 1M generated rows
make bench          # the real budgets, on 10M generated rows

make web            # build the UI once (installs TypeScript)
make serve          # generated single-table model on http://127.0.0.1:8080
make serve-ref      # small star model answered by the reference implementation
```

To load your own data, write a load script:

```
// sales.lsc
Customers:
LOAD CustomerID, Name AS Customer, Country
FROM 'customers.csv' (csv, header);

Orders:
LOAD * FROM 'orders.csv' WHERE Amount > 0;

Regions:
LOAD * INLINE [
Country, Region
NL, Europe
JP, Asia
];
```

and run `go run ./cmd/lattice -script sales.lsc`. `go run ./cmd/latgen
-kind star -rows 1000000 -out data/star` writes a generated model as CSV
files with a matching `load.lsc`.

## Where things stand

| Area | Piece | Status |
|---|---|---|
| Data model | Dual values, shared symbol tables, bit-packed pointers | Done |
| | Arena symbol tables, RLE, row reordering, snapshots | Pending (LT-103, LT-111..LT-115, LT-241..LT-244) |
| Associations | Same-name linking, loop and synthetic-key detection | Done |
| | Synthetic key tables, loop errors, loosely coupled tables | Pending (LT-231..LT-236) |
| Load script | LOAD from CSV and INLINE, renaming, WHERE, comments, labels | Done |
| | Expressions, RESIDENT, JOIN, CONCATENATE, MAPPING, variables, control flow | Pending (LT-204..LT-229) |
| Selection | Reference implementation of every state and operation | Done |
| | Fast engine: no selection, single table | Done |
| | Fast engine: propagation across tables | Pending (LT-401..LT-435) |
| | Locks, bookmarks, alternate states, search | Pending (LT-601..LT-631, LT-702) |
| Aggregation | Charts, set modifiers | Pending (LT-501..LT-516) |
| UI | List boxes, colours, click and ctrl-click | Done |
| | Charts, tables, selection bar, virtual scrolling, browser tests | Pending (LT-701..LT-717) |

### Conformance today

```
fixtures      8 / 26     hand-verified steps; the reference passes all 26
random       20 / 60     random sequences, fast engine vs reference
model         0 / 3      synthetic keys and loop errors
```

### Budgets today (10M rows, `make bench`)

1 of 12 met. The single-table recalculations take about 95 ms against a
40 ms budget, every cross-table budget is blocked on LT-401, and memory is
10.5 packed bytes per fact row against a target of 6. The full table is in
[`tests/perf/budgets.json`](tests/perf/budgets.json); the headline bar is
that every recalculation on the 10M-row star and snowflake models finishes
within its budget, 700 ms at most, on 4 cores.

## Layout

```
cmd/lattice       server: loads a script or generated model, serves the UI
cmd/latgen        writes generated models as CSV plus a load script
cmd/latconform    conformance runner
cmd/latbench      performance budgets
internal/value    dual text/number values
internal/bitpack  packed pointer vectors
internal/bitmap   bitsets
internal/model    fields, symbol tables, tables, association checks
internal/script   load-script lexer, parser, executor
internal/selection selection sets, states, operations
internal/reference the executable definition of the selection rules
internal/engine   the fast engine
internal/gen      seeded synthetic models
internal/conformance suites and runner
internal/api      HTTP API
web/              TypeScript UI
tests/fixtures    hand-verified selection fixtures
tests/perf        performance budgets
docs/             SPEC, ARCHITECTURE, ROADMAP, TASKS
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). The short version: pick a task,
read the SPEC sections it cites, make `make check` pass, and say in the
pull request what changed in `make conformance` and `make bench`.

## Licence

MIT. See [LICENSE](LICENSE).
