# bbot module tools pinned (c-2af578)

Linked from HANDOFF.md (Current state, Known issues, Decisions).

## State

**2026-11-24 — bbot tool pins (`c-2af578`, in review).** The image no longer runs `bbot --install-all-deps`.
Module tools come from `docker/bbot-tools.lock` (SHA-256 per asset and arch, matched to GitHub's asset
digests, the publisher's checksums, or Homebrew for jadx), installed by `docker/bbot-tools.sh` into
`/opt/bbot/tools`, with root's `~/.bbot/tools` linked there. massdns, masscan and medusa are built from
pinned commits. Module deps_pip are in the hashed `docker/bbot-requirements-*.txt`, retire.js installs by
`npm ci --ignore-scripts` from `docker/retirejs`, and Chromium and the JRE come from Debian apt. The build
fails when bbot's module versions drift from the lock (`check-versions`). A `--network=none` step dry-runs
20 modules with `--no-deps`. Verified 2026-11-24: the full image built on Docker Desktop arm64, and the old
dry-run set shows no Installing/ERRR. 2026-11-29, after merging main: the full image built
again on arm64, including c-1229ff's executor check (gowitness and fingerprintx events from an empty home,
no ansible/galaxy). Not run: an amd64 build. masscan is still built
(as bbot did) even though `portscan` is unsupported for the executor (c-18c9c6). Executor scans get the tools through c-1229ff's home seed (`docker/bbot-home.sh`, on main).

## Gotcha

- **bbot tool versions are pinned in `docker/bbot-tools.lock`:** bumping bbot fails the image build
  (`check-versions`) until the lock rows and `docker/bbot-requirements.in`'s deps_pip list are updated.
  Module setup still downloads scan-time data (wordlists, nuclei templates, the retire.js repo).

## Decision

- **2026-11-24** — c-2af578: replace bbot's installer rather than feed it pins. Its Ansible `unarchive` tasks
  re-download with no checksum hook, so pinning inside it would mean patching bbot. The image installs the same
  tools from a lock and never runs the installer (scans already pass `--no-deps`). It reuses the image's Node 22
  and nuclei, uses Debian chromium on both arches, and marks bbot's core-deps step done so it never calls
  ansible-galaxy. The offline dry run leaves out nuclei/dnsbrute/medusa/retirejs/webbrute_shortnames because their
  setup fetches scan-time data.
