# Docker: named volumes and isolation refusal (c-775dc2, c-965b0e)

Moved from HANDOFF.md Current state on 2026-11-29 (size budget).

- Docker Compose keeps `/app/data`, `/app/keys`, `/app/skills` in named volumes (`artex_data`,
`artex_keys`, `artex_skills`), not `./data` etc. (card `c-775dc2`, branch `ej/20261123-192351-fab3f4`).
Docker Desktop file sharing ignores Unix permissions, so bind mounts let the executor write the key
dir and the isolation self-test refused the start. `docker-compose.bind.yml` restores host dirs on
Linux only. A refused isolation start exits 78; `start.sh` prints the remedy and does not relaunch.
In the image (`ENV ARTEX_HOLD_ON_REFUSAL=1`) it then holds idle until `docker stop` and writes
`/run/artex-refused` (root-only); the image `HEALTHCHECK` reports unhealthy while that marker exists
or `/api/health` stops answering, and start.sh clears a stale marker at start (card `c-965b0e`).
Outside Docker it exits 78 as before. Verified 2026-11-24 on Docker Desktop arm64 with a fresh image
build: host bind mounts give `Up (unhealthy)` with 0 restarts over 2+ min, remedy as the last log
lines, `docker stop` in 1 s (exit 78, stays exited); named volumes give `Up (healthy)`; a planted
marker is gone after `docker restart`; uid 10001 cannot create files in `/run`.
Not run: a Docker daemon restart or host reboot with a held container (expected: unless-stopped
starts it, it refuses and holds again). Linux bind-mount path: documented, not run on a Linux host.
`update.sh` copies an old `./keys`/`./data`/`./skills` into the volumes once;
`scripts/backup.sh --with-data/--with-keys` archive from inside the container.
