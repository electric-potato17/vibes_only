# D13 — hand view + keymap

Package: `tui/panel` · Builds on: D02, D12 · Port from: `tui/model.go` handFocus key cases, `tui/view.go` `handView`/`handBox` body

Wires Hand's state ops to keys and renders chips + caret row.

## API

```go
// HandleKey lives on *Hand (satisfies panel.Panel alongside View).
func (h *Hand) Active(g *api.GameState) bool   // len(hand) > 0
func (h *Hand) HandleKey(g *api.GameState, k string) *api.Action
func (h *Hand) View(g *api.GameState, w, h int) string
```

## Keymap (zoomed-in semantics — arrows DO reach here)

| Key | Effect |
|---|---|
| left/right/h/l | 1 selected → `Shift(±1)`; else `MoveCaret(±1)` |
| space | Toggle at caret |
| 1–9 | jump caret to n−1 and toggle it |
| enter | PlayPayload ok → emit play_hand action |
| e | ≤1 selected, my turn, not game_over → emit end_turn |
| x | exactly 2 selected → SwapSel |

## Rules

1. Empty hand: View shows dim "(empty — end turn to draw)". Every key
   no-ops EXCEPT `e` — ending the turn is how an empty hand draws, so it
   passes through the normal guards (my turn, not game_over).
2. Emit-time turn guard lives HERE via PlayPayload's ok.
3. View: chips from DISPLAY order (perm-applied). Chip label =
   `ui.Pad(fmt.Sprintf("%d %s %s", displayIdx+1, icon, name), chipWidth)`.
   Styles: selChip for selected IDs, plain chip otherwise. CaretRow under
   caret when it falls in the rendered range. Content only — the box is
   layout's.
4. Numbers beyond hand size are ignored.

## Tests

- `TestArrowsNavigate`: no selection, right×3 moves caret 3.
- `TestShiftVsCaretModes`: identical keypress, different behavior by sel count.
- `TestEnterEmits`: valid state returns action with type play_hand,
  hand_indices matching display positions of selected IDs, hand_order = full
  display order.
- `TestEnterBlockedOffTurn`: nil action when opponent's turn.
- `TestDigitSelect`: "3" toggles third card + parks caret there.
- `TestEndTurnEmit`: e with clean selection emits end_turn; with 2 selected
  does not.
- `TestEmptyHandNoOps`.

## Done when

`go test ./panel/ -run Hand` green. Hand now satisfies Panel + Activatable.
