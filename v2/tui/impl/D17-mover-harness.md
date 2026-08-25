# D17 — mover + uitest harness

Package: `tui` (root) · Builds on: D16 · Port from: `tui/model.go` `autoMove`, `tui/uitest.go` (adapt), `tui/e2e_test.go` (adapt)

## Part A — Mover policies

```go
// RandomBot: plays ONE random hand card for the player whose turn it is;
// ends turn on empty hand. Paces itself: acts at most every 3rd poll
// (count polls internally via a closure counter) so humans can watch.
func RandomBot() Mover

// BothSides: spectate config — always acts for g.CurrentTurn.
func BothSides() Mover
```

Rules: read-only over the world; nil/empty world → (0, nil); game_over →
(0, nil); return the PLAYER who acts plus the action (root stamps nothing
extra). No HTTP here.

Tests: table over fixture worlds (my turn, their turn, empty hand,
game_over, pacing counter).

## Part B — uitest harness

Port `uitest.go`: drive an App headless via stdin line protocol, print
rendered screens.

Protocol (keep legacy commands, adjust to new App):
- `key <k>` — inject tea.KeyMsg
- `tick [n]` — force n tickMsgs (pump runs; with fake server, scripted)
- `screen` — print current View()
- `quit`

The harness must construct the App against a FAKE server (httptest with a
scenario script), so screens are deterministic — no wall clock, fixed tick
counts.

## Tests

- `TestHarnessScript`: feed a scripted game; assert screen contains header +
  hand chips after setup; after `key space`+`key enter`+`tick 2` board gains
  a card.
- `TestReplayScrubScreen`: play events exist; `,` changes the animation strip
  lines while boards stay identical (animation-only boundary!).
- e2e (`e2e_test.go` port): real server binary if available (`go run .`),
  else skip; full quickstart → several plays → game reaches a state where
  View contains "YOUR TURN" or "BOT'S TURN".

## Done when

Harness drives the new App end-to-end deterministically; legacy model/view
files deleted from the package; `go build ./... && go test ./...` clean from
`v2/tui`.
