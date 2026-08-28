package panel

import (
	"fmt"
	"strings"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/ui"
)

// boardStride is the horizontal advance of one board chip: label + 2-cell
// padding + 1-cell gap (board labels run longer than hand chips).
const boardStride = 18

// Board is the two-sided card-board panel: one chip row per side plus a
// description of the hovered card. Hover lives on the ACTIVE side; the other
// side renders dim and inert.
type Board struct {
	side  int // 0 you, 1 enemy
	hover int // index on the active side's board
}

// NewBoard returns a board panel hovering your side.
func NewBoard() *Board {
	return &Board{}
}

// Active reports whether either board has at least one card.
func (b *Board) Active(g *api.GameState) bool {
	return g != nil && (len(g.Player[0].Board) > 0 || len(g.Player[1].Board) > 0)
}

// HandleKey moves the hover (left/h −1, right/l +1, wrapping within the
// active side's board) or flips sides (up/k, down/j). Anything else is inert.
// Emits nothing, always.
func (b *Board) HandleKey(g *api.GameState, k string) *api.Action {
	switch k {
	case "up", "k", "down", "j":
		b.side = 1 - b.side
		return nil
	case "left", "h":
		b.hover--
	case "right", "l":
		b.hover++
	default:
		return nil
	}
	if n := b.activeLen(g); n > 0 {
		b.hover = pmod(b.hover, n)
	} else {
		b.hover = 0
	}
	return nil
}

func (b *Board) activeLen(g *api.GameState) int {
	if g == nil || b.side < 0 || b.side >= len(g.Player) {
		return 0
	}
	return len(g.Player[b.side].Board)
}

func pmod(v, n int) int {
	return ((v % n) + n) % n
}

// View renders both boards as labeled chip rows with the hovered card's
// description underneath. Body only — Chrome/layout owns border and title.
func (b *Board) View(g *api.GameState, w, h int) string {
	if h <= 0 {
		return ""
	}
	if g == nil {
		return strings.Join([]string{
			ui.Dim.Render("(no game)"),
			ui.Dim.Render("(no game)"),
		}, "\n")
	}

	var lines []string
	for s := 0; s < len(g.Player); s++ {
		label := "🧑 YOU"
		if s == 1 {
			label = "👾 ENEMY"
		}
		activeSide := s == b.side
		if activeSide {
			label = ui.FocusHead.Render(label)
		} else {
			label = ui.Dim.Render(label)
		}
		rows := b.rows(g, s, w)
		lines = append(lines, label+"   "+rows[0])
		for _, r := range rows[1:] {
			lines = append(lines, strings.Repeat(" ", 10)+r)
		}
	}

	out := lines
	if d := b.desc(g, w, h-len(lines)); d != "" {
		out = append(out, d)
	}
	return strings.Join(out, "\n")
}

// rows renders one side's chips via ui.Rows — hovered = SelChip, other cards
// on the active side = BoardChip, inactive side all Dim.
func (b *Board) rows(g *api.GameState, side int, w int) []string {
	cards := g.Player[side].Board
	if len(cards) == 0 {
		return []string{ui.Dim.Render("(empty)")}
	}
	chips := make([]ui.Chip, len(cards))
	for i, c := range cards {
		chips[i] = ui.Chip{Label: boardLabel(c), Style: ui.BoardChip}
	}
	if side == b.side {
		hover := b.hover
		if hover >= len(cards) {
			hover = pmod(hover, len(cards))
		}
		for i := range chips {
			if i == hover {
				chips[i].Style = ui.SelChip
			}
		}
	} else {
		for i := range chips {
			chips[i].Style = ui.Dim
		}
	}
	perRow := ui.PerRow(w-2, boardStride)
	return ui.Rows(chips, perRow)
}

func boardLabel(c api.Card) string {
	return fmt.Sprintf("%s %s ⭐%d ⌛%d",
		carddb.Icon(c.Key), carddb.Name(c.Key),
		carddb.ScoreOf(c.Key)+c.TmpScore, c.Duration)
}

// desc renders the hovered card's details in the leftover height, or an
// empty-state note when the active board is bare.
func (b *Board) desc(g *api.GameState, w, h int) string {
	if h <= 0 {
		return ""
	}
	cards := g.Player[b.side].Board
	if len(cards) == 0 {
		return ui.Dim.Render("no cards on this board")
	}
	hover := b.hover
	if hover >= len(cards) {
		hover = pmod(hover, len(cards))
	}
	c := cards[hover]
	return ui.CardDesc(ui.Desc{
		Icon: carddb.Icon(c.Key),
		Name: carddb.Name(c.Key),
		Meta: metaLine(&c),
		Body: descBody(c.Key),
	}, w, h, 0)
}
