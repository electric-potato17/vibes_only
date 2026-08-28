#!/bin/bash
# One-command v2 launch: start the API server in the background, wait for it to
# accept connections, then run the TUI. The server is killed when the TUI exits.
#
#   Usage:  cd v2 && ./run.sh              # human (P0) vs bot (P1)
#           cd v2 && ./run.sh -game <id>   # spectate an existing game (watch AI v AI)
#
# Set CARDGAME_PORT to pin a port; otherwise 8080 is used, or the next free
# port above it if something else already holds it.
set -u

cd "$(dirname "$0")"

SERVER_LOG=/tmp/cardgame-server.log

PORT="${CARDGAME_PORT:-8080}"
while lsof -iTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1; do
	PORT=$((PORT + 1))
done

PORT="$PORT" go run . >"$SERVER_LOG" 2>&1 &
SERVER_PID=$!

cleanup() {
	kill "$SERVER_PID" 2>/dev/null || true
	wait "$SERVER_PID" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

# Probe until OUR server answers on the chosen port.
for _ in $(seq 1 60); do
	# Server died (e.g. compile error, bind failure) — don't launch into a
	# stranger's API that happens to listen somewhere.
	if ! kill -0 "$SERVER_PID" 2>/dev/null; then
		echo "cardgame server failed to start — last log lines:"
		tail -5 "$SERVER_LOG"
		exit 1
	fi
	code=$(curl -s -o /dev/null -w "%{http_code}" "http://localhost:$PORT/api/games/x/state" 2>/dev/null || true)
	if [ -n "$code" ] && [ "$code" != "000" ]; then
		break
	fi
	sleep 0.25
done

echo "server ready (pid $SERVER_PID, port $PORT), launching TUI…"
go run ./tui -server "http://localhost:$PORT" "$@"
