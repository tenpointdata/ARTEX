# c-ea60a0 — one scanner parser per format (E2 follow-up)

**State (2026-11-29, in review).**

- The agent's `ingest_scan_output` (`agent/scan_ingest.go`) adapts a `scanimport.Result` into
  insert_assets items and tool_output facts. Its own nmap, nuclei, httpx and ffuf parsers are gone,
  and it also reads `zap-json`, `burp-xml` and `sarif`. It still creates no findings. Target text
  stays inside the Go-quoted fact detail. Informational results reach it as facts through
  `scanimport.Options{KeepInformational: true}`; operator imports still drop them.
- `scanimport` gains `httpx-jsonl` and `ffuf-json` (assets only, lane `runtime`). Assets carry typed
  `Status`/`Length` and untrusted `Title`/`Tech`/`Detail`; operator imports write status, title
  and tech.
- `scanimport.URL`/`Origin` drop the default port and a bare `/` path, so nmap's `http://ip:80` and
  nuclei's `http://ip` are one asset.
- A ZAP instance's `param` is hashed into the finding key, only when it is set.
- Migration **0034** `finding_import_links` adds a link row for every import that reports a
  finding, including a re-import into the same task (no new finding) and a cross-task import. The
  finding is never touched. `FindingImportSource.imports` lists them. It was renumbered from 0023
  on landing, because main took 0023–0033.
- Verified on 2026-11-24 against Postgres 16 with `go test -p 1 ./scanimport ./agent ./db ./server`;
  the only failure was the macOS SOCKS5 `127.0.0.2` test. The tests were re-run after the
  2026-11-29 merge (see the commit).
- Open: the web UI does not show `imports` on the finding provenance yet.

**Decisions.**

- The ZAP param is part of the key because one rule through two parameters is two things to fix.
  Hashing it in only when set leaves every other key unchanged.
- Re-imports get a link row rather than an edit of the finding or of `finding_import_sources`, which
  keeps the first import.
- The agent keeps informational results through a parse option, not a second parser. `over_cap`
  counts dropped items; `events` counts records read.
