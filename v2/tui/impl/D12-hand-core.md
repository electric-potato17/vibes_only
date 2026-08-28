# D12 — hand core (state ops)

Package: `tui/panel` · Builds on: D06 · Port from: `tui/model.go` (`toggleSel`, `moveCard`, `swapCards`, `swapHandPositions`, `handOrder`, `validSel`, `moveSel`)

The interaction machinery of the hand, isolated from rendering. This doc
pins the trickiest invariants in the app — the tests are the deliverable.

## API

```go
type Hand struct {
    me        int
    sel       []string  // card IDs (NOT indices)
    caret     int
    lastSelID string
    perm      []int     // display permutation over current hand; identity = server order
}

func NewHand(me int) *Hand

func (h *Hand) Toggle(g *api.GameState, idx int)          // select/deselect at display index
func (h *Hand) MoveCaret(d int)                            // wrap
func (h *Hand) Shift(g *api.GameState, d int)                                // move single selected card; caret stays
func (h *Hand) SwapSel(g *api.GameState)  // needs g: ID→display lookup                                   // swap the two selected
func (h *Hand) FocusedCard(g *api.GameState) *api.Card     // lastSelID's card else caret's
func (h *Hand) PlayPayload(g *api.GameState) (indices []int, order []string, ok bool)
```

## Rules

1. **IDs over indices.** `sel` stores IDs. Any read filters to IDs still in
   `g.Player[h.me].Hand` — a selection cannot outlive its cards into meaning
   something else.
2. `Toggle(idx)`: idx is a DISPLAY index → resolve through perm to a card ID.
   Add if absent (cap 5), remove if present. Setting a selection sets
   `lastSelID`. Removing the last one clears lastSelID.
3. `Shift(g, d)` requires exactly one selected: swap that card with display
   neighbor by mutating perm; selection FOLLOWS the card (still same ID);
   caret does NOT move.
4. `SwapSel(g)` requires exactly two: exchange their display positions in
   perm; lastSelID unchanged (same cards, new spots).
5. `perm` validation at every entry point: must be a valid permutation of
   len(hand); wrong length or out-of-range → reset to identity.
6. caret clamps/wraps against hand length at use.
7. `PlayPayload`: ok only when 1 ≤ len(sel-filtered) ≤ 5 AND it is my turn
   AND phase != game_over. indices = sel resolved to CURRENT display indices;
   order = full current display order as card IDs.
8. Nil g → all ops no-op.

## Tests (table-driven, fixture worlds)

- `TestShiftCaretStays`: select card B, Shift(+1), caret index unchanged.
- `TestSelectionSurvivesDraw`: sel=[farmerID]; world grows a card; filtered
  sel still exactly [farmerID].
- `TestSelectionDropsPlayed`: played ID vanishes from hand → gone from sel.
- `TestSwapKeepsPin`: two selected, SwapSel, lastSelID still names same CARD.
- `TestPermResetsOnSizeChange`: shrink hand → perm becomes identity.
- `TestPlayPayloadTurnGuard`: opponent's turn / game_over / empty sel /
  six-card sel → ok=false.
- `TestCapFive`: sixth toggle ignored.
- `TestNilWorldNoOps`.

## Done when

Every test green with NO rendering involved. This file must not import ui.
