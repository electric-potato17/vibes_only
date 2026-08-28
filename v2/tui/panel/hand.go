package panel

import (
	"github.com/phil/cardgame/v2/tui/api"
)

// maxHandPlay is the largest selection the engine accepts per play (legacy
// model.go maxHandPlay).
const maxHandPlay = 5

// Hand is the interaction core of the hand: selection, caret, and local
// display reordering. Pure logic — no rendering (that's D13), no world
// storage. Selections are card IDs so they cannot outlive their cards into
// meaning something else; order is the hand's card IDs in display order,
// nil = identity (server order).
type Hand struct {
	me    int
	sel   []string
	caret int
	order []string // card IDs in display order; nil = identity
}

// NewHand returns a hand core for player me.
func NewHand(me int) *Hand {
	return &Hand{me: me}
}

// Toggle selects/deselects the card at DISPLAY index idx.
func (h *Hand) Toggle(g *api.GameState, idx int) {
	ids := h.displayOrder(g)
	if idx < 0 || idx >= len(ids) {
		return
	}
	id := ids[idx]
	for i, s := range h.sel {
		if s == id {
			h.sel = append(h.sel[:i], h.sel[i+1:]...)
			return
		}
	}
	if len(h.live(g)) < maxHandPlay {
		h.sel = append(h.sel, id)
	}
}

// MoveCaret nudges the caret by d; consumers wrap it against the current
// hand length at use.
func (h *Hand) MoveCaret(d int) {
	h.caret += d
}

// Shift swaps the single selected card with its display neighbor. The
// selection follows the card (still the same ID); the caret does NOT
// move, so repeated presses adjust the same spot without chasing the card.
func (h *Hand) Shift(g *api.GameState, d int) {
	live := h.live(g)
	if len(live) != 1 {
		return
	}
	ids := h.displayOrder(g)
	n := len(ids)
	if n <= 1 {
		return
	}
	src := -1
	for i, id := range ids {
		if id == live[0] {
			src = i
			break
		}
	}
	if src < 0 {
		return
	}
	dst := pmod(src+d, n)
	ids[src], ids[dst] = ids[dst], ids[src]
}

// SwapSel exchanges the two selected cards' display positions.
func (h *Hand) SwapSel(g *api.GameState) {
	live := h.live(g)
	if len(live) != 2 {
		return
	}
	ids := h.displayOrder(g)
	a, b := -1, -1
	for i, id := range ids {
		if id == live[0] {
			a = i
		} else if id == live[1] {
			b = i
		}
	}
	if a < 0 || b < 0 {
		return
	}
	ids[a], ids[b] = ids[b], ids[a]
}

// FocusedCard returns the first live selection, or nil. The caret is
// not consulted — when nothing is selected, the info box shows nothing
// (its own "(no card)" placeholder).
func (h *Hand) FocusedCard(g *api.GameState) *api.Card {
	for _, id := range h.sel {
		for _, c := range h.hand(g) {
			if c.ID == id {
				cc := c
				return &cc
			}
		}
	}
	return nil
}

// PlayPayload reports whether the current selection can be played and, if so,
// the action payload pieces: indices = the selection resolved to CURRENT
// display indices, order = the full display order as card IDs (the engine
// applies hand_order before interpreting hand_indices). ok requires 1–5 live
// selections, my turn, and a non-game_over phase.
func (h *Hand) PlayPayload(g *api.GameState) (indices []int, order []string, ok bool) {
	live := h.live(g)
	if g == nil || len(live) < 1 || len(live) > maxHandPlay {
		return nil, nil, false
	}
	if g.Phase == "game_over" || g.CurrentTurn != h.me {
		return nil, nil, false
	}
	order = h.displayOrder(g)
	for _, id := range live {
		for disp, oid := range order {
			if oid == id {
				indices = append(indices, disp)
				break
			}
		}
	}
	if len(indices) != len(live) {
		return nil, nil, false
	}
	sortInts(indices)
	return indices, order, true
}

// hand is the player's current hand slice (nil-safe).
func (h *Hand) hand(g *api.GameState) []api.Card {
	if g == nil || h.me < 0 || h.me >= len(g.Player) {
		return nil
	}
	return g.Player[h.me].Hand
}

// live filters sel down to IDs still present in the hand.
func (h *Hand) live(g *api.GameState) []string {
	hand := h.hand(g)
	var out []string
	for _, s := range h.sel {
		for _, c := range hand {
			if c.ID == s {
				out = append(out, s)
				break
			}
		}
	}
	return out
}

// displayOrder returns the hand's card IDs in display order. When
// h.order is nil, the display order matches server order. Mutations
// to the returned slice affect h.order directly.
func (h *Hand) displayOrder(g *api.GameState) []string {
	hand := h.hand(g)
	if h.order == nil || len(h.order) != len(hand) {
		h.order = idsOf(hand)
		return h.order
	}
	// Same length — but a card may have been drawn and replaced. If
	// h.order references any ID not in the hand, the world changed
	// underneath us; rebuild from current hand.
	if !allInHand(h.order, hand) {
		h.order = idsOf(hand)
	}
	return h.order
}

func idsOf(cards []api.Card) []string {
	out := make([]string, len(cards))
	for i, c := range cards {
		out[i] = c.ID
	}
	return out
}

func allInHand(ids []string, cards []api.Card) bool {
	have := make(map[string]bool, len(cards))
	for _, c := range cards {
		have[c.ID] = true
	}
	for _, id := range ids {
		if !have[id] {
			return false
		}
	}
	return true
}

func sortInts(xs []int) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}
