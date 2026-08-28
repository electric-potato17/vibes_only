#!/bin/bash
# One-command v2 launch: start the API server in the background, wait for it to
# accept connections, then run the TUI. The server is killed when the TUI exits.
#
#   Usage:  cd v2 && ./run.sh        # human (P0) vs bot (P1)
#           cd v2 && ./run.sh -game <id>   # spectate an existing game (watch AI v AI)
#
set -u

cd "$(dirname "$0")"

SERVER_LOG=/tmp/cardgame-server.log
go run . >"$SERVER_LOG" 2>&1 &
SERVER_PID=$!

cleanup() {
	kill "$SERVER_PID" 2>/dev/null || true
	wait "$SERVER_PID" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

# Probe until the server answers (any HTTP status counts as "up").
for _ in $(seq 1 60); do
	code=$(curl -s -o /dev/null -w "%{http_code}" "http://localhost:8080/api/games/x/state" 2>/dev/null || true)
	if [ -n "$code" ] && [ "$code" != "000" ]; then
		break
	fi
	# fall back to a TCP-level check
	if (echo > /dev/tcp/localhost/8080) 2>/dev/null; then
		break
	fi
	sleep 0.25
done

echo "server ready (pid $SERVER_PID), launching TUI…"
go run ./tui "$@"
