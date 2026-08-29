#!/usr/bin/env bash
# One-command v2 launch: rebuild + relaunch the API server, then rebuild +
# launch the TUI. Stale servers on the port are killed first so the TUI never
# talks to old code.
#
# Usage:  cd v2 && ./run.sh             # human (P0) vs bot (P1)
#         cd v2 && ./run.sh -game <id>  # spectate an existing game
set -u

cd "$(dirname "$0")"

PORT="${CARDGAME_PORT:-8080}"
PIDFILE=/tmp/cardgame-server.pid
SERVER_LOG=/tmp/cardgame-server.log
BIN=.bin

mkdir -p "$BIN"

echo "==> rebuild server"
go build -o "$BIN/server" .

echo "==> rebuild tui"
go build -o "$BIN/tui" ./tui

echo "==> stop stale server on port $PORT"
# Old run.sh instances record their PID here; kill it first.
if [ -f "$PIDFILE" ]; then
	old=$(cat "$PIDFILE" 2>/dev/null || true)
	rm -f "$PIDFILE"
	if [ -n "$old" ] && kill -0 "$old" 2>/dev/null; then
		kill "$old" 2>/dev/null || true
		wait "$old" 2>/dev/null || true
	fi
fi
# Fallback: kill whatever is still listening IF it looks like our game server
# (go run cache binary or a prior .bin build). Unrelated holders are left
# alone — the new server will fail to bind and the log will say so.
pids=$(lsof -ti "tcp:$PORT" 2>/dev/null || true)
for p in $pids; do
	cmd=$(ps -p "$p" -o command= 2>/dev/null || true)
	case "$cmd" in
		*cardgame*|*go-build*|*".bin/server"*)
			kill "$p" 2>/dev/null || true
			;;
		*)
			echo "  port $PORT held by unrelated pid $p ($cmd) — leaving it"
			;;
	esac
done
[ -f "$SERVER_LOG" ] && rm -f "$SERVER_LOG"

"$BIN/server" >"$SERVER_LOG" 2>&1 &
SERVER_PID=$!
echo "$SERVER_PID" >"$PIDFILE"

cleanup() {
	kill "$SERVER_PID" 2>/dev/null || true
	wait "$SERVER_PID" 2>/dev/null || true
	rm -f "$PIDFILE"
}
trap cleanup EXIT INT TERM

# Probe until the NEW server answers (any HTTP status counts as "up").
for _ in $(seq 1 60); do
	code=$(curl -s -o /dev/null -w "%{http_code}" "http://localhost:$PORT/api/games/x/state" 2>/dev/null || true)
	if [ -n "$code" ] && [ "$code" != "000" ]; then
		break
	fi
	if (echo >"/dev/tcp/localhost/$PORT") 2>/dev/null; then
		break
	fi
	sleep 0.25
done

echo "server ready (pid $SERVER_PID), launching TUI…"
"$BIN/tui" "$@"