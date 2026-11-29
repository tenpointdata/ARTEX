# Migration version collisions (c-c18f43)

Moved out of `HANDOFF.md` (size budget). Card `c-c18f43`.

## Gotcha

- **Migration numbers collide across unmerged branches** (card `c-c18f43`). `db/migrate.go` refuses a
  duplicated version, and the runner refuses a pending version below the newest applied one, so a
  branch's new migration must be numbered **above main's newest** when it lands (renumber it then;
  it is unpublished until applied on a database). `scripts/check-migration-versions.sh [BASE]` checks the
  working tree (run by `scripts/verify.sh` and the `migration-versions` CI job on PRs) and names the next
  free number; `--branches` reports every local `ej/*` branch. `db/migrate_test.go` now derives its
  expected rows from the embedded files, so adding a migration needs no test edit. As of 2026-11-29
  main's newest is **0032** (`0032_task_files`); the earlier 0017/0021/0023/0026 clashes were renumbered
  on main (0026–0031). Run `scripts/check-migration-versions.sh --branches` for what is still pending.

## Decision

- **2026-11-24 — migration versions are checked, not reserved** (c-c18f43). A reservation ledger would
  itself conflict across branches and cannot stop a stale branch; instead a PR check fails a migration
  not numbered above the base's newest, judged against the base tip, while edits/deletions are judged
  against the merge-base so a branch that is merely behind passes with a note. The migrate test reads the
  expected list from `loadMigrations`, removing the line every migration branch used to conflict on.

## Tooling

- `scripts/check-migration-versions.sh [BASE]` checks the working tree against BASE (default: local
  `main` when it contains `origin/main`, else `origin/main`). Run by `scripts/verify.sh` and the PR-only
  CI job `migration-versions`. Self-test: `scripts/test-check-migration-versions.sh`.
- `scripts/check-migration-versions.sh --branches [BASE] [GLOB]` reports every local `ej/*` branch's
  pending migrations and cross-branch version clashes (read-only).
