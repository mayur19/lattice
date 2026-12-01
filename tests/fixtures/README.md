# Selection fixtures

Each file is a small model and a sequence of selection steps. The expected
state of every value of every field after each step was worked out by
hand, following SPEC §5.3, before any code was run.

## Format

```json
{
  "name": "chain",
  "description": "What this fixture is about.",
  "tables": [
    {"name": "Customers", "fields": ["Cust", "Country"], "rows": [["Ann", "NL"]]}
  ],
  "steps": [
    {"ops": [{"op": "select", "field": "Country", "values": ["NL"]}],
     "expect": {"Cust": "Ann:P", "Country": "NL:S"}}
  ]
}
```

- Cells are parsed like loaded data: `03` is the number 3.
- Steps are cumulative: each starts from the selection the previous one
  left.
- `expect` must list every field, and for each field every value, as
  `value:code`. Codes: `S` selected, `P` possible, `A` alternative, `X`
  excluded, `E` selected-excluded.
- Operations: `select`, `toggle`, `clear`, `clear-all`, `select-excluded`,
  `select-possible` (SPEC §5.4).

## Working a fixture by hand

1. Write out the virtual table: the full outer join of the tables along
   their shared fields. Rows with no partner appear once, with blanks for
   the other side.
2. For each step, mark which virtual rows satisfy every selection.
3. Fields without a selection: values in marked rows are `P`, others `X`.
4. Fields with a selection: re-mark ignoring that field's own selection.
   Selected values in those rows are `S`, other selected values `E`;
   unselected values in those rows are `A`, the rest `X`.

`02-star-orphans.json` is a good one to read first; its virtual table has
six rows.

## Checks

`go test ./internal/conformance` requires the reference implementation to
pass every step of every fixture. `make conformance` scores the fast engine
on them.
