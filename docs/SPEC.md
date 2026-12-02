# Lattice specification

This document defines what Lattice does. Sections are numbered so code,
tests and tasks can cite them (`SPEC §5.3.2`). "Must" is a requirement;
"should" is a strong recommendation; "may" is optional. Where this document
and the code disagree, the document wins and the code has a bug, unless the
document is wrong; then fix the document first, in its own commit.

The reference implementation in `internal/reference` is the executable form
of §5. When this text is unclear, the reference decides.

---

## 1. Scope

Lattice is an in-memory associative analytics engine. It loads tables with a
load script (§6) and associates them by field name (§4). A user selects
values in any field, and the engine works out, for every value of every
field, whether it is still associated with the selection (§5). Charts and
tables aggregate over the associated rows (§9). A web UI (§10) shows fields
as list boxes coloured by state.

Out of scope: writing data back, user accounts and access control,
distributed execution, and reading from network databases.

## 2. Terms

- **Field**: a named column. All columns with the same name, in any table,
  are one field (§4.1).
- **Symbol**: one distinct value of a field. A field's symbols form its
  **symbol table**.
- **Table**: rows over a list of fields. Each cell is a pointer to a symbol.
- **Key field**: a field that occurs in two or more tables.
- **Group**: a set of tables connected through key fields (§4.5).
- **Selection**: for each field, a possibly empty set of selected symbols.
- **State**: the classification of one symbol under a selection (§5.2).

## 3. Data model

### 3.1 Tables and fields

3.1.1. A model is a list of tables and a list of fields. Table names are
unique. Field names are unique and case-sensitive.

3.1.2. A table has at least one field, and a field occurs at most once in a
table.

3.1.3. Table and field order is load order. It is visible in the API and in
generated names (§4.3) and must be deterministic.

### 3.2 Values and symbols

3.2.1. A field's symbol table holds exactly the distinct values that occur
in at least one row of at least one table containing the field. Symbols are
numbered from 0 in first-occurrence order.

3.2.2. Every value has a text form. A value whose text is a finite decimal
number (optional leading `-`, digits, optional fraction, optional exponent;
no leading `+`, no hex, no `inf`/`nan`, no `_`) is also a number. These are
**dual values**.

3.2.3. Two numbers with the same numeric value are the same symbol whatever
their text (`1`, `1.0` and `01` are one symbol). The symbol keeps the text
of its first occurrence. A text value and a number are never the same
symbol, even if their texts are equal. Two texts are the same symbol only
if they are byte-for-byte equal.

3.2.4. Display order: numbers ascending, then texts in byte order. Ties
between equal numbers cannot occur (§3.2.3).

3.2.5. The empty string is an ordinary text value. Missing values (nulls)
are defined in §3.3.

### 3.3 Missing values

3.3.1. A cell may be missing. Missing cells point at no symbol, are never
selected, and are never counted by `Count(field)`. *(Task LT-213. Until
then, loaders store an empty cell as the empty-string symbol.)*

3.3.2. The virtual table of §5.3 introduces missing values where an outer
join finds no partner. These follow the same rules.

## 4. Associations

### 4.1 The same-name rule

4.1.1. Tables that contain the same field are associated through it. There
is no other way to associate tables.

4.1.2. Renaming (`AS`, `RENAME FIELD`, `QUALIFY`) is how scripts control
associations.

### 4.2 The table graph

4.2.1. The table graph is bipartite: one node per table, one node per key
field, and an edge between a table and each key field it contains.

4.2.2. A key field shared by three or more tables is a hub, not a loop.

### 4.3 Synthetic keys

4.3.1. If two tables share more than one field, the loader must replace the
shared fields with a synthetic key, so that any two tables share at most
one field.

4.3.2. For each distinct set of shared fields, the loader creates a table
named `$SynN` (N counting from 1 in order of creation) holding the field
`$SynN` and the shared fields. Each distinct combination of the shared
fields' values that occurs in any participating table is one row of
`$SynN`, numbered in first-occurrence order; its `$SynN` value is that
number. The participating tables lose the shared fields and gain `$SynN`.

4.3.3. A synthetic key must not create a loop. If it would, loading fails
as in §4.4.

4.3.4. Until LT-231 is done, `Model.Check` reports the condition as not
implemented.

### 4.4 Circular references

4.4.1. If the table graph has a cycle, loading must fail with an error that
names every table on one cycle, sorted by name.

4.4.2. A script may mark tables as loosely coupled (`LOOSEN TABLE name;`).
A loosely coupled table takes part in its own field states but does not
pass selections across itself. *(Task LT-236.)*

### 4.5 Groups

4.5.1. Tables connected through the table graph form a group. Selections in
one group never change states in another.

## 5. Selection semantics

### 5.1 Selections

5.1.1. A selection set maps fields to non-empty sets of symbols. A field not
in the map has no selection.

5.1.2. Selection sets are values. Every operation returns a new set.

### 5.2 States

Every symbol of every field has exactly one state:

| State | Code | Colour | Meaning |
|---|---|---|---|
| selected | S | green | selected, and associated with the selections in other fields |
| possible | P | white | field has no selection; value associated with all selections |
| alternative | A | light grey | not selected; would be possible if this field's own selection were removed |
| excluded | X | grey | none of the above |
| selected-excluded | E | pale green | selected, but not associated with the selections in other fields |

### 5.3 Definition

5.3.1. **The virtual table.** For each group, the model stands for one
virtual table: the full outer natural join of the group's tables along
their key fields. Because the table graph of a group is a tree (§4.3,
§4.4) and join conditions never match a missing value, the result does not
depend on join order. A row of a table with no partner across a key appears
once, with missing values for the fields of the other side.

5.3.2. **Satisfying a selection.** A virtual row satisfies the selection in
field f if its value of f is not missing and is selected. Virtual rows of
other groups ignore f.

5.3.3. **Possible values.** For a field f with no selection, a symbol is
possible if it occurs in some virtual row that satisfies every selection,
and excluded otherwise.

5.3.4. **Fields with a selection.** For a field f with a selection, let R be
the virtual rows that satisfy every selection except f's own. A selected
symbol that occurs in R is selected; a selected symbol that does not is
selected-excluded. An unselected symbol that occurs in R is alternative;
otherwise it is excluded.

5.3.5. **No selections.** With no selections every symbol is possible.

5.3.6. Consequences worth knowing (all covered by fixtures):
a value with no partner in another table stays possible when its own table
is selected on (Cy in `02-star-orphans`); selecting such a value excludes
everything on the other side; selections do not cross groups
(`05-islands`).

### 5.4 Operations

5.4.1. `select(f, values)` replaces f's selection. Every value must exist in
f (resolved as in §3.2.3, so `3` finds the symbol `03`). An empty list
clears f.

5.4.2. `toggle(f, values)` adds each value that is not selected and removes
each that is. Removing the last value clears f.

5.4.3. `clear(f)` clears f. `clear-all` clears every field.

5.4.4. `select-excluded(f)` selects every symbol of f whose current state is
excluded or alternative. If there is none, nothing changes.

5.4.5. `select-possible(f)` selects every symbol of f whose current state is
possible, selected or alternative. If there is none, nothing changes.

5.4.6. A failed operation leaves the selection unchanged.

### 5.5 Locked fields

5.5.1. A locked field keeps its selection: `select`, `toggle`, `clear` and
`select-*` on it fail, and `clear-all` skips it. `unlock(f)` and
`unlock-all` remove locks. *(Task LT-601.)*

### 5.6 Alternate states

5.6.1. A model may hold any number of named selection sets besides the
default one. Each has its own states. Charts choose a set per measure
(§9.3). *(Tasks LT-621..LT-624.)*

### 5.7 Bookmarks

5.7.1. A bookmark is a named, saved selection set (including locks and
alternate states). Applying a bookmark replaces the current sets. Bookmarks
refer to values by text, so they survive reloads; values that no longer
exist are dropped with a warning. *(Task LT-611.)*

### 5.8 Search selection

5.8.1. `search(f, pattern)` selects the symbols of f matching the pattern:
`*` and `?` wildcards on text, case-insensitive; or numeric ranges
`>=10<20`. *(Task LT-702.)*

## 6. Load script language

### 6.1 Lexical structure

6.1.1. Scripts are UTF-8. Keywords are case-insensitive. Statements end with
`;`.

6.1.2. Comments: `// to end of line`, `/* block */`, and the statement
`REM anything;`.

6.1.3. Names: bare identifiers (letters, digits, `_ . $ @ #`, not starting
with a digit), `[bracketed names]`, or `"double-quoted names"`. Strings are
`'single-quoted'`; a doubled quote inside stands for one quote.

### 6.2 Statements

6.2.1. The executable statements are LOAD (with optional prefixes),
variables (LET, SET), control flow (IF, FOR, DO, SUB, CALL, EXIT SCRIPT),
DROP, RENAME, QUALIFY, UNQUALIFY, STORE, LOOSEN TABLE and TRACE.

6.2.2. A statement that is specified but not built must fail with a
not-implemented error naming its task, never be silently ignored.

### 6.3 Labels and table names

6.3.1. `Name:` before a LOAD names the table. Without a label the name is
the file's base name without extension, or `TableN` for INLINE (N is the
statement's ordinal among LOADs).

### 6.4 LOAD

6.4.1. **Field list.** `*` loads every source column. Otherwise a
comma-separated list of `expression [AS name]`. A bare name refers to a
source column. Expressions (§6.9) are task LT-205.

6.4.2. **Files.** `FROM 'path' (options)`. Paths are relative to the
script's directory and may not escape it. Options: `csv`/`txt` (format),
`header` (default) / `noheader` (columns named `@1`, `@2`, …),
`delimiter is 'c'` (default `,`), `snapshot` (§7.4). Cells are trimmed of
surrounding spaces. CSV quoting follows RFC 4180.

6.4.3. **INLINE.** `INLINE [ ... ]` reads the bracket body as CSV with the
same options. The body ends at the first `]`.

6.4.4. **WHERE.** A condition over source columns (before renaming).
Comparison is numeric when both sides are numbers, text otherwise.
Operators: `= <> < <= > >=`, `AND`, `OR`, `NOT`, parentheses.

6.4.5. **RESIDENT** `name` loads from a table already in the model.
*(LT-209.)*

6.4.6. **DISTINCT**, **GROUP BY**, **ORDER BY** as in SQL, applied to the
source rows. *(LT-206..LT-208.)*

6.4.7. **AUTOGENERATE n** produces n rows with no source columns, for use
with `RowNo()`. *(LT-215.)*

### 6.5 Table prefixes

6.5.1. `[INNER | LEFT | RIGHT | OUTER] JOIN [(table)]` joins the loaded rows
into the previous (or named) table on all common fields. `KEEP` filters
both tables the same way without merging them. *(LT-210.)*

6.5.2. `CONCATENATE [(table)]` appends rows to a table; missing fields
become missing values. *(LT-211.)*

6.5.3. `MAPPING LOAD` creates a two-column mapping table that is not part
of the model and is used by `ApplyMap` (§6.9). *(LT-212.)*

6.5.4. **Auto-concatenation.** A LOAD whose field set equals an existing
table's field set appends to it unless prefixed with `NOCONCATENATE`.
*(LT-214.)*

### 6.6 After the script

6.6.1. When the script ends, the loader drops mapping tables, creates
synthetic keys (§4.3) and checks for loops (§4.4).

### 6.7 Variables

6.7.1. `SET v = text;` stores text. `LET v = expression;` stores the result.
`$(v)` anywhere in a later statement is replaced by the variable's text
before the statement is lexed. *(LT-221, LT-222.)*

### 6.8 Control flow

6.8.1. `IF cond THEN … [ELSEIF …] [ELSE …] END IF`, `FOR i = a TO b [STEP
s] … NEXT [i]`, `FOR EACH v IN list … NEXT`, `DO [WHILE|UNTIL c] … LOOP`,
`SUB name(params) … END SUB`, `CALL name(args)`, `EXIT SCRIPT`.
*(LT-224..LT-226.)*

### 6.9 Expressions

6.9.1. Arithmetic `+ - * /`, string concatenation `&`, comparisons, logical
operators, and functions. Functions are evaluated per source row.

6.9.2. Required functions: `Upper Lower Trim Len Left Right Mid Index
Replace Num Text Round Floor Ceil Mod Fabs If Alt IsNum IsText Date Year
Month Day RowNo ApplyMap`. *(LT-205, LT-219, LT-220.)*

### 6.10 Other statements

6.10.1. `DROP TABLE t[, …];`, `DROP FIELD f [FROM t];`, `RENAME TABLE a TO
b;`, `RENAME FIELD a TO b;` *(LT-216, LT-217)*. `QUALIFY *|f, …;` prefixes
later field names with `table.`; `UNQUALIFY` exempts fields *(LT-218)*.
`STORE t INTO 'file' (snapshot);` writes a snapshot (§7.4) *(LT-241)*.

### 6.11 Grammar (implemented subset in bold)

```
script     = { statement } ;
statement  = [ label ":" ] load ";" | other ";" | "REM" text ";" ;
**load     = [ prefix ] "LOAD" fields source [ "WHERE" cond ] ;**
**fields   = "*" | item { "," item } ;**
**item     = name [ "AS" name ] ;**                  (expressions: LT-205)
**source   = "FROM" path [ format ] | "INLINE" "[" body "]" [ format ] ;**
**format   = "(" option { "," option } ")" ;**
**cond     = conj { "OR" conj } ; conj = neg { "AND" neg } ;**
**neg      = "NOT" neg | cmp ; cmp = "(" cond ")" | operand op operand ;**
**operand  = name | number | string | "-" number ;**
```

## 7. Storage

### 7.1 Bit-packed pointers

7.1.1. Each column stores one pointer per row into its field's symbol
table, packed into ceil(log2(cardinality)) bits (0 bits for one symbol).
When a later table grows a field past the width, every column of the field
is repacked.

### 7.2 Symbol tables

7.2.1. Symbols must be stored without one heap object per symbol: texts in
one byte arena with offsets, numbers in a float64 array, and a hash index
keyed by symbol identity. *(LT-103.)*

### 7.3 Compression

7.3.1. Columns may additionally use run-length encoding where runs pay off,
and tables may be reordered at load time to lengthen runs. Any encoding
must support random access in O(log n) and block decoding.
*(LT-111..LT-115, LT-123, LT-124.)*

### 7.4 Snapshot files

7.4.1. A snapshot file (`.lsnap`) stores one table: a header with magic
`LSNAP1`, version, row count and field names; then each field's symbols;
then each column's packed pointers; then a CRC-32 of everything before it.
Loading a snapshot must not re-parse values. *(LT-121, LT-122, LT-241, LT-242.)*

## 8. Fast engine

8.1. The fast engine must return exactly the states of the reference
implementation for every model and selection set the reference accepts.

8.2. It must not materialise the virtual table. The intended design is
propagation over the group's tree: semi-join reduction inside the subtree
that spans the selected tables, then outward propagation from that
subtree, each step a scan producing symbol bitmaps (see ARCHITECTURE.md).

8.3. It must use all available cores for scans over large tables, with
results independent of the number of cores.

8.4. It may cache per-field symbol bitmaps keyed by selection set.

## 9. Aggregation

9.1. A chart has dimensions (fields) and measures (expressions with
aggregation functions: `Sum Count Min Max Avg Only Concat`, with
`DISTINCT`).

9.2. **Scope.** An aggregation over field x is computed over the rows of
the table holding x that occur in some virtual row satisfying the
selections (and, per dimension cell, having the cell's dimension values).
Rows are counted once each, never once per virtual row.

9.3. **Set modifiers.** `Sum({<f = {'a','b'}, g = >} x)` evaluates with a
modified selection: listed fields replaced (`=`), cleared (empty), or
combined (`+=`, `-=`). `{1}` ignores all selections; `{StateName}` uses an
alternate state. *(LT-511..LT-514.)*

9.4. Dimensions show only values that are possible (or selected).

## 10. HTTP API

10.1. `GET /api/model` lists tables with row counts and fields.

10.2. `GET /api/fields` returns every field with up to 500 values in
display order and their states.

10.3. `POST /api/select` takes one operation `{"op", "field", "values"}`
(§5.4) and returns the new field states. Errors: 400 for bad input, 501
for unbuilt features (body names the task).

10.4. Reserved, answering 501 until built: `/api/bookmarks`,
`/api/states`, `/api/chart`, `/api/search`.

## 11. Generator

11.1. The generator builds models from a kind, a fact row count and a seed.
The same inputs must give the same model on every platform.

11.2. Kinds: `single` (one table), `star` (Facts with Dates, Products,
Stores, Customers), `snowflake` (star with normalised Products and Stores),
`loop` (a cycle; must fail to load), `synkey` (two tables sharing two
fields). Star and snowflake have orphans on both sides of keys: the last 3%
of products and customers never occur in Facts, and about 1% of fact rows
point at customer keys missing from Customers. Popular keys follow a
skewed power-law distribution.

## 12. Conformance

12.1. **Fixtures** (`tests/fixtures/*.json`) are small models with
selection steps whose expected states were worked out by hand. The
reference must pass all of them (`go test`). The fast engine is scored on
them by `latconform`.

12.2. **Random** compares the fast engine with the reference on generated
models with random operation sequences. A sequence passes only if every
step matches.

12.3. **Model checks** cover §4.3 and §4.4.

12.4. Adding a fixture: work every step out by hand first, write it down,
then run the reference. If they disagree, find out which is wrong before
committing.

## 13. Performance budgets

13.1. Budgets live in `tests/perf/budgets.json` and are measured by
`latbench` on 10 million generated fact rows. A budget is the 95th
percentile of computing every state of every field after the operation.

13.2. The headline bar: every recalculation on the star and snowflake
models must finish within its budget (at most 700 ms, most 300–500 ms) on
a 4-core machine.

13.3. Memory: packed column bytes and heap bytes per fact row must stay
under the listed maximums.

13.4. Budgets may be tightened, never loosened, except with a written
reason in the commit message.

## 14. Errors

14.1. Script errors carry line and column. Load errors name the table and,
where relevant, the row.

14.2. Not-implemented errors name their task (`not implemented: X (task
LT-NNN)`), so `grep -rn LT-NNN` finds both the code and the task.
