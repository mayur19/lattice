# Roadmap

Milestones are ordered by dependency, not by date. Each one ends with a
measurable state of `make conformance` or `make bench`. Three bars run
through all of them and never move:

1. **Scale.** Every result is measured on generated models with millions of
   rows: the 10M-row star and snowflake models for everyday work, and a
   100M-row snowflake model as the final target.
2. **Correctness.** Selected, possible, alternative and excluded sets must
   match the reference implementation exactly, on hand-worked fixtures, on
   random click sequences, and (where the reference is too slow) on the
   large-model differential suite.
3. **Speed.** Every recalculation after a click finishes in under a second
   on 4 cores, with the tighter per-operation budgets in
   `tests/perf/budgets.json`.

## M3 · Cross-table propagation (the core)

LT-401..LT-408, LT-441..LT-446, LT-454..LT-456. A propagation plan
compiler, two-pass semi-joins with exact orphan and missing-key rules,
alternatives in one sweep, incremental propagation, islands and hubs.
**Exit:** all fixtures and all random sequences pass on every model kind.

## M1 · Storage that fits

LT-102..LT-115, LT-121..LT-126. Arena symbol tables, word-level unpacking,
RLE, segments, front-coded dictionaries, numeric encodings, a columnar
snapshot format loaded by memory mapping, and memory accounting.
**Exit:** M01 and M02 met on the 10M-row star model.

## M3b · Speed

LT-411..LT-435, LT-447..LT-453, LT-801..LT-806, LT-813, LT-814. Compressed
bitmaps, word-parallel kernels, a work-stealing scheduler with
deterministic results, caching, the click-storm benchmark and the
large-model differential suite. **Exit:** every 10M-row budget met with
GOMAXPROCS=4 and zero mismatches in `latconform -suite large`.

## Associations complete

LT-231..LT-236. Synthetic key tables, loop errors, loosely coupled
tables. **Exit:** model checks 3/3; new fixtures for synthetic keys pass.

## M2 · The full script language

LT-201..LT-260. Expressions on a bytecode interpreter, functions,
RESIDENT, JOIN, CONCATENATE, MAPPING, preceding loads, unpivot, interval
matching, generic loads, hierarchies, variables, control flow, snapshots,
partial reload, a date engine and a script debugger. **Exit:** the
300-script corpus passes in full; the 10M-row star CSVs load within L01.

## M4 · Aggregation

LT-501..LT-530. A columnar group-by engine across linked tables, distinct
counts, nested aggregation, calculated dimensions, the set expression
language, pivots and a differential suite against the reference
aggregation. **Exit:** aggregation suite at 100%; chart budgets met.

## M5 · Selection features and search

LT-601..LT-643. Locks, bookmarks, alternate states and comparisons
between them, selection by expression, and a global search index with
wildcard, fuzzy, range and associative search.

## M6 · A usable UI

LT-701..LT-726. Canvas list boxes with a million values, a virtual table
over 10M rows, charts with level of detail, chart selection, streaming
updates with stale-click cancellation, pivots, and the browser frame-time
harness.

## M7 · 100 million rows

LT-809..LT-812. Load, snapshot and explore the 100M-row snowflake model
within 16 GB, with p95 recalculation under one second on 4 cores.

## M8 · Hardening and serving

LT-902..LT-933. Fixtures, fuzzing, race and leak checks, golden API
responses, 100 concurrent sessions with persistence, and generators for
deep snowflakes, bridges and troublesome associations at scale.
