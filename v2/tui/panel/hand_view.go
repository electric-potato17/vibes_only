package panel

import (
	"fmt"
	"strings"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/ui"
)

var (
	_ Panel       = (*Hand)(nil)
	_ Activatable = (*Hand)(nil)
)

func (h *Hand) Active(g *api.GameState) bool {
	// Panel is focusable once constructed for a valid player.
	// Allows tab into hand even before first server response or when empty.
	return h.me >= 0
}

func (h *Hand) HandleKey(g *api.GameState, k string) *api.Action {
	h.sync(g)
	hand := h.sortedHand()
	n := len(hand)
	h.clampCaret(n)

	switch k {
	case "left", "h":
		if n == 0 {
			return nil
		}
		h.MoveCaret(-1)
		h.clampCaret(n)
	case "right", "l":
		if n == 0 {
			return nil
		}
		h.MoveCaret(+1)
		h.clampCaret(n)
	case "<", "[": // shift selected card left
		if n == 0 {
			return nil
		}
		if len(h.selectedIndices(g)) == 1 {
			h.Shift(g, -1)
		}
	case ">", "]": // shift selected card right
		if n == 0 {
			return nil
		}
		if len(h.selectedIndices(g)) == 1 {
			h.Shift(g, +1)
		}
	case " ", "space":
		if n == 0 {
			return nil
		}
		h.Toggle(g, h.caret)
	case "enter":
		idx, order, ok := h.PlayPayload(g)
		if !ok {
			return nil
		}
		return &api.Action{
			Player: h.me,
			Type:   "play_hand",
			Payload: map[string]any{
				"hand_indices": idx,
				"hand_order":   order,
			},
		}
	case "e":
		if g == nil || g.Phase == "game_over" || g.CurrentTurn != h.me || len(h.sel) > 1 {
			return nil
		}
		return &api.Action{Player: h.me, Type: "end_turn", Payload: map[string]any{}}
	case "x":
		h.SwapSel(g)
	default:
		if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
			idx := int(k[0] - '1')
			if idx < n {
				h.caret = idx
				h.Toggle(g, idx)
			}
		}
	}
	return nil
}

func (h *Hand) View(g *api.GameState, w, hgt int) string {
	if hgt <= 0 {
		return ""
	}
	h.sync(g)
	hand := h.sortedHand()
	if len(hand) == 0 {
		return ui.Dim.Render("(empty — end turn to draw)")
	}

	h.clampCaret(len(hand))

	perRow := ui.PerRow(w-2, ui.ChipStride)
	chips := make([]ui.Chip, len(hand))
	for i, c := range hand {
		style := ui.HandChip
		if h.sel[c.ID] {
			style = ui.SelChip
		}
		chips[i] = ui.Chip{
			Label: ui.Pad(fmt.Sprintf("%d %s %s", i+1, carddb.Icon(c.Key), carddb.Name(c.Key)), ui.ChipWidth),
			Style: style,
		}
	}
	rows := ui.Rows(chips, perRow)

	var out []string
	for r, row := range rows {
		out = append(out, row)
		start := r * perRow
		if h.caret >= start && h.caret < start+perRow {
			out = append(out, ui.CaretRow(h.caret, perRow, ui.ChipStride))
		}
	}
	return strings.Join(out, "\n")
}