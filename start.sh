#!/bin/sh
# ARTEX supervisor start script (Linux / macOS / Docker ENTRYPOINT)
#
# Usage:
#   ./start.sh                       run in the foreground (Ctrl-C to stop)
#   nohup ./start.sh >artex.log 2>&1 &   run persistently in the background
#   ./start.sh -addr :9000           extra arguments are passed through to artex as-is
#
# It does exactly one thing: run artex and, once the process exits, decide by exit code whether to relaunch it.
#
#   0      user stopped normally  -> exit the loop
#   78     the agent isolation self-test refused the start (a setup problem, not a
#          crash) -> print the remedy and exit 78 without relaunching; with
#          ARTEX_HOLD_ON_REFUSAL=1 (set in the image) hold idle until stopped instead, so
#          Docker's restart policy does not restart the container into the same refusal
#   other  crash               -> rerun after backoff (1→2→4... up to 60 seconds)
set -u

cd "$(dirname "$0")" || exit 1

BIN=./artex
[ -x "$BIN" ] || { echo "[artex] executable $BIN not found" >&2; exit 1; }

MAX_DELAY=60

# Egress filter for the executor uid (metadata, host gateway, API port); see egress.sh.
# Never fatal: it logs loudly and carries on when the rules cannot be installed.
if [ -f ./egress.sh ]; then
	. ./egress.sh
	egress_apply "$@" || echo "[artex] egress: WARNING: filter setup failed" >&2
	# Re-resolves ARTEX_EGRESS_DENY_HOSTS/ALLOW_HOSTS in the background so a pod that
	# moves (a rescheduled database) is denied at its new address; stopped on exit.
	egress_refresh_start
	[ -n "$egress_refresh_pid" ] && trap 'kill "$egress_refresh_pid" 2>/dev/null' EXIT
fi

# The binary this script was started with. A crash relaunch refuses a binary that
# changed while it ran: when agent processes run unsandboxed (ARTEX_ALLOW_UNSANDBOXED=1,
# see SECURITY.md) they share this user and could replace ./artex, then crash the
# server to have their copy started. To run a new build (update.sh), stop artex and
# start this script again.
fingerprint() { cksum < "$BIN" 2>/dev/null; }
started_with=$(fingerprint)

# A marker from an earlier refusal in this container (docker restart reuses its
# filesystem) must not outlive the hold that wrote it; see the 78 case below.
rm -f /run/artex-refused 2>/dev/null

child=0
stopping=0

# Forward stop signals to artex itself.
#
# Under Docker this is required: docker stop sends SIGTERM only to PID 1 (this script),
# never to the child. Without forwarding, artex never sees the signal and cannot shut down gracefully; after 10 seconds it gets
# hard-killed by SIGKILL and any running task is cut off mid-flight.
forward() {
	stopping=1
	if [ "$child" -ne 0 ]; then
		kill -TERM "$child" 2>/dev/null || true
	fi
}
trap forward INT TERM

delay=1
while :; do
	"$BIN" "$@" &
	child=$!

	# A signal interrupts wait and makes it return >128. At that point the child is still shutting down gracefully;
	# wait must be called once more to get its real exit code.
	wait "$child"
	code=$?
	if [ "$code" -gt 128 ]; then
		wait "$child"
		code=$?
	fi
	child=0

	if [ "$stopping" -eq 1 ]; then
		echo "[artex] stopped"
		exit 0
	fi

	case "$code" in
		0)
			echo "[artex] exited normally"
			exit 0
			;;
		78)
			# server.ExitIsolationRefused: relaunching cannot fix it.
			cat >&2 <<'EOF'
[artex] start refused: the agent isolation self-test failed (see the [config] line above). Not relaunching.
[artex] Most common cause: data/, keys/ or skills/ bind-mounted from Docker Desktop (macOS,
[artex] Windows, WSL file sharing), which ignores Unix permissions, so agent processes could
[artex] write the server's keys. Use the named volumes of the stock docker-compose.yml (no
[artex] host-path mounts on /app/data, /app/keys, /app/skills). On Linux, host directories
[artex] must not be writable by uid 10001: see docker-compose.bind.yml.
[artex] Outside Docker (not a root server on Linux) the line above names the opt-in instead.
[artex] Do not "fix" this with -dev-insecure-no-isolation: it hands agents the JWT and secret keys.
EOF
			# A container restart policy (compose: restart: unless-stopped) would start the
			# container again and refuse again, forever. The image sets ARTEX_HOLD_ON_REFUSAL=1:
			# stay up and idle instead, so the remedy stays the last thing in the logs. docker
			# stop ends the hold; after fixing the mounts, docker compose up -d recreates it.
			if [ "${ARTEX_HOLD_ON_REFUSAL:-0}" = 1 ]; then
				echo "[artex] holding without relaunching (ARTEX_HOLD_ON_REFUSAL=1) so the container restart policy does not loop. Fix the mounts, then: docker compose up -d" >&2
				# Read by the image HEALTHCHECK: the container shows as unhealthy, not up.
				: >/run/artex-refused 2>/dev/null || true
				nap=0
				trap '[ "$nap" -ne 0 ] && kill "$nap" 2>/dev/null; exit 78' INT TERM
				while :; do
					sleep 3600 &
					nap=$!
					wait "$nap"
				done
			fi
			exit 78
			;;
		*)
			echo "[artex] abnormal exit (code=$code), restarting in ${delay}s" >&2
			sleep "$delay"
			if [ "$(fingerprint)" != "$started_with" ]; then
				echo "[artex] $BIN changed since this script started it; not relaunching an unverified binary. Start ./start.sh again to run the new build." >&2
				exit 1
			fi
			delay=$((delay * 2))
			[ "$delay" -gt "$MAX_DELAY" ] && delay=$MAX_DELAY
			;;
	esac
done
