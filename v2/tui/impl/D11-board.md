# D11 — board panel

Package: `tui/panel` · Builds on: D02, D03, D04, D06 · Port from: `tui/view.go` `boardRow`, `zoomedBoardView` body, `boardDescBox`, `tui/model.go` `moveBoardCard`

## API

```go
type Board struct {
    side  int   // 0 you, 1 enemy (legacy boardSide)
    hover int   // card index on the active side
}

func NewBoard() *Board
func (b *Board) HandleKey(g *api.GameState, k string) *api.Action
func (b *Board) Active(g *api.GameState) bool                  // either board ≥1 card
func (b *Board) View(g *api.GameState, w, h int) string
```

## Rules

1. Keys: left/h hover−1, right/l hover+1 (wrap within ACTIVE side's board),
   up/k and down/j toggle side. Emits nil ALWAYS.
2. Read-time clamps: empty active board → hover=0; hover ≥ len → wrap.
3. View: one row per side — label "🧑 YOU"/"👾 ENEMY" (active side's label in
   focus-head style, other dim), then chips via `ui.Rows`: each chip label
   `icon name ⭐score ⌛dur` (score = base + TmpScore; names/icons via carddb).
   Styles: hovered chip = legacy selChip; active-side others = cardBoard;
   inactive side all dim.
4. Below the rows: description of the hovered card (CardDesc compact: name,
   meta, up to 3 wrapped desc lines) or "no cards on this board".
5. Nil g → two dim "(no game)" rows.

## Tests

- `TestHoverWrap`: hover wraps both directions on a 3-card fixture board.
- `TestSideToggleKeepsClampedHover`: switching to a shorter board clamps.
- `TestActiveTruthiness`: both boards empty → false; any card → true.
- `TestEmitsNothing`: every key → nil action.
- `TestNilWorld`.

## Done when

`go test ./panel/ -run Board` green.
