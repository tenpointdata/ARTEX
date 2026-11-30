# E5 artifact lifecycle gaps (c-f4115c)

Branch `ej/20261124-133353-5aceb1`, hand-off `h-2d8bcf`. Operator-facing behaviour is in
`docs/GOVERNANCE.md` (Roles; Authorization artifact). This note keeps what changed and why.

## What changed

1. **Archive and restore:** task archives snapshot `engagement_authorizations`. Archiving keeps the rows
   with the task stub; restore re-creates missing versions (audit actor `archive-restore`) and keeps a
   database version that differs from the archive, with a restore warning (`db/task_archives_restore.go`).
2. **Gate required:** `AddAuthorization` turns `target_gate` on in the same transaction;
   `PATCH /api/tasks/{id}` with `target_gate:false` answers 409 (`db.ErrTargetGateRequired`, checked under
   the task row lock); a child spawned under an artifact is gated.
3. **Expiry:** the scheduler pauses running/queued tasks whose newest version is revoked or past
   `not_after` (`server/authorization_expiry.go`, cause `authorization_ended`); a revocation pauses at
   once; resume answers 409 until a version that has not ended is stored.
4. **Password self-service:** `POST /api/auth/change-password` serves console users (compare-and-swap on
   the session's user version, 409 on a race; a wrong current password is 403 like the bootstrap path,
   c-5018f6). The change ends every session of the user; the dialog signs out.
5. **SSE cost:** in-stream re-checks use `db.CachedUser` (2 s); the first check of a request is uncached.
6. **Artifact lookup cost:** the gate reads `db.CachedAuthorization` (2 s per task), invalidated after
   commit by `AddAuthorization` and restore. Both caches use the generic `memo/` package.

Tests: `db/authorization_lifecycle_test.go`, `db/task_archives_authorization_pg_test.go`,
`server/authorization_lifecycle_pg_test.go`, `server/user_password_pg_test.go`, `memo/memo_test.go`
(key assertions mutation-checked). Not checked: a live task paused by the scheduler at `not_after`.
Not backfilled: artifacts stored before this change on a task with the gate off (pre-release data only).
Follow-up: `c-01377e` (the UI should explain the two new 409s).

## Decisions

an artifact *forces* the target gate (refuse turning it off,
  409) rather than recommending it, because with the gate off the scope sees only declared targets and
  platform dials. Expiry/revocation pauses the task (unconditionally, no setting) and blocks resume until
  a new version: pausing is reversible and the gate already refuses every target call. A window that
  has not started does not pause. Password self-service extends the existing `/api/auth/change-password`
  instead of adding `/api/users/me/password`: the UI already calls it and it is already rate-limited.
  Archives keep the artifact rows with the stub (gate still applies on restore; no DELETE audit noise)
  and carry them in the package; restore re-creates missing versions under its own audit actor using
  `SET CONSTRAINTS trg_engagement_authorizations_audit IMMEDIATE` for that one insert (0018 reads
  `artex.actor` at commit, so a transaction-wide actor would relabel the restored intercept rows).
  Caches: one generic `memo` package (TTL + race-safe invalidation), 2 s, invalidated by every write
  through `db`; the first auth check of a request stays uncached.
