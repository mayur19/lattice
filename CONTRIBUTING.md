# Contributing to Lattice

Thanks for helping. Lattice is a small codebase with a precise spec, and we
would like to keep it that way.

## Picking something to work on

All open work is in [`docs/TASKS.md`](docs/TASKS.md). Each task cites the
SPEC sections it implements, lists its dependencies, and says how we will
know it is done. `make conformance` prints which tasks block the most
failing cases, which is a good way to choose.

If you want to do something that is not a task, open an issue first so we
can agree on the spec change.

## Ground rules

- **Standard library only.** No third-party Go modules. The UI may depend on
  TypeScript and nothing else at runtime.
- **The spec comes first.** If you need to change behaviour, change
  `docs/SPEC.md` in the same pull request and explain why.
- **The reference stays simple.** `internal/reference` must remain obviously
  correct. Do not optimise it.
- **Fixtures are worked by hand.** A fixture's expected states must be
  worked out on paper before running any code. If the reference disagrees,
  find out which is wrong; do not copy the reference's output into the
  fixture.
- **Budgets only get tighter.** Loosening a budget in
  `tests/perf/budgets.json` needs a written reason in the commit message.
- **Unfinished means loud.** Code paths that are specified but not built
  return `notimpl.New("LT-NNN", ...)`; never silently ignore input.

## Before sending a change

```sh
make check          # gofmt, go vet, go test
make conformance    # note the before/after numbers
make bench-small    # or make bench if you touched the engine
cd web && npm run build   # if you touched the UI
```

Put the conformance and benchmark numbers, before and after, in the pull
request description.

## Style

- Small packages with clear ownership. Files under about 400 lines.
- Errors carry context (`fmt.Errorf("table %s: %w", name, err)`).
- Values are immutable where practical; selection sets always are.
- Commit messages follow `type: summary` (`feat`, `fix`, `test`, `docs`,
  `perf`, `refactor`, `chore`).

## Licence

By contributing you agree that your contributions are licensed under the
MIT licence in [LICENSE](LICENSE).
