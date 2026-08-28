package panel

import (
	"fmt"
	"strings"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/ui"
)

// Hand satisfies the full Panel contract (compile-time proofs).
var (
	_ Panel       = (*Hand)(nil)
	_ Activatable = (*Hand)(nil)
)

// Active reports whether the hand has any cards to show.
func (h *Hand) Active(g *api.GameState) bool {
	return len(h.hand(g)) > 0
}

// HandleKey wires D12's ops to the hand keymap:
//
//	left/right/h/l   one selected → Shift(±1), else MoveCaret(±1)
//	space            toggle at caret
//	1–9              jump caret to n−1 and toggle it
//	enter            play the selection (PlayPayload's ok is THE guard)
//	e                end turn — allowed with ≤1 selected, even on an empty
//	                 hand (that's how you draw); guarded by my-turn/phase
//	x                exactly two selected → SwapSel
func (h *Hand) HandleKey(g *api.GameState, k string) *api.Action {
	n := len(h.hand(g))
	switch k {
	case "left", "h":
		if n == 0 {
			return nil
		}
		if len(h.live(g)) == 1 {
			h.Shift(g, -1)
		} else {
			h.MoveCaret(-1)
		}
	case "right", "l":
		if n == 0 {
			return nil
		}
		if len(h.live(g)) == 1 {
			h.Shift(g, +1)
		} else {
			h.MoveCaret(+1)
		}
	case " ", "space":
		if n == 0 {
			return nil
		}
		h.Toggle(g, pmod(h.caret, n))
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
		if g == nil || g.Phase == "game_over" || g.CurrentTurn != h.me || len(h.live(g)) > 1 {
			return nil
		}
		return &api.Action{Player: h.me, Type: "end_turn", Payload: map[string]any{}}
	case "x":
		h.SwapSel(g)
	default:
		// Digits 1–9 jump + toggle; anything beyond the hand size is ignored.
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

// View renders the hand chips in DISPLAY order with a ▲ caret row
// under the focused chip. Content only — the box is layout's.
func (h *Hand) View(g *api.GameState, w, hgt int) string {
	if hgt <= 0 {
		return ""
	}
	hand := h.hand(g)
	if len(hand) == 0 {
		return ui.Dim.Render("(empty — end turn to draw)")
	}
	live := h.live(g)
	byID := make(map[string]api.Card, len(hand))
	for _, c := range hand {
		byID[c.ID] = c
	}

	perRow := ui.PerRow(w-2, ui.ChipStride)
	chips := make([]ui.Chip, len(hand))
	disp := 0
	for _, id := range h.displayOrder(g) {
		c, ok := byID[id]
		if !ok {
			// h.order contained a stale ID (e.g. card was drawn).
			// Skip it; displayOrder will be rebuilt on the next call.
			continue
		}
		style := ui.HandChip
		if containsStr(live, c.ID) {
			style = ui.SelChip
		}
		chips[disp] = ui.Chip{
			Label: ui.Pad(fmt.Sprintf("%d %s %s", disp+1, carddb.Icon(c.Key), carddb.Name(c.Key)), ui.ChipWidth),
			Style: style,
		}
		disp++
	}
	chips = chips[:disp]
	rows := ui.Rows(chips, perRow)

	caret := pmod(h.caret, len(hand))
	var out []string
	for r, row := range rows {
		out = append(out, row)
		start := r * perRow
		if caret >= start && caret < start+perRow {
			out = append(out, ui.CaretRow(caret, perRow, ui.ChipStride))
		}
	}
	return strings.Join(out, "\n")
}

func containsStr(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
