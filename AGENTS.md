# Working on DBNyawit

PRD.md decides scope. Library versions may differ from it (docs/decisions/0001).

## Rules that protect user data

- Never retry a write. If the outcome is not known, report `unknown-outcome`.
- Never change the SQL a user typed: no added LIMIT, no naive split on `;` or `GO`.
- Values go in as parameters. Identifiers go through the adapter's `Quote`.
- Read-only mode denies what it cannot classify. New statement kinds need a case in `TestReadOnlyGuard`.
- Database values cross the bridge as text (`domain.Cell`), never as JavaScript numbers.
- Never log SQL, parameters, rows or secrets. Secrets live only in the system credential store.
- No plaintext password fallback, no skipping of certificate or host key checks.
- Tests use the disposable servers in `tests/docker-compose.yml` and synthetic data. Never a real server.

## Where things are

- `internal/adapter`: everything that differs per engine. Services must not test for an engine by name when an adapter method can answer.
- `internal/app`: the facade for the interface. After changing a method, update `frontend/src/bindings/api.ts`; `TestBindings` checks both.
- `frontend/src/app/actions.ts`: user actions. Components do not write SQL.
- `changeSettings` is the only way to store settings. It keeps quick changes in order.

## Before a change is done

- `gofmt -l .`, `go vet ./...`, `go test -race ./internal/...`
- `npm run typecheck`, `npm run lint`, `npm test` in `frontend`
- `DBN_INTEGRATION=1 go test -race ./tests/integration` when database code changed
- `scripts/e2e.sh` when the interface changed. Always use the script: the tests change the seeded data, and it seeds again first.
- Update docs/requirements.md and CHANGELOG.md. Write "Tested" only for what ran.

## Texts

Everything a user reads, including CHANGELOG.md since rc.5, is informal Indonesian ("kamu"), see `docs/decisions/0007-indonesian-interface.md`. Never compare the text of a message in code; use codes and state names.
