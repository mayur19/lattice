# Tasks

Every piece of remaining work, as numbered tasks. Stubs in the code name these IDs, so `grep -rn LT-401` finds both the stub and the task, and `latconform` lists which tasks block the most failing cases.

**Sizes** are relative: **S** is a focused change in one package, **M** touches a few files with new tests, **L** is a feature in its own right, **XL** is a subsystem. **Done when** is the bar; **Proved by** names the test or tool that shows it.

There are 170 tasks: 5 S, 94 M, 61 L, 10 XL.

Three bars apply to every task that touches the engine: results are measured on generated models with millions of rows (10M rows everyday, 100M rows at the end); selected, possible, alternative and excluded sets must match the reference implementation exactly; and every recalculation must finish in under a second on 4 cores, within the tighter budgets in `tests/perf/budgets.json`. A task is not done if it moves any of these backwards.

Already done (the starting point): value parsing and identity, bit-packed columns, shared symbol tables, the load-script subset of SPEC §6.11, single-table selection states, loop and synthetic-key detection, the generator, the reference implementation, the conformance and benchmark tools, the HTTP API and the list-box UI.


## M1 · Values and storage

Symbol tables, packed columns and compression.


### LT-102 · Numeric display formats

- **Size:** M · **Depends on:** — · **Spec:** §3.2.2
- **Scope:** Keep the loaded text for display but allow a field-level number format (thousands separator, fixed decimals) that the API applies. Identity stays numeric.
- **Also covers:** Dual value edge cases — Settle the corner cases of number recognition: exponent without digits (`1e`), trailing dot (`5.`), negative zero, very long digit strings, numbers beyond float64 precision (keep text, compare numerically).
- **Done when:** `GET /api/fields` shows formatted text when a format is set; selection by either form works. Every case in a new table-driven test has a documented outcome and matches §3.2.
- **Proved by:** `TestNumberFormat` in `internal/api`.

### LT-103 · Arena symbol tables

- **Size:** L · **Depends on:** — · **Spec:** §7.2
- **Scope:** Replace `[]value.Value` plus `map[string]uint32` with a text byte arena, offset array, float64 array, flags bitmap and an open-addressing hash index keyed by symbol identity without allocating key strings.
- **Done when:** Heap per symbol drops below 24 bytes on a 1M-symbol field; all tests pass unchanged.
- **Proved by:** `BenchmarkIntern`, `TestSymbolTableEquivalence` (random values vs the old map).

### LT-104 · Symbol sort order index

- **Size:** M · **Depends on:** LT-103 · **Spec:** §3.2.4
- **Scope:** Maintain a display-order permutation per field, built lazily and invalidated on growth, so the API and charts do not sort per request.
- **Done when:** API responses come out in §3.2.4 order without sorting in the handler.
- **Proved by:** `TestDisplayOrder` with mixed numbers and texts.

### LT-105 · Word-level bit unpacking

- **Size:** M · **Depends on:** — · **Spec:** §7.1
- **Scope:** Decode 64 rows at a time from packed words without per-element shifts and branches; specialise widths 1, 2, 4, 8, 16, 32.
- **Done when:** `Unpack` is at least 4x faster than per-element `Get` on 10M rows for every width 1..24.
- **Proved by:** `BenchmarkUnpack` and `TestUnpackAllWidths`.

### LT-106 · Packed vector builder without temporary ids

- **Size:** M · **Depends on:** LT-103 · **Spec:** §7.1
- **Scope:** Build packed columns while loading instead of collecting `[]uint32` per column first; widen in place when a field grows.
- **Done when:** Peak heap while generating the 10M-row star model drops by at least 40%.
- **Proved by:** `TestBuilderWidening`, heap figure printed by `latbench`.

### LT-107 · Column statistics

- **Size:** M · **Depends on:** — · **Spec:** §7.3
- **Scope:** Per column: distinct count actually used, min/max symbol, run count. Computed at Finish.
- **Done when:** Statistics available on `model.Column` and shown by `GET /api/model`.
- **Proved by:** `TestColumnStats`.

### LT-111 · Run-length encoded columns

- **Size:** L · **Depends on:** LT-107 · **Spec:** §7.3
- **Scope:** Add an RLE column representation chosen when runs average 8 or more rows. Support random access by binary search over run starts and block decoding.
- **Also covers:** Compressed size reporting — Report packed, RLE and symbol bytes per table and field in `latbench -v` and `GET /api/model`.
- **Done when:** Columns choose RLE automatically; all conformance results unchanged. Numbers add up to the M01 metric.
- **Proved by:** `TestRLERandomAccess`, `TestRLEBlockDecode`.

### LT-112 · Column interface

- **Size:** M · **Depends on:** LT-111 · **Spec:** §7.3
- **Scope:** Introduce a column interface (`Get`, `Unpack`, `Bytes`, `Runs`) so the engine is written once for packed and RLE columns.
- **Done when:** Engine and reference compile only against the interface.
- **Proved by:** Existing suites.

### LT-113 · Load-time row reordering

- **Size:** L · **Depends on:** LT-111 · **Spec:** §7.3
- **Scope:** Optionally sort a table's rows by its lowest-cardinality fields to lengthen runs. Row order must not affect any state or aggregation.
- **Done when:** M01 improves by at least 30% on the star model; conformance unchanged.
- **Proved by:** `TestReorderInvariance` (states equal with and without reordering).

### LT-115 · Segmented columns

- **Size:** L · **Depends on:** LT-112 · **Spec:** §7.3
- **Scope:** Split columns into segments of 1M rows, each with its own encoding, so encoding choice adapts to data and scans parallelise naturally.
- **Done when:** Segment size configurable; results identical for any segment size.
- **Proved by:** `TestSegmentSizeInvariance`.

### LT-121 · Columnar snapshot format

- **Size:** L · **Depends on:** LT-103, LT-111 · **Spec:** §7.4
- **Scope:** Design and write a versioned, page-aligned on-disk format holding symbol tables, packed columns, RLE runs and table metadata, with per-section checksums and a footer index so any column can be located without reading the rest.
- **Done when:** A 10M-row star model round-trips through the format with identical symbols, pointers and conformance results; the layout is documented byte by byte in SPEC §7.4.
- **Proved by:** `TestSnapshotRoundTrip`, `TestSnapshotLayoutGolden`.

### LT-122 · Memory-mapped snapshot load

- **Size:** L · **Depends on:** LT-121 · **Spec:** §7.4
- **Scope:** Open snapshots by mapping them into memory (standard `syscall` on Linux, buffered fallback elsewhere) and serve columns and symbol arrays directly from the mapping without copying.
- **Done when:** Opening a 10M-row snapshot takes under 300 ms and resident memory grows only as columns are touched; results equal the copied load.
- **Proved by:** `TestMappedEqualsCopied`, `latbench -load` timing.

### LT-123 · Front-coded text dictionaries

- **Size:** L · **Depends on:** LT-103 · **Spec:** §7.3
- **Scope:** Store sorted text symbols in front-coded blocks with a restart index, supporting lookup by id, lookup by text and prefix scans for search without decompressing whole fields.
- **Done when:** Text dictionaries of the generated customer and product fields shrink by at least 45% with lookup latency under 1 µs p99.
- **Proved by:** `TestFrontCodingRandom`, `BenchmarkDictLookup`.

### LT-124 · Numeric symbol encodings

- **Size:** M · **Depends on:** LT-103 · **Spec:** §7.3
- **Scope:** Encode numeric symbol arrays with frame-of-reference and delta encodings when values are integral or near-sorted, choosing per field by measured size.
- **Done when:** Date and amount fields in the generated models use the smallest applicable encoding; values decode bit-exactly.
- **Proved by:** `TestNumericEncodingsExact`.

### LT-125 · Models larger than comfortable memory

- **Size:** XL · **Depends on:** LT-122, LT-123, LT-115 · **Spec:** §7, §13
- **Scope:** Make a 100M-row generated snowflake model loadable and explorable within 16 GB: segment-level eviction of cold columns back to the mapped snapshot, compact row bitmaps, and a memory governor that refuses work instead of swapping.
- **Done when:** The 100M-row model loads, every field state recalculates correctly, and peak resident memory stays under 14 GB on the 4-core reference machine.
- **Proved by:** `latbench -rows 100000000 -memcheck`, `TestMemoryGovernor`.

### LT-126 · Memory accounting

- **Size:** M · **Depends on:** LT-103 · **Spec:** §13
- **Scope:** Track bytes per structure (symbols, pointers, bitmaps, caches) with exact accounting exposed in the API and in `latbench` output.
- **Done when:** Reported totals match measured heap within 5% on the 10M-row models.
- **Proved by:** `TestMemoryAccountingAccuracy`.

## M2 · Load script language

Everything in SPEC §6 beyond the subset that exists today, plus snapshots and loaders.


### LT-201 · Lexer: full token set

- **Size:** M · **Depends on:** — · **Spec:** §6.1
- **Scope:** Add the remaining tokens the full language needs: `$(` expansion marker, `&` already present, `<>`, `!`, keywords list, and source positions on every token.
- **Also covers:** Script sample corpus — Create `tests/scripts/` with at least 30 scripts exercising every statement and each expected error message.
- **Done when:** Lexer round-trips every sample in `tests/scripts/` with positions. Each script has an `.expect` file (tables, row counts, or error text).
- **Proved by:** `TestLexerSamples`.

### LT-204 · Expression AST and parser

- **Size:** M · **Depends on:** LT-201 · **Spec:** §6.9
- **Scope:** Parse full expressions (precedence: OR < AND < NOT < comparison < & < + - < * / < unary) with function calls, in field lists and WHERE.
- **Done when:** Parser accepts every expression in the corpus and prints a canonical form.
- **Proved by:** `TestExprParse` with round-trip printing.

### LT-205 · Expression evaluation in LOAD

- **Size:** L · **Depends on:** LT-204 · **Spec:** §6.9
- **Scope:** Evaluate expressions per source row for field lists and WHERE, with dual-value arithmetic and text concatenation.
- **Done when:** `LOAD a*2 AS b, Upper(c) AS d` works; the LT-205 stubs are gone.
- **Proved by:** `TestLoadExpressions`.

### LT-206 · LOAD DISTINCT

- **Size:** S · **Depends on:** LT-205 · **Spec:** §6.4.6
- **Scope:** Drop duplicate output rows.
- **Done when:** Corpus case passes.
- **Proved by:** `TestLoadDistinct`.

### LT-207 · GROUP BY in LOAD

- **Size:** L · **Depends on:** LT-205,LT-501 · **Spec:** §6.4.6
- **Scope:** Aggregate source rows by the listed fields with Sum/Count/Min/Max/Avg/Only/Concat.
- **Done when:** Corpus cases pass, including grouping by an expression.
- **Proved by:** `TestLoadGroupBy`.

### LT-208 · ORDER BY in LOAD

- **Size:** S · **Depends on:** LT-205 · **Spec:** §6.4.6
- **Scope:** Sort output rows; ties keep source order. Affects symbol numbering (§3.2.1).
- **Done when:** Corpus case shows symbol order following ORDER BY.
- **Proved by:** `TestLoadOrderBy`.

### LT-209 · RESIDENT loads

- **Size:** M · **Depends on:** LT-205 · **Spec:** §6.4.5
- **Scope:** Load from a table already in the model, by reading its packed columns.
- **Done when:** `LOAD x RESIDENT T WHERE y > 1` works; loading from a dropped table fails clearly.
- **Proved by:** `TestResident`.

### LT-210 · JOIN and KEEP prefixes

- **Size:** L · **Depends on:** LT-209 · **Spec:** §6.5.1
- **Scope:** Inner, left, right and outer joins into the previous or named table on all common fields; KEEP filters without merging.
- **Done when:** Results match hand-written expectations for every join type with duplicates and missing partners.
- **Proved by:** `TestJoinPrefixes` (8 cases).

### LT-211 · CONCATENATE

- **Size:** M · **Depends on:** LT-213 · **Spec:** §6.5.2
- **Scope:** Append rows to a table; fields absent on either side become missing.
- **Done when:** Corpus cases pass.
- **Proved by:** `TestConcatenate`.

### LT-212 · MAPPING loads and ApplyMap

- **Size:** M · **Depends on:** LT-205 · **Spec:** §6.5.3, §6.9
- **Scope:** Mapping tables live outside the model; `ApplyMap('map', expr [, default])`.
- **Done when:** Mapping tables are absent from the model after the script; lookups work.
- **Proved by:** `TestApplyMap`.

### LT-213 · Missing values

- **Size:** L · **Depends on:** — · **Spec:** §3.3
- **Scope:** Represent missing cells (a reserved pointer value), never select them, treat them as unmatched in joins, show them as missing in the API.
- **Done when:** Empty CSV cells load as missing; fixtures with missing cells pass on the reference.
- **Proved by:** New fixture `07-missing-cells.json`, `TestMissingCells`.

### LT-214 · Auto-concatenation and NOCONCATENATE

- **Size:** M · **Depends on:** LT-211 · **Spec:** §6.5.4
- **Scope:** A LOAD with the same field set as an existing table appends to it; NOCONCATENATE forces a new table (needing a unique label).
- **Done when:** The LT-214 stubs are gone; corpus cases pass.
- **Proved by:** `TestAutoConcatenate`.

### LT-215 · AUTOGENERATE and RowNo

- **Size:** S · **Depends on:** LT-205 · **Spec:** §6.4.7
- **Scope:** Generate n rows; `RowNo()` gives the output row number.
- **Done when:** `LOAD RowNo() AS n AUTOGENERATE 5` yields 1..5.
- **Proved by:** `TestAutogenerate`.

### LT-216 · DROP TABLE and DROP FIELD

- **Size:** M · **Depends on:** — · **Spec:** §6.10
- **Scope:** Remove tables or fields; symbol tables of fields left in no table are freed; associations recomputed.
- **Done when:** Corpus cases pass, including dropping a key field that splits a group.
- **Proved by:** `TestDrop`.

### LT-217 · RENAME TABLE and RENAME FIELD

- **Size:** M · **Depends on:** — · **Spec:** §6.10
- **Scope:** Renaming a field into an existing name merges symbol tables (re-interning one side).
- **Done when:** Corpus cases pass, including a rename that creates a new association.
- **Proved by:** `TestRename`.

### LT-218 · QUALIFY and UNQUALIFY

- **Size:** M · **Depends on:** — · **Spec:** §6.10
- **Scope:** Prefix field names with `table.` for later loads, with exemptions.
- **Done when:** Corpus cases pass.
- **Proved by:** `TestQualify`.

### LT-219 · Text and number functions

- **Size:** M · **Depends on:** LT-205 · **Spec:** §6.9.2
- **Scope:** Upper Lower Trim Len Left Right Mid Index Replace Num Text Round Floor Ceil Mod Fabs.
- **Done when:** Each function has at least five table-driven cases including edge cases.
- **Proved by:** `TestFunctions`.

### LT-220 · Conditional and date functions

- **Size:** M · **Depends on:** LT-219 · **Spec:** §6.9.2
- **Scope:** If Alt IsNum IsText Date Year Month Day, with dates as day numbers.
- **Done when:** Table-driven cases pass.
- **Proved by:** `TestDateFunctions`.

### LT-221 · LET and SET variables

- **Size:** M · **Depends on:** LT-205 · **Spec:** §6.7
- **Scope:** Variable store; SET stores text, LET evaluates.
- **Done when:** The LT-221 stubs are gone.
- **Proved by:** `TestVariables`.

### LT-222 · Dollar expansion

- **Size:** M · **Depends on:** LT-221 · **Spec:** §6.7
- **Scope:** Expand `$(v)` before lexing each statement, recursively, with a depth limit and a clear error for unknown variables.
- **Done when:** Corpus cases pass, including expansion inside a file name.
- **Proved by:** `TestDollarExpansion`.

### LT-223 · Script error reporting

- **Size:** M · **Depends on:** LT-201 · **Spec:** §14.1
- **Scope:** Every script error shows line, column, the source line and a caret.
- **Also covers:** Script include files — `$(Include=file.lsc)` inserts another script, relative to the including one, with cycle detection.
- **Also covers:** Load progress reporting — Report rows read per table while loading so the UI can show progress for large files.
- **Done when:** Error output matches `.expect` files. Corpus case with nested includes passes. Server exposes progress during load.
- **Proved by:** `TestErrorFormat`.

### LT-224 · IF and EXIT SCRIPT

- **Size:** M · **Depends on:** LT-221 · **Spec:** §6.8
- **Scope:** Block-structured IF/ELSEIF/ELSE/END IF; EXIT SCRIPT stops cleanly.
- **Done when:** Corpus cases pass.
- **Proved by:** `TestIf`.

### LT-225 · FOR and DO loops

- **Size:** M · **Depends on:** LT-224 · **Spec:** §6.8
- **Scope:** FOR i = a TO b STEP s, FOR EACH, DO WHILE/UNTIL, with an iteration limit.
- **Done when:** Corpus cases pass, including loading one file per loop iteration.
- **Proved by:** `TestLoops`.

### LT-226 · SUB and CALL

- **Size:** M · **Depends on:** LT-225 · **Spec:** §6.8
- **Scope:** Procedures with parameters bound as variables in a nested scope.
- **Done when:** Corpus cases pass, including recursion up to a depth limit.
- **Proved by:** `TestSubCall`.

### LT-227 · TRACE and load log

- **Size:** S · **Depends on:** — · **Spec:** §6.2
- **Scope:** TRACE writes to the load log; the log records each statement's row counts and time.
- **Done when:** `lattice -script` prints the log.
- **Proved by:** `TestLoadLog`.

### LT-231 · Synthetic key creation

- **Size:** L · **Depends on:** — · **Spec:** §4.3
- **Scope:** Replace fields shared by two or more tables with `$SynN` tables as specified, including several tables sharing the same field set and overlapping field sets.
- **Done when:** Model check `synkey/structure` passes; the reference accepts the result.
- **Proved by:** `latconform` model suite, `TestSyntheticKeys` (5 shapes).

### LT-232 · Synthetic key propagation

- **Size:** M · **Depends on:** LT-231,LT-401 · **Spec:** §4.3
- **Scope:** Make sure selections propagate correctly through synthetic key tables.
- **Done when:** Model check `synkey/propagation` passes.
- **Proved by:** `latconform` model suite.

### LT-233 · Synthetic keys from overlapping sets

- **Size:** M · **Depends on:** LT-231 · **Spec:** §4.3.2
- **Scope:** Tables sharing {a,b} and {b,c} with a third table; define and implement the order of creation.
- **Also covers:** Synthetic key loop detection — Fail if creating synthetic keys produces a loop.
- **Done when:** Two new fixtures pass on the reference after synthetic key creation. Generator-built case fails with the §4.4 error.
- **Proved by:** `08-synkey-overlap.json`.

### LT-235 · Circular reference errors

- **Size:** S · **Depends on:** — · **Spec:** §4.4.1
- **Scope:** Turn loop detection into a proper error type listing the tables of one cycle, sorted.
- **Done when:** Model check `loop/detected` passes.
- **Proved by:** `latconform` model suite.

### LT-236 · Loosely coupled tables

- **Size:** L · **Depends on:** LT-235,LT-401 · **Spec:** §4.4.2
- **Scope:** `LOOSEN TABLE t;` breaks a loop: t keeps its own states but does not pass selections across.
- **Also covers:** Association report — `GET /api/model` returns the table graph (tables, key fields, synthetic keys, groups).
- **Done when:** Loop model loads with Targets loosened; a new fixture defines the expected states and passes on the reference (extended for loosening) and the engine. UI or curl shows the graph.
- **Proved by:** `09-loosened.json`.

### LT-241 · STORE into snapshot files

- **Size:** L · **Depends on:** LT-103 · **Spec:** §7.4
- **Scope:** Write the snapshot format exactly as specified, with CRC.
- **Done when:** `STORE T INTO 't.lsnap' (snapshot);` writes a file whose layout matches a hex fixture.
- **Proved by:** `TestSnapshotLayout`.

### LT-242 · Load snapshot files

- **Size:** M · **Depends on:** LT-241 · **Spec:** §7.4
- **Scope:** `LOAD * FROM 't.lsnap' (snapshot)` without re-parsing values; field renames and WHERE still apply.
- **Also covers:** Snapshot corruption handling — Truncated files and CRC mismatches fail with clear errors; never panic.
- **Done when:** Loading a 10M-row snapshot is at least 10x faster than the CSV. Fuzz test runs 1M iterations without a panic.
- **Proved by:** `TestSnapshotRoundTrip`, `BenchmarkSnapshotLoad`.

### LT-244 · Whole-model snapshot

- **Size:** M · **Depends on:** LT-242 · **Spec:** §7.4
- **Scope:** Save and load a whole model (all tables and symbol tables) in one file for fast server start.
- **Done when:** `lattice -model file` starts a 10M-row model in under 3 s.
- **Proved by:** `TestModelSnapshot`.

### LT-245 · Incremental reload

- **Size:** L · **Depends on:** LT-244 · **Spec:** §6
- **Scope:** Re-run a script and keep the user's selection, dropping values that no longer exist (as bookmarks do).
- **Done when:** Reload preserves selections; API reports dropped values.
- **Proved by:** `TestReloadKeepsSelection`.

### LT-246 · CSV loader robustness

- **Size:** M · **Depends on:** LT-201 · **Spec:** §6.4.2
- **Scope:** BOM handling, CRLF, ragged rows (error with row number), very long fields, quoted delimiters, configurable quote char.
- **Also covers:** Path safety for FROM — Reject absolute paths and paths that leave the script directory with a clear error, independent of the file system implementation.
- **Done when:** Corpus cases pass. `../x.csv`, `/etc/x`, and `a/../../x` fail with a readable message.
- **Proved by:** `TestCSVRobustness`.

### LT-247 · Fixed-width and JSON lines sources

- **Size:** M · **Depends on:** LT-246 · **Spec:** §6.4.2
- **Scope:** `(fix, widths is '3,5,2')` and `(jsonl)` formats.
- **Done when:** Corpus cases pass. (`SQL` sources stay out of scope and keep their error.)
- **Proved by:** `TestOtherFormats`.

### LT-248 · Streaming CSV reader

- **Size:** M · **Depends on:** LT-246 · **Spec:** §6.4.2
- **Scope:** Read files in a streaming fashion instead of ReadAll so loads use constant memory beyond the model.
- **Done when:** Loading a 2 GB CSV keeps reader memory below 64 MB.
- **Proved by:** `TestStreamingLoad`.

### LT-249 · Parallel CSV parsing

- **Size:** L · **Depends on:** LT-248 · **Spec:** §6.4.2
- **Scope:** Split large files into chunks on record boundaries and parse on all cores, keeping first-occurrence symbol order identical to a serial load.
- **Done when:** Symbol tables identical to serial; 4-core load at least 2.5x faster.
- **Proved by:** `TestParallelLoadDeterminism`.

### LT-251 · Script bytecode interpreter

- **Size:** XL · **Depends on:** LT-204, LT-205 · **Spec:** §6
- **Scope:** Compile scripts and LOAD expressions to a compact bytecode with constant folding and run them on a stack machine that evaluates expressions per row in batches, replacing tree walking.
- **Done when:** Expression-heavy loads of 10M rows run at least 5x faster than the tree-walking executor with identical output on the script corpus.
- **Proved by:** `TestBytecodeEqualsTreeWalk`, `BenchmarkLoadExpressions`.

### LT-252 · Preceding LOAD chains

- **Size:** L · **Depends on:** LT-205 · **Spec:** §6.4
- **Scope:** Support stacked LOAD statements where each one reads the output of the one below it, streaming rows through the chain without materialising intermediate tables.
- **Done when:** Chains of up to eight levels produce the same tables as equivalent RESIDENT loads while holding at most one batch per level in memory.
- **Proved by:** `TestPrecedingLoadEquivalence`.

### LT-253 · Cross-table unpivot

- **Size:** L · **Depends on:** LT-205 · **Spec:** §6.5
- **Scope:** A table prefix that turns a wide table (one column per month, say) into long form with attribute and data fields, with any number of leading qualifier columns.
- **Done when:** Unpivoted output matches hand-worked examples, including blanks and repeated column names.
- **Proved by:** `TestUnpivotFixtures`.

### LT-254 · Interval matching

- **Size:** L · **Depends on:** LT-205, LT-210 · **Spec:** §6.5
- **Scope:** Link discrete values (timestamps, amounts) to the intervals that contain them, with optional extra key fields, overlapping intervals and open ends.
- **Done when:** Matching 10M events against 100k intervals finishes within budget and agrees with a brute-force check on generated data.
- **Proved by:** `TestIntervalMatchBruteForce`, `BenchmarkIntervalMatch`.

### LT-255 · Generic attribute loads

- **Size:** L · **Depends on:** LT-205 · **Spec:** §6.5
- **Scope:** Expand attribute/value tables into one table per attribute linked by the object key, with type detection per attribute.
- **Done when:** Generated attribute tables with 500 distinct attributes expand correctly and associate as expected.
- **Proved by:** `TestGenericLoad`.

### LT-256 · Hierarchy flattening

- **Size:** L · **Depends on:** LT-205 · **Spec:** §6.5
- **Scope:** Turn parent/child tables into level columns and ancestor tables, detecting cycles and orphans, for hierarchies up to 30 levels deep.
- **Done when:** Flattened output matches a reference walker on generated hierarchies of 1M nodes; cycles are reported with the offending path.
- **Proved by:** `TestHierarchyReference`, `TestHierarchyCycles`.

### LT-257 · Partial reload preserving selections

- **Size:** L · **Depends on:** LT-245, LT-431 · **Spec:** §6.6
- **Scope:** Re-run only the tables whose sources changed, rebuild affected symbol tables and pointers in place, and keep current selections valid (dropping values that no longer exist).
- **Done when:** After a partial reload the field states equal those of a full reload followed by replaying the selections.
- **Proved by:** `TestPartialReloadEquivalence`.

### LT-258 · Script conformance corpus

- **Size:** L · **Depends on:** LT-201 · **Spec:** §6, §12
- **Scope:** A corpus of at least 300 scripts with hand-checked expected models (tables, fields, row counts, symbol samples) and expected errors with positions, run by a dedicated runner.
- **Done when:** The runner reports pass/total per statement kind and is part of `make conformance`.
- **Proved by:** `latconform -suite script`.

### LT-259 · Script debugger

- **Size:** L · **Depends on:** LT-251 · **Spec:** §6, §10
- **Scope:** Step through a script statement by statement over the API: breakpoints, variable inspection, row previews of the current LOAD, and abort.
- **Done when:** A Playwright-free API test drives a script to each breakpoint and checks variables and previews.
- **Proved by:** `TestScriptDebuggerSession`.

### LT-260 · Date and time engine

- **Size:** L · **Depends on:** LT-220 · **Spec:** §6.9
- **Scope:** Date arithmetic, week numbering schemes, fiscal year offsets, time zones from bundled rule tables, and format/parse patterns used by the script and by charts.
- **Done when:** Thousands of generated date cases match an independent table computed by a separate algorithm in the tests.
- **Proved by:** `TestDateEngineCrossCheck`.

## M3 · Fast engine

Propagation across tables, parallel scans and caching. This is the heart of the project.


### LT-401 · Propagation across tables

- **Size:** XL · **Depends on:** — · **Spec:** §5.3, §8.2
- **Scope:** Implement the target design in ARCHITECTURE.md: seeding, connecting subtree, two-pass semi-join reduction inside it, outward propagation, per-field possible symbols, for any tree-shaped group with hubs, orphans and dangling keys.
- **Done when:** All fixtures and all random sequences pass on star and snowflake models.
- **Proved by:** `latconform`: fixtures and random suites at 100%.

### LT-402 · Block scans over packed columns

- **Size:** M · **Depends on:** LT-105 · **Spec:** §8.2
- **Scope:** Use word-level unpacking in every engine scan.
- **Done when:** B01–B03 improve by at least 2x.
- **Proved by:** `latbench`.

### LT-403 · Alternatives without full recomputation

- **Size:** L · **Depends on:** LT-401 · **Spec:** §5.3.4
- **Scope:** Compute each selected field's alternatives by reusing the reduction with one seed removed instead of recomputing from scratch.
- **Done when:** Results identical; B06 and B09 at least 1.5x faster than naive recomputation.
- **Proved by:** `latconform`, `latbench`.

### LT-404 · Islands

- **Size:** M · **Depends on:** LT-401 · **Spec:** §4.5
- **Scope:** Process groups independently; a selection only touches its own group.
- **Also covers:** Selected-excluded states — Selected values that become unassociated through other fields.
- **Also covers:** Empty results — Selections whose combination is empty: everything except alternatives and selected-excluded values is excluded.
- **Done when:** `05-islands` passes on the engine. All E states in fixtures match. Fixture steps with empty results pass.
- **Proved by:** `latconform` fixtures.

### LT-405 · Hub keys

- **Size:** M · **Depends on:** LT-401 · **Spec:** §4.2.2
- **Scope:** Key fields shared by three or more tables, both inside and outside the connecting subtree.
- **Done when:** `03-hub-key` passes; a new random model kind `hub` passes.
- **Proved by:** `latconform` fixtures and random.

### LT-408 · Hub random model kind

- **Size:** L · **Depends on:** LT-405 · **Spec:** §11
- **Scope:** Generator kind `hub`: one key shared by four tables with orphans in each.
- **Also covers:** Deep chain model kind — Generator kind `chain`: eight tables in a line, to stress multi-hop propagation.
- **Also covers:** Random plan with larger models — Second plan in `latconform -plan big` with 5,000-row models and 20-step sequences (still within reference limits).
- **Done when:** Added to the random plan. Added to the random plan. Plan runs under two minutes and passes.
- **Proved by:** `TestGenHub`.

### LT-411 · Compressed symbol bitmaps

- **Size:** M · **Depends on:** — · **Spec:** §8.2
- **Scope:** Bitmaps that switch between dense words and sorted arrays depending on density, for symbol sets of high-cardinality keys.
- **Done when:** Memory per propagation step bounded by min(n/8, 4k) bytes; results identical.
- **Proved by:** `TestBitmapRepresentations`, `latbench`.

### LT-412 · Row bitmaps by segment

- **Size:** M · **Depends on:** LT-115,LT-411 · **Spec:** §8.2
- **Scope:** Row masks stored per segment, with all-zero and all-one segments represented without storage.
- **Done when:** Selections touching few rows allocate little.
- **Proved by:** `TestSegmentMasks`.

### LT-421 · Worker pool for scans

- **Size:** M · **Depends on:** LT-401 · **Spec:** §8.3
- **Scope:** Parallel block scans with per-worker partial bitmaps merged deterministically.
- **Done when:** Results identical with GOMAXPROCS 1, 2, 4 and 10.
- **Proved by:** `TestParallelDeterminism`.

### LT-422 · Parallel symbol collection

- **Size:** M · **Depends on:** LT-421 · **Spec:** §8.3
- **Scope:** Collect possible symbols of all fields of a table in one parallel pass instead of one pass per field.
- **Done when:** B04 under budget on 4 cores.
- **Proved by:** `latbench`.

### LT-423 · Parallel propagation steps

- **Size:** L · **Depends on:** LT-421 · **Spec:** §8.3
- **Scope:** Run independent branches of the outward propagation concurrently.
- **Done when:** B08 and B09 under budget.
- **Proved by:** `latbench`.

### LT-431 · State cache

- **Size:** M · **Depends on:** LT-401 · **Spec:** §8.4
- **Scope:** Cache per-seed bitmaps keyed by a canonical encoding of the selection set; evict by size.
- **Also covers:** Field state counts — Return counts per state per field without listing values.
- **Done when:** Repeating a selection is at least 20x faster; memory bounded. `GET /api/fields?counts=1` is fast on 1M-symbol fields.
- **Proved by:** `TestStateCache`, `BenchmarkRepeat`.

### LT-432 · Incremental toggles

- **Size:** L · **Depends on:** LT-431 · **Spec:** §8.4
- **Scope:** When a toggle only adds a value to a selection, extend the previous bitmaps instead of recomputing.
- **Done when:** Toggling on the 10M star model under 100 ms.
- **Proved by:** `latbench` budget B11 (new).

### LT-433 · Engine cancellation

- **Size:** M · **Depends on:** LT-421 · **Spec:** §8
- **Scope:** Abort an in-flight computation when a newer selection arrives (context cancellation).
- **Done when:** API never returns stale states after a newer request completes.
- **Proved by:** `TestCancelStale`.

### LT-435 · Engine fuzzing

- **Size:** M · **Depends on:** LT-401 · **Spec:** §12
- **Scope:** Go fuzz target over tiny random models and operation sequences comparing engine and reference.
- **Done when:** Runs 10 minutes without a mismatch.
- **Proved by:** `FuzzEngineVsReference`.

### LT-441 · Propagation plan compiler

- **Size:** XL · **Depends on:** LT-401 · **Spec:** §8
- **Scope:** Turn the table graph and current selections into a propagation plan: a spanning order of semi-joins over link fields, with hub and chain shapes handled specially, so each recalculation runs a fixed sequence of bitmap steps.
- **Done when:** Plans for every generated model kind produce states identical to the reference on all random plans, and the plan explains itself in the debug endpoint.
- **Proved by:** `latconform -suite random`, `TestPlanShapes`.

### LT-442 · Two-pass semi-join propagation

- **Size:** L · **Depends on:** LT-441 · **Spec:** §8
- **Scope:** Implement the inward and outward passes over the spanning tree with row bitmaps per table and symbol bitmaps per link field, handling rows whose key has no partner (orphans) exactly as §5.3 defines.
- **Done when:** All fixture steps and random plans pass on star and snowflake models, including orphan-heavy generated variants.
- **Proved by:** `latconform`, `TestOrphanSemantics`.

### LT-443 · Alternatives in one sweep

- **Size:** L · **Depends on:** LT-442 · **Spec:** §5.3, §8
- **Scope:** Compute alternative values for every selected field without one full propagation per field, by reusing partial results of the passes that exclude that field's own selection.
- **Done when:** Alternative states match the reference; recalculation with five selected fields costs less than twice that of one.
- **Proved by:** `latconform`, `BenchmarkAlternatives`.

### LT-444 · Incremental propagation on narrowing

- **Size:** L · **Depends on:** LT-442, LT-431 · **Spec:** §8
- **Scope:** When a selection only narrows (adds a field or removes values), propagate the delta from the previous state instead of from scratch.
- **Done when:** Narrowing clicks on the 10M-row star model recalc in under 30% of full time with identical states.
- **Proved by:** `TestIncrementalEqualsFull`, `BenchmarkNarrowing`.

### LT-445 · Incremental propagation on widening

- **Size:** L · **Depends on:** LT-444 · **Spec:** §8
- **Scope:** Handle widening (clearing a field, adding values) incrementally using per-step caches of intermediate bitmaps with bounded memory.
- **Done when:** Random click sequences of 1,000 steps give the same states as full recomputation at every step.
- **Proved by:** `TestIncrementalRandomWalk`.

### LT-446 · Dirty tracking and minimal recompute

- **Size:** M · **Depends on:** LT-441 · **Spec:** §8
- **Scope:** Work out which tables and fields a selection change can affect and skip the rest of the graph, including whole groups.
- **Done when:** Clicks in one island never touch another island's data, verified by instrumentation counters.
- **Proved by:** `TestDirtySetMinimal`.

### LT-447 · Compressed row bitmaps

- **Size:** XL · **Depends on:** LT-412 · **Spec:** §7.3, §8
- **Scope:** A compressed bitmap format with array, bitset and run containers per 64k-row chunk, with union, intersection, difference, rank and iteration all implemented over mixed container types.
- **Done when:** Every operation agrees with plain bitsets on randomised inputs, and selective states on the 10M-row model use at least 5x less memory.
- **Proved by:** `TestCompressedBitmapOps` (randomised), `BenchmarkBitmapOps`.

### LT-448 · Word-parallel bitmap kernels

- **Size:** L · **Depends on:** LT-447 · **Spec:** §8
- **Scope:** Tight loops for AND/OR/ANDNOT/popcount over bitset containers and gather/scatter between row and symbol bitmaps, unrolled and branch-free.
- **Done when:** Kernels reach at least 70% of measured memory bandwidth on 10M-row scans.
- **Proved by:** `BenchmarkKernels` against the bandwidth probe in `latbench`.

### LT-449 · Adaptive container choice

- **Size:** M · **Depends on:** LT-447 · **Spec:** §8
- **Scope:** Choose and convert container types on the fly as densities change during propagation, without thrashing between forms.
- **Done when:** No container converts more than twice per recalculation on the click-storm benchmark.
- **Proved by:** `TestContainerHysteresis`.

### LT-450 · Work-stealing propagation scheduler

- **Size:** L · **Depends on:** LT-421, LT-441 · **Spec:** §8
- **Scope:** Run independent plan steps and chunk-level work across four workers with work stealing, so skewed tables do not leave cores idle.
- **Done when:** Recalculation on 4 cores is at least 3.2x faster than on 1 core for the snowflake model.
- **Proved by:** `BenchmarkScaling` (1–4 workers).

### LT-451 · Deterministic parallel results

- **Size:** M · **Depends on:** LT-450 · **Spec:** §8
- **Scope:** Guarantee identical output and identical counters regardless of worker count or scheduling, so conformance never depends on timing.
- **Done when:** Every random plan gives byte-identical state dumps at 1, 2, 3 and 4 workers under randomised scheduling delays.
- **Proved by:** `TestDeterminismAcrossWorkers`.

### LT-452 · Large-model differential testing

- **Size:** L · **Depends on:** LT-441, LT-408 · **Spec:** §12
- **Scope:** Check the fast engine on millions of rows where the reference is too slow: compare on projected sub-models, on stratified row samples with exact recomputation of the affected values, and with invariant checks over the whole model.
- **Done when:** A nightly suite covers 10M-row star and snowflake models with at least 500 click sequences and reports zero mismatches.
- **Proved by:** `latconform -suite large`.

### LT-453 · Whole-model invariant checker

- **Size:** M · **Depends on:** LT-442 · **Spec:** §5
- **Scope:** Independently verify, for any state, that every possible value occurs in some surviving row, every excluded value in none, and that counts are consistent across linked fields.
- **Done when:** The checker runs after every step of the large suite and catches all mutations injected by a test that corrupts engine output.
- **Proved by:** `TestInvariantCheckerCatchesMutations`.

### LT-454 · Many-to-many links through bridge tables

- **Size:** L · **Depends on:** LT-442 · **Spec:** §4, §5.3
- **Scope:** Propagate correctly through bridge tables that link two large tables many-to-many, without blowing up intermediate results.
- **Done when:** Generated bridge models of 10M rows pass the large suite within the B08 budget.
- **Proved by:** `latconform -suite large`, `latbench`.

### LT-455 · Missing key values across links

- **Size:** M · **Depends on:** LT-442 · **Spec:** §3.3, §5.3
- **Scope:** Rows whose link field is missing must behave exactly as §3.3 says during propagation, in both directions.
- **Done when:** New fixtures with missing keys pass on the engine and the reference.
- **Proved by:** `latconform` fixtures 07–08.

### LT-456 · Fields shared by three or more tables

- **Size:** M · **Depends on:** LT-442 · **Spec:** §4.2
- **Scope:** A link field shared by several tables forms a hub in the graph; propagate through it once per pass, not once per pair.
- **Done when:** Hub model kinds pass and recalc time grows linearly with the number of tables on the hub.
- **Proved by:** `latconform`, `BenchmarkHubFanout`.

## M4 · Aggregation

Charts and set modifiers (SPEC §9).


### LT-501 · Aggregation engine

- **Size:** XL · **Depends on:** LT-401 · **Spec:** §9.1–9.2
- **Scope:** Evaluate chart measures (Sum Count Min Max Avg Only Concat, DISTINCT) per dimension cell over the associated table rows of §9.2, counting each table row once.
- **Done when:** `POST /api/chart` returns correct cells for hand-worked examples, including measures from a table other than the dimension's.
- **Proved by:** `TestChartHandWorked` (12 cases), new fixture section `charts`.

### LT-502 · Reference aggregation

- **Size:** M · **Depends on:** LT-501 · **Spec:** §9.2
- **Scope:** Add a deliberately simple aggregation to the reference implementation, built on the virtual table, deduplicating table rows.
- **Done when:** Random chart suite compares engine and reference.
- **Proved by:** `latconform` suite `charts`.

### LT-503 · Multi-dimension charts

- **Size:** M · **Depends on:** LT-501 · **Spec:** §9.1
- **Scope:** Two or more dimensions; cells only for combinations that occur in associated virtual rows.
- **Done when:** Hand-worked cases pass.
- **Proved by:** `TestChartTwoDims`.

### LT-504 · Measure expressions

- **Size:** M · **Depends on:** LT-501,LT-204 · **Spec:** §9.1
- **Scope:** Expressions inside and around aggregations: `Sum(Quantity*Price)/Count(distinct OrderID)`.
- **Done when:** Hand-worked cases pass.
- **Proved by:** `TestMeasureExpressions`.

### LT-505 · Totals and sorting

- **Size:** M · **Depends on:** LT-503 · **Spec:** §9
- **Scope:** Grand totals computed from rows (not by adding cells) and sorting by any column.
- **Done when:** Totals of Avg and Count distinct correct.
- **Proved by:** `TestChartTotals`.

### LT-506 · Chart performance

- **Size:** M · **Depends on:** LT-501,LT-421 · **Spec:** §13
- **Scope:** Parallel aggregation; budget B12 (bar chart of Sum(Amount) by Region on 10M rows after a selection) at 400 ms.
- **Done when:** Budget added and met.
- **Proved by:** `latbench`.

### LT-511 · Set modifiers: field replacement

- **Size:** L · **Depends on:** LT-501 · **Spec:** §9.3
- **Scope:** `{<f = {'a','b'}>}` evaluates with f's selection replaced.
- **Done when:** Hand-worked cases pass.
- **Proved by:** `TestSetModifierReplace`.

### LT-512 · Set modifiers: clear and ignore

- **Size:** M · **Depends on:** LT-511 · **Spec:** §9.3
- **Scope:** `{<f = >}` clears f; `{1}` ignores all selections.
- **Done when:** Hand-worked cases pass.
- **Proved by:** `TestSetModifierClear`.

### LT-513 · Set modifiers: union and difference

- **Size:** M · **Depends on:** LT-511 · **Spec:** §9.3
- **Scope:** `+=` and `-=` combine with the current selection.
- **Done when:** Hand-worked cases pass.
- **Proved by:** `TestSetModifierCombine`.

### LT-514 · Set modifiers: alternate states

- **Size:** M · **Depends on:** LT-511,LT-621 · **Spec:** §9.3
- **Scope:** `{StateName<...>}` uses a named state as the base.
- **Done when:** Hand-worked cases pass.
- **Proved by:** `TestSetModifierState`.

### LT-515 · Set modifier search values

- **Size:** M · **Depends on:** LT-511,LT-702 · **Spec:** §9.3
- **Scope:** `{<f = {"A*"}>}` and numeric ranges inside modifiers.
- **Done when:** Hand-worked cases pass.
- **Proved by:** `TestSetModifierSearch`.

### LT-516 · Expression parser for measures

- **Size:** M · **Depends on:** LT-204 · **Spec:** §9
- **Scope:** Measure syntax including set modifiers, reusing the script expression parser.
- **Done when:** Canonical printing round-trips.
- **Proved by:** `TestMeasureParse`.

### LT-521 · Columnar group-by engine

- **Size:** XL · **Depends on:** LT-501, LT-447 · **Spec:** §9
- **Scope:** Aggregate over the rows that survive the current state, grouping by up to five dimensions drawn from different tables, using symbol ids as group keys and per-worker partial tables merged at the end.
- **Done when:** A three-dimension chart over the 10M-row star model returns within 400 ms on 4 cores and matches the reference aggregation exactly.
- **Proved by:** `TestAggregationReference`, `latbench` chart budgets.

### LT-522 · Aggregation across linked tables without joins

- **Size:** XL · **Depends on:** LT-521 · **Spec:** §9
- **Scope:** Evaluate measures whose fields live in different tables by walking the link structure instead of materialising the joined rows, with the counting rules for duplicated rows defined in §9.
- **Done when:** Measures spanning fact and dimension tables agree with the reference virtual-table aggregation on all generated model kinds.
- **Proved by:** `TestCrossTableMeasures`.

### LT-523 · Distinct counts

- **Size:** L · **Depends on:** LT-521 · **Spec:** §9
- **Scope:** Exact distinct counts per group over symbol bitmaps, including distinct counts of fields in other tables.
- **Done when:** Exact results on 10M rows within the chart budget.
- **Proved by:** `TestDistinctCountExact`.

### LT-524 · Nested aggregation

- **Size:** L · **Depends on:** LT-521, LT-516 · **Spec:** §9
- **Scope:** Aggregate over the result of an inner aggregation grouped by given fields (for example the average over customers of each customer's total).
- **Done when:** Nested measures match hand-worked fixtures and the reference evaluator.
- **Proved by:** `TestNestedAggregation`.

### LT-525 · Calculated dimensions

- **Size:** L · **Depends on:** LT-521, LT-516 · **Spec:** §9
- **Scope:** Dimensions defined by expressions over fields (buckets, conditional labels) computed per symbol where possible and per row otherwise.
- **Done when:** Charts with calculated dimensions match the reference and stay within budget.
- **Proved by:** `TestCalculatedDimensions`.

### LT-526 · Set expression language

- **Size:** L · **Depends on:** LT-516 · **Spec:** §9
- **Scope:** The full grammar for set expressions inside measures: state identifiers, field modifiers with value lists, searches and ranges, and set operators, with precise error messages.
- **Done when:** A grammar suite of 400 expressions parses or fails at the expected position.
- **Proved by:** `TestSetExpressionGrammar`.

### LT-527 · State-based element sets

- **Size:** L · **Depends on:** LT-526, LT-442 · **Spec:** §9
- **Scope:** Modifiers that refer to the possible or excluded values of another field under the current state, evaluated by running the engine on a modified selection.
- **Done when:** Results match the reference across random selections and modifiers.
- **Proved by:** `TestElementSetsReference`.

### LT-528 · Aggregation differential suite

- **Size:** L · **Depends on:** LT-502 · **Spec:** §12
- **Scope:** Random measures, dimensions and selections over generated models, checked against the reference aggregation, with automatic case minimisation on failure.
- **Done when:** Thousands of random cases per run, zero mismatches, minimised repro written on failure.
- **Proved by:** `latconform -suite aggregation`.

### LT-529 · Result cache by state

- **Size:** M · **Depends on:** LT-521, LT-431 · **Spec:** §9
- **Scope:** Cache chart results keyed by a canonical hash of the relevant selection state and the measure, invalidated precisely on reload.
- **Done when:** Repeating a click sequence hits the cache with identical output; stale entries never appear.
- **Proved by:** `TestChartCacheCorrectness`.

### LT-530 · Pivot tables with partial sums

- **Size:** L · **Depends on:** LT-521 · **Spec:** §9
- **Scope:** Two-axis pivots with expandable rows and columns and subtotals at every level, computed in one pass.
- **Done when:** Subtotals match the reference for 3x3 dimension pivots over 10M rows.
- **Proved by:** `TestPivotSubtotals`.

## M5 · Selection features

Locks, bookmarks, alternate states.


### LT-601 · Locked fields

- **Size:** M · **Depends on:** — · **Spec:** §5.5
- **Scope:** Lock and unlock fields; operations on locked fields fail; clear-all skips them.
- **Done when:** New fixture with locks passes on reference and engine.
- **Proved by:** `10-locks.json`.

### LT-603 · Select in excluded values clears conflicts (option)

- **Size:** M · **Depends on:** LT-401 · **Spec:** §5.4
- **Scope:** Optional mode: selecting an excluded value clears selections in other fields that exclude it, picking the minimal set of fields to clear by a documented rule.
- **Done when:** Mode off by default; fixture covers both modes.
- **Proved by:** `11-conflict-mode.json`.

### LT-611 · Bookmarks

- **Size:** M · **Depends on:** LT-601 · **Spec:** §5.7
- **Scope:** Create, list, apply and delete named bookmarks; persist to a JSON file next to the model.
- **Also covers:** Selection history — Back and forward through previous selection sets (bounded).
- **Done when:** `/api/bookmarks` works; applying a bookmark after reload drops missing values with a warning. `POST /api/select` accepts `back` and `forward`.
- **Proved by:** `TestBookmarks`.

### LT-621 · Alternate states: model

- **Size:** M · **Depends on:** — · **Spec:** §5.6
- **Scope:** Named selection sets in the server and selection package.
- **Done when:** API can create and switch states.
- **Proved by:** `TestAlternateStates`.

### LT-622 · Alternate states: engine

- **Size:** M · **Depends on:** LT-621,LT-401 · **Spec:** §5.6
- **Scope:** Compute states for any named set; cache per set.
- **Done when:** Random suite runs with two states interleaved.
- **Proved by:** `latconform`.

### LT-623 · Alternate states: API

- **Size:** M · **Depends on:** LT-621 · **Spec:** §10
- **Scope:** `/api/states` lists, creates and deletes; every select call names its state.
- **Done when:** Endpoint stub gone.
- **Proved by:** `TestStatesAPI`.

### LT-624 · Alternate states: UI

- **Size:** M · **Depends on:** LT-623,LT-710 · **Spec:** §5.6
- **Scope:** List boxes can be bound to a state; comparison view with two states side by side.
- **Done when:** Playwright test switches states.
- **Proved by:** `web/tests/states.spec.ts`.

### LT-631 · Selection by expression

- **Size:** M · **Depends on:** LT-501 · **Spec:** §5
- **Scope:** Select the values of a dimension for which a measure condition holds (`Sum(Amount) > 1000`).
- **Done when:** Hand-worked cases pass.
- **Proved by:** `TestSelectByMeasure`.

### LT-625 · Comparing alternate states

- **Size:** L · **Depends on:** LT-622 · **Spec:** §5.6
- **Scope:** Set operations between alternate states (intersection, difference) usable in selections and measures, plus copying state between states.
- **Done when:** Fixtures with two and three states pass on the engine and reference.
- **Proved by:** `latconform` alternate-state fixtures.

### LT-641 · Global search index

- **Size:** L · **Depends on:** LT-123 · **Spec:** §5.8
- **Scope:** One index over every symbol of every field supporting prefix and infix search, built at load and updated on partial reload.
- **Done when:** Searching 50M distinct symbols returns the first 100 hits in under 50 ms.
- **Proved by:** `BenchmarkGlobalSearch`, `TestSearchIndexUpdate`.

### LT-642 · Wildcard, fuzzy and range search

- **Size:** L · **Depends on:** LT-641 · **Spec:** §5.8
- **Scope:** Wildcards, edit-distance search with a bound, and numeric ranges written as expressions, each turned into a selection.
- **Done when:** Results equal brute-force search on generated fields.
- **Proved by:** `TestSearchBruteForce`.

### LT-643 · Associative search

- **Size:** M · **Depends on:** LT-641, LT-442 · **Spec:** §5.8
- **Scope:** Rank search hits by their state (possible first) and show, for a hit in one field, which fields it would affect.
- **Done when:** Ranking matches state order on fixtures; the API returns affected-field lists.
- **Proved by:** `TestAssociativeSearch`.

## M6 · Web UI

List boxes, charts, tables and the browser test harness.


### LT-701 · Value paging

- **Size:** M · **Depends on:** — · **Spec:** §10.2
- **Scope:** Page through fields with more than 500 values; keep display order.
- **Done when:** API takes offset and limit; UI loads more on scroll.
- **Proved by:** `TestFieldPaging`.

### LT-702 · Search selection

- **Size:** M · **Depends on:** LT-104 · **Spec:** §5.8
- **Scope:** Wildcard and numeric range search; `search` operation and `/api/search` for incremental results.
- **Also covers:** Selection bar — Show current selections with per-field clear buttons and back/forward.
- **Done when:** Endpoint stub gone; fixtures with search steps pass. Playwright test clears one field from the bar.
- **Proved by:** `TestSearch`, `12-search.json`.

### LT-704 · List box virtual scrolling

- **Size:** M · **Depends on:** LT-701 · **Spec:** §10
- **Scope:** Render only visible rows so 1M-value fields scroll smoothly.
- **Also covers:** Keyboard selection — Arrow keys, shift-range selection, ctrl-toggle, Enter to confirm, Escape to cancel.
- **Also covers:** Drag to select ranges — Drag across values in a list box to select a range.
- **Done when:** Scrolling a 1M-value list stays above 50 frames per second in Chrome. Playwright keyboard test passes. Playwright drag test passes.
- **Proved by:** `web/tests/scroll.spec.ts` with a frame-time probe.

### LT-707 · Table object

- **Size:** M · **Depends on:** LT-501 · **Spec:** §10
- **Scope:** Show a table of chosen fields restricted to associated rows, with sorting and paging.
- **Also covers:** Value text escaping in UI — Values with markup characters, very long text and empty text render safely and legibly.
- **Done when:** Playwright test checks row counts after a selection. Playwright test with awkward values.
- **Proved by:** `web/tests/table.spec.ts`.

### LT-708 · Bar chart

- **Size:** M · **Depends on:** LT-501 · **Spec:** §10
- **Scope:** SVG bar chart of one dimension and measure; click bars to select.
- **Done when:** Clicking a bar selects that value.
- **Proved by:** `web/tests/bar.spec.ts`.

### LT-709 · Line chart

- **Size:** M · **Depends on:** LT-708 · **Spec:** §10
- **Scope:** Line chart for ordered numeric dimensions; brush to select a range.
- **Done when:** Brushing selects the covered values.
- **Proved by:** `web/tests/line.spec.ts`.

### LT-710 · Sheet layout

- **Size:** M · **Depends on:** LT-707 · **Spec:** §10
- **Scope:** Arrange list boxes and charts on a grid; save layout with bookmarks.
- **Also covers:** Field picker — Choose which fields appear; search field names.
- **Also covers:** Error and pending states in the UI — Show not-implemented responses as a quiet notice that names the task; never lose the previous view.
- **Also covers:** State legend and accessibility — Legend for the five states; states distinguishable without colour (icons or patterns); ARIA roles for list boxes.
- **Done when:** Layout survives reload. Playwright test hides and shows a field. Playwright test with a stubbed 501. Automated accessibility checks pass.
- **Proved by:** `web/tests/layout.spec.ts`.

### LT-712 · Model viewer

- **Size:** M · **Depends on:** LT-236 · **Spec:** §10
- **Scope:** Draw the table graph with tables, keys and synthetic keys.
- **Done when:** Playwright test finds every table node.
- **Proved by:** `web/tests/model.spec.ts`.

### LT-713 · Load from the UI

- **Size:** M · **Depends on:** LT-245 · **Spec:** §10
- **Scope:** Edit and run a script from the browser; show the load log and errors with positions.
- **Done when:** Script errors point at the right line in the editor.
- **Proved by:** `web/tests/script.spec.ts`.

### LT-716 · Playwright harness

- **Size:** M · **Depends on:** — · **Spec:** §10
- **Scope:** `make e2e` builds the UI, starts the server on a generated model and runs Playwright tests in Chrome.
- **Done when:** Harness runs offline with the locally installed browser.
- **Proved by:** `web/tests/smoke.spec.ts`.

### LT-717 · UI frame-time budget

- **Size:** M · **Depends on:** LT-716,LT-704 · **Spec:** §13
- **Scope:** Measure frame times while selecting and scrolling on the 10M-row model; p95 under 16 ms for scrolling, first states painted under 700 ms after a click.
- **Done when:** Budget recorded in `tests/perf/ui-budgets.json` and met.
- **Proved by:** `web/tests/perf.spec.ts`.

### LT-721 · Canvas list boxes at scale

- **Size:** L · **Depends on:** LT-704 · **Spec:** §10
- **Scope:** Render list boxes with up to a million values on a canvas with smooth scrolling, frequency bars and state colours, fetching windows of values on demand.
- **Done when:** Scrolling a 1M-value list box stays within the frame-time budget in Chrome.
- **Proved by:** `LT-717` harness scenario `listbox-1m`.

### LT-722 · Virtual table object at 10M rows

- **Size:** L · **Depends on:** LT-707, LT-521 · **Spec:** §10
- **Scope:** A straight table over the current state with server-side sorting and paging over 10M rows, column resizing and click-to-select on cells.
- **Done when:** Sorting any column of the 10M-row model returns the first page within 500 ms.
- **Proved by:** `TestTablePagingSorted`, harness scenario `table-10m`.

### LT-723 · Charts with level of detail

- **Size:** L · **Depends on:** LT-708, LT-709 · **Spec:** §10
- **Scope:** Bar and line charts that downsample to screen resolution for 100k+ points while keeping exact values in tooltips and selections.
- **Done when:** A 200k-point line chart renders within the frame budget and range selection selects exactly the covered values.
- **Proved by:** harness scenario `line-200k`, `TestChartRangeSelect`.

### LT-724 · Selecting on charts

- **Size:** M · **Depends on:** LT-723 · **Spec:** §10
- **Scope:** Click, shift-click and lasso selection on bars, points and axis labels, turned into field selections.
- **Done when:** Browser tests confirm the resulting selections equal those made in list boxes.
- **Proved by:** Playwright `chart-selection.spec.ts`.

### LT-725 · Streaming state updates

- **Size:** L · **Depends on:** LT-433, LT-421 · **Spec:** §10
- **Scope:** Push state and chart updates to the browser as they finish, cancel stale recalculations when a newer click arrives, and keep the UI consistent.
- **Done when:** Rapid click bursts never show a state older than the last click once settled.
- **Proved by:** `TestStaleClickCancellation`, Playwright `click-burst.spec.ts`.

### LT-726 · Pivot table UI

- **Size:** L · **Depends on:** LT-530 · **Spec:** §10
- **Scope:** Expand and collapse rows and columns, drag dimensions between axes and select on any cell.
- **Done when:** Browser tests check expansion, totals and selection round trips.
- **Proved by:** Playwright `pivot.spec.ts`.

## M7 · Performance

Meeting the budgets in tests/perf/budgets.json.


### LT-801 · Profile-driven tuning pass

- **Size:** M · **Depends on:** LT-401 · **Spec:** §13
- **Scope:** Profile every budget with pprof, record the top costs in `docs/perf-notes.md`, fix the three largest.
- **Also covers:** Budget regression check — `latbench -compare old.json` reports changes beyond 10% per budget.
- **Done when:** Notes committed; measurable gains on at least three budgets. Two runs can be compared.
- **Proved by:** `latbench`.

### LT-802 · Meet B04–B07 on 4 cores

- **Size:** L · **Depends on:** LT-422,LT-431 · **Spec:** §13.2
- **Scope:** Whatever it takes for the star budgets on a 4-core machine (GOMAXPROCS=4).
- **Done when:** `GOMAXPROCS=4 latbench` passes B04–B07.
- **Proved by:** `latbench`.

### LT-803 · Meet B08–B09 on 4 cores

- **Size:** L · **Depends on:** LT-423 · **Spec:** §13.2
- **Scope:** Snowflake budgets with three hops.
- **Done when:** `GOMAXPROCS=4 latbench` passes B08–B09.
- **Proved by:** `latbench`.

### LT-804 · Meet B01–B03

- **Size:** M · **Depends on:** LT-402,LT-421 · **Spec:** §13.2
- **Scope:** Single-table budgets.
- **Done when:** Pass with GOMAXPROCS=4.
- **Proved by:** `latbench`.

### LT-805 · Meet M01

- **Size:** L · **Depends on:** LT-111,LT-113 · **Spec:** §13.3
- **Scope:** Packed bytes per fact row at or under 6 on the star model.
- **Done when:** `latbench` M01 passes.
- **Proved by:** `latbench`.

### LT-806 · Meet M02

- **Size:** M · **Depends on:** LT-103,LT-106 · **Spec:** §13.3
- **Scope:** Heap bytes per fact row at or under 10.
- **Done when:** `latbench` M02 passes.
- **Proved by:** `latbench`.

### LT-809 · Load speed budget

- **Size:** M · **Depends on:** LT-249 · **Spec:** §13
- **Scope:** Budget L01: load the 10M-row star CSVs from `latgen` in under 20 s on 4 cores.
- **Also covers:** Generator speed — Generate the 10M-row star model in under 3 s on 4 cores without changing its content.
- **Done when:** Budget added and met. Content hash identical to the serial generator.
- **Proved by:** `latbench -load`.

### LT-810 · 100M-row stretch run

- **Size:** M · **Depends on:** LT-805,LT-802 · **Spec:** §13
- **Scope:** Document a run on 100M fact rows within 16 GB; record timings.
- **Done when:** Results written to `docs/perf-notes.md`.
- **Proved by:** Manual run script `tools/stretch.sh`.

### LT-811 · 100M-row load within budget

- **Size:** XL · **Depends on:** LT-125, LT-249 · **Spec:** §13
- **Scope:** Generate, load and snapshot a 100M-row snowflake model within stated time and memory budgets on 4 cores.
- **Done when:** Load from snapshot under 20 s, peak memory under 14 GB, all field states correct by the large suite.
- **Proved by:** `latbench -rows 100000000`.

### LT-812 · Sub-second recalculation at 100M rows

- **Size:** XL · **Depends on:** LT-811, LT-450, LT-447 · **Spec:** §13
- **Scope:** Bring every recalculation on the 100M-row model under one second at p95 on 4 cores.
- **Done when:** The click-storm benchmark at 100M rows reports p95 under 1,000 ms with zero mismatches in the large suite.
- **Proved by:** `latbench -suite clickstorm -rows 100000000`.

### LT-813 · Click-storm benchmark

- **Size:** L · **Depends on:** LT-408 · **Spec:** §13
- **Scope:** A benchmark that replays 1,000 seeded random clicks (select, toggle, clear, alternate states) and reports the latency distribution and memory high-water mark.
- **Done when:** Distribution and budgets are part of `make bench` and of `budgets.json`.
- **Proved by:** `latbench -suite clickstorm`.

### LT-814 · Cache-blocked scans

- **Size:** L · **Depends on:** LT-448 · **Spec:** §8
- **Scope:** Restructure scans so each worker processes cache-sized blocks across all plan steps that touch them, reducing passes over memory.
- **Done when:** Memory traffic per recalculation drops by at least 30% as measured by bytes touched counters, with states unchanged.
- **Proved by:** `BenchmarkBlockedScans`.

## M8 · Tooling and quality

Fixtures, diagnostics and housekeeping.


### LT-902 · More hand-worked fixtures

- **Size:** M · **Depends on:** — · **Spec:** §12.1
- **Scope:** Add at least eight fixtures: snowflake chain with selections at three tables, select-excluded across tables, dangling keys on both sides of a hub, numeric and text values with equal text, a model with three islands, a dimension with one value, a field present in only one row, and a 20-step sequence.
- **Also covers:** Fixture authoring guide — Document how to hand-work a fixture, with one fully worked example including the virtual table.
- **Done when:** Reference passes all; each is checked by hand first. `tests/fixtures/README.md` covers it.
- **Proved by:** `TestReferenceMatchesFixtures`.

### LT-903 · Fixture minimiser

- **Size:** M · **Depends on:** LT-401 · **Spec:** §12
- **Scope:** When a random sequence fails, shrink the model and sequence to a minimal failing case and write it as a draft fixture (states from the reference, marked unverified).
- **Done when:** `latconform -shrink` produces a small JSON case for a seeded failure.
- **Proved by:** `TestShrinker`.

### LT-908 · Request limits and timeouts

- **Size:** M · **Depends on:** — · **Spec:** §10
- **Scope:** Body size limits, per-request time limits, and graceful shutdown.
- **Also covers:** Golden API responses — Golden JSON files for each endpoint on a fixed generated model.
- **Also covers:** Server configuration — Configuration file for address, web directory, model source and limits; flags override.
- **Done when:** Server shuts down cleanly on SIGINT during a long computation. `go test ./internal/api -update` refreshes them. Documented in README.
- **Proved by:** `TestShutdown`.

### LT-909 · CLI query tool

- **Size:** M · **Depends on:** LT-501 · **Spec:** §10
- **Scope:** `latq` runs selections and charts from the command line against a script or snapshot and prints tables.
- **Done when:** Usable in shell pipelines; documented.
- **Proved by:** `TestLatq`.

### LT-910 · Documentation pass

- **Size:** M · **Depends on:** LT-501,LT-401 · **Spec:** —
- **Scope:** Update README status, ARCHITECTURE and SPEC to match what was built; add a tutorial loading the generated star model.
- **Also covers:** Example scripts — Three worked example models under `examples/` (retail, school timetable, library loans), all with generated data.
- **Done when:** Docs reviewed against the code. Each loads and has a README.
- **Proved by:** Review.

### LT-912 · Continuous checks script

- **Size:** M · **Depends on:** — · **Spec:** —
- **Scope:** `tools/check.sh` runs format, vet, tests, conformance and a small bench, and prints one summary.
- **Also covers:** Reference performance guard — Refuse models whose virtual table would exceed a row limit, with a clear message, instead of running out of memory.
- **Also covers:** Conformance JSON history — `latconform -json` output can be diffed against a previous run to show newly passing and newly failing cases.
- **Done when:** Script works offline. Limit configurable; message names the limit. `latconform -compare old.json` works.
- **Proved by:** Manual.

### LT-913 · Race detector clean

- **Size:** M · **Depends on:** LT-421 · **Spec:** §8.3
- **Scope:** `go test -race ./...` passes on Linux.
- **Also covers:** Memory leak check — Repeated selections for ten minutes keep heap flat within 5%.
- **Done when:** No races reported. Soak test passes.
- **Proved by:** `go test -race`.

### LT-921 · Many concurrent sessions

- **Size:** L · **Depends on:** LT-431 · **Spec:** §10
- **Scope:** Serve at least 100 concurrent sessions on one loaded model, each with its own selection state and alternate states, sharing data and bounding per-session memory.
- **Done when:** A load test of 100 sessions running click storms keeps p95 within twice the single-session budget.
- **Proved by:** `TestConcurrentSessions`, `latbench -sessions 100`.

### LT-922 · Session persistence

- **Size:** M · **Depends on:** LT-921, LT-611 · **Spec:** §10
- **Scope:** Persist session state and bookmarks to disk and restore them after a restart, mapping values by identity across reloads.
- **Done when:** Restored sessions show identical states after a server restart.
- **Proved by:** `TestSessionRestore`.

### LT-931 · Generator: deep snowflakes and bridges

- **Size:** L · **Depends on:** LT-408 · **Spec:** §11
- **Scope:** Generate snowflake models of 12+ tables with many-to-many bridges, controllable skew, orphan rates and missing keys, at up to 100M fact rows.
- **Done when:** Generated models are seeded, reproducible and documented, and each knob shows its effect in the model report.
- **Proved by:** `TestGeneratorKnobs`.

### LT-932 · Generator: troublesome associations at scale

- **Size:** M · **Depends on:** LT-931 · **Spec:** §11
- **Scope:** Generate large models that contain synthetic keys, near-loops and loosely coupled tables, to exercise the association rules under load.
- **Done when:** Every generated case is classified correctly by the association report.
- **Proved by:** `TestGeneratorAssociations`.

### LT-933 · Generator: write snapshots directly

- **Size:** L · **Depends on:** LT-121, LT-931 · **Spec:** §11
- **Scope:** Stream generated rows straight into the snapshot format without CSV, keeping memory bounded for 100M-row models.
- **Done when:** Generating a 100M-row snapshot uses under 4 GB of memory.
- **Proved by:** `latgen -snapshot` memory check.

