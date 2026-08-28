#!/bin/bash
# Freeze-frame TUI QA: run the real server + TUI inside a headless tmux pane,
# drive it with scripted keys, and capture each screen to a text file.
#
#   ./qa.sh [outdir]           # default frames: /tmp/cardgame-frames
#
# Each scene = one .txt file, exactly what a terminal at 110x32 would show.
set -e
cd "$(dirname "$0")"

OUT="${1:-/tmp/cardgame-frames}"

PORT="${CARDGAME_PORT:-8091}"
while lsof -iTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1; do PORT=$((PORT + 1)); done

go build -o /tmp/cardgame-qa-server . || exit 1
PORT="$PORT" /tmp/cardgame-qa-server >/tmp/cardgame-qa-server.log 2>&1 &
SPID=$!
cleanup() {
  tmux kill-session -t cardqa 2>/dev/null || true
  kill "$SPID" 2>/dev/null || true
}
trap cleanup EXIT

for i in $(seq 1 50); do
  if curl -sf "http://localhost:$PORT/api/presets" >/dev/null; then break; fi
  if ! kill -0 "$SPID" 2>/dev/null; then echo "server died:"; tail -5 /tmp/cardgame-qa-server.log; exit 1; fi
  sleep 0.2
done

rm -rf "$OUT"; mkdir -p "$OUT"

tmux kill-session -t cardqa 2>/dev/null || true
tmux new-session -d -s cardqa -x 110 -y 32 -e TERM=xterm-256color
tmux send-keys -t cardqa "cd $(pwd) && go build -o /tmp/cardgame-qa-tui ./tui && /tmp/cardgame-qa-tui -server http://localhost:$PORT -pace 20" C-m

snap() { # snap <name> <wait-seconds>
  sleep "${2:-1.5}"
  tmux capture-pane -t cardqa -p >"$OUT/$1.txt"
  echo "$1 fg=$(tmux display-message -p -t cardqa '#{pane_current_command}' 2>/dev/null) procs=$(pgrep -f cardgame-qa-tui | wc -l | tr -d ' ')" >>"$OUT/trace.log"
}
keys() { echo "KEYS [$*]" >>"$OUT/trace.log"; tmux send-keys -t cardqa "$@"; }
# assert <frame> <substring> — records PASS/FAIL in trace.log
assert() {
  if grep -q "$2" "$OUT/$1.txt"; then echo "PASS $1 ~$2" >>"$OUT/trace.log"
  else echo "FAIL $1 ~$2" >>"$OUT/trace.log"; fi
}
# nav_until <frame-substring> — press Down until the cursor row matches.
# One extra check after the loop: the last press may render after the final grep.
nav_until() {
  for _ in $(seq 1 13); do
    if tmux capture-pane -t cardqa -p | grep -q "$1"; then return 0; fi
    keys Down; sleep 0.18
  done
  sleep 0.3
  tmux capture-pane -t cardqa -p | grep -q "$1"
}

snap 01-menu 2

# Start first preset from the menu.
keys Enter
snap 02-game-start 2.5

# Bot is pace-throttled (-pace 20 ≈ one action per 2s) so mid-game scenes
# stay framed. Wait until a turn bubble shows a play summary, i.e. the engine
# has actually processed actions (turn_end text only shows inside open bubbles).
TURN_LOGGED=0
for _ in $(seq 1 40); do
  if tmux capture-pane -t cardqa -p | grep -q " play · "; then TURN_LOGGED=1; break; fi
  sleep 0.25
done
[ "$TURN_LOGGED" = 1 ] || echo "WARN no completed play within 10s" >>"$OUT/trace.log"
snap 03-game-mid 0

# ── History browser: drill into the log's turn bubbles ──
keys Down              # focus HISTORY (board is the boot focus)
keys Enter             # zoom the panel full-screen
snap 20-hist-zoom 0.5
assert 20-hist-zoom "Turn 1"
keys Up Up             # walk to the oldest turn bubble
keys Enter             # open it in place
snap 21-hist-open 0.5
assert 21-hist-open "played"
keys Down              # cursor onto an event row → INFO re-lenses to that card
keys Escape            # unzoom; selection persists in the small panel
snap 22-hist-info 0.5
assert 22-hist-info "score"

keys q
sleep 0.7

# ── Shop scenes: boot straight into the merchant with a fresh deck ──
# Merchant type re-rolls on EVERY /merchant fetch (even same deck), so the
# only honest probe is the rendered screen. Retry decks until one shows a
# scavenger service.
FOUND=""
for _ in $(seq 1 30); do
  DECK=$(curl -s -X POST "http://localhost:$PORT/api/quickstart" |
    python3 -c "import sys,json;print(json.load(sys.stdin)['deck_ids'][0])")
  [ -z "$DECK" ] && continue
  curl -s -X POST "http://localhost:$PORT/api/decks/$DECK/currency" \
    -H 'Content-Type: application/json' -d '{"amount":25}' >/dev/null
  keys "/tmp/cardgame-qa-tui -server http://localhost:$PORT -shop $DECK" C-m
  sleep 1.5
  if tmux capture-pane -t cardqa -p | grep -q "🗑️"; then
    FOUND=1
    { echo "== loop matched, pane head:"; tmux capture-pane -t cardqa -p | head -5; } >>"$OUT/trace.log"
    break
  fi
  # ctrl+c, not q: q now exits the shop scene to the menu (panel-owned key),
  # leaving the app alive — the next launch line would type INTO it.
  keys C-c; sleep 0.5
done
if [ -z "$FOUND" ]; then echo "no scavenger merchant in 30 decks"; exit 1; fi

# The loop leaves the matched TUI running in the pane — do NOT relaunch;
# anything typed here lands inside the live app as keystrokes.
snap 04-shop-services 0.3
snap 04-shop-services 0.3
assert 04-shop-services "Services:"

# Scavenger merchant sells the draw-3 service — cursor already on it.
keys Enter
snap 06-scavenger-empty 0.4
assert 06-scavenger-empty "Scavenger's Pick"
keys Right Right
snap 07-scavenger-selected 0.4
assert 07-scavenger-selected "Sell "
keys Escape

keys b
snap 08-street-browse 1
assert 08-street-browse "STREET SHOP"

# Top row is always farmer (12💰 ≤ 25 seeded) → confirm prompt is guaranteed.
for _ in $(seq 1 12); do keys Up; done
keys Enter
snap 09-street-confirm 0.4
assert 09-street-confirm "(y/n)"
keys y                  # buy → success toast, stock drop, coins drop
snap 10-street-bought 0.8
assert 10-street-bought "Bought "

# Walk to farmer_lord (40💰) — now unaffordable with ~13 left.
if nav_until "▶ 👑"; then
  keys Enter
  snap 11-street-cant-afford 0.4
  assert 11-street-cant-afford "more for"
else
  tmux capture-pane -t cardqa -p >"$OUT/navfail-debug.txt" 2>/dev/null || true
  echo "SKIP no farmer_lord in inventory" >>"$OUT/trace.log"
fi

keys Escape
keys c
snap 12-contacts 0.6
assert 12-contacts "Contacts:"
keys C-c
sleep 0.5

echo "frames written to $OUT:"
ls "$OUT"
