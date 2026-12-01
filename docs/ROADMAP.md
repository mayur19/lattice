# Roadmap

Milestones are ordered by dependency, not by date. Each one ends with a
measurable state of `make conformance` or `make bench`.

## M3 · Cross-table propagation (the core)

LT-401 and its follow-ups (LT-402..LT-410). **Exit:** all fixtures and all
random sequences pass on star and snowflake models; hub and chain model
kinds added to the random plan and passing.

## M1 · Storage that fits

Arena symbol tables, word-level unpacking, RLE, segments, row reordering
(LT-101..LT-115). **Exit:** M01 and M02 met on the 10M-row star model.

## M3b · Speed

Worker pool, parallel collection and propagation, caching, incremental
toggles (LT-411..LT-435, LT-801..LT-806). **Exit:** every budget in
`tests/perf/budgets.json` met with GOMAXPROCS=4.

## Associations complete

Synthetic keys, loop errors, loosely coupled tables (LT-231..LT-237).
**Exit:** model checks 3/3; new fixtures for synthetic keys pass.

## M2 · The full script language

Expressions, functions, RESIDENT, JOIN, CONCATENATE, MAPPING, variables,
control flow, snapshots, robust and parallel CSV loading
(LT-201..LT-249). **Exit:** the script corpus in `tests/scripts/` passes in
full; the 10M-row star CSVs load within budget L01.

## M4 · Aggregation

Charts and set modifiers, with a reference aggregation for differential
testing (LT-501..LT-516). **Exit:** chart suite at 100%; B12 met.

## M5 · Selection features

Locks, history, bookmarks, alternate states, selection by measure
(LT-601..LT-631).

## M6 · A usable UI

Paging, search, selection bar, virtual scrolling, charts, tables, layout,
model viewer, script editor, browser test harness and UI frame budgets
(LT-701..LT-717).

## M8 · Hardening

Fixture minimiser, fuzzing, race and soak checks, golden API responses,
documentation pass (LT-901..LT-915).
