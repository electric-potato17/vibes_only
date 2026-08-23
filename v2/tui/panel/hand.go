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
// meaning something else; perm is a display permutation over the CURRENT
// hand, identity = server order.
type Hand struct {
	me        int
	sel       []string
	caret     int
	lastSelID string
	perm      []int // display index -> hand index; validated lazily at use
}

// NewHand returns a hand core for player me.
func NewHand(me int) *Hand {
	return &Hand{me: me}
}

// Toggle selects/deselects the card at DISPLAY index idx (resolved through
// perm). The most recently selected card becomes lastSelID; removing the
// final selection clears it.
func (h *Hand) Toggle(g *api.GameState, idx int) {
	hand := h.hand(g)
	if idx < 0 || idx >= len(hand) {
		return
	}
	id := hand[h.order(g)[idx]].ID
	for i, s := range h.sel {
		if s == id {
			h.sel = append(h.sel[:i], h.sel[i+1:]...)
			if len(h.live(g)) == 0 {
				h.lastSelID = ""
			}
			return
		}
	}
	if len(h.live(g)) < maxHandPlay {
		h.sel = append(h.sel, id)
		h.lastSelID = id
	}
}

// MoveCaret nudges the caret by d; consumers wrap it against the current
// hand length at use.
func (h *Hand) MoveCaret(d int) {
	h.caret += d
}

// Shift swaps the single selected card with its display neighbor in perm.
// The selection follows the card (still the same ID); the caret does NOT
// move, so repeated presses adjust the same spot without chasing the card.
func (h *Hand) Shift(g *api.GameState, d int) {
	live := h.live(g)
	if len(live) != 1 {
		return
	}
	order := h.order(g)
	n := len(order)
	if n <= 1 {
		return
	}
	hand := h.hand(g)
	src := -1 // display position of the selected card
	for disp, handIdx := range order {
		if hand[handIdx].ID == live[0] {
			src = disp
			break
		}
	}
	if src < 0 {
		return
	}
	dst := pmod(src+d, n)
	order[src], order[dst] = order[dst], order[src]
}

// SwapSel exchanges the two selected cards' display positions in perm. Same
// cards, new spots: lastSelID stays pinned to whichever card it named.
func (h *Hand) SwapSel(g *api.GameState) {
	live := h.live(g)
	if len(live) != 2 {
		return
	}
	hand := h.hand(g)
	order := h.order(g)
	pos := func(id string) int {
		for disp, handIdx := range order {
			if hand[handIdx].ID == id {
				return disp
			}
		}
		return -1
	}
	a, b := pos(live[0]), pos(live[1])
	if a < 0 || b < 0 {
		return
	}
	order[a], order[b] = order[b], order[a]
}

// FocusedCard returns the card the info lens should show: the pinned
// selection if it is still live, else the caret's card, else nil.
func (h *Hand) FocusedCard(g *api.GameState) *api.Card {
	hand := h.hand(g)
	if len(hand) == 0 {
		return nil
	}
	if h.lastSelID != "" && h.containsID(h.live(g), h.lastSelID) {
		for _, c := range hand {
			if c.ID == h.lastSelID {
				cc := c
				return &cc
			}
		}
	}
	disp := pmod(h.caret, len(hand))
	c := hand[h.order(g)[disp]]
	return &c
}

func (h *Hand) containsID(ids []string, id string) bool {
	for _, s := range ids {
		if s == id {
			return true
		}
	}
	return false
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
	hand := h.hand(g)
	order = make([]string, len(hand))
	for disp, handIdx := range h.order(g) {
		order[disp] = hand[handIdx].ID
	}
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

// order returns the display permutation, validating/resetting lazily:
// anything that isn't a permutation of len(hand) becomes the identity.
func (h *Hand) order(g *api.GameState) []int {
	hand := h.hand(g)
	n := len(hand)
	if len(h.perm) == n && validPerm(h.perm) {
		return h.perm
	}
	id := make([]int, n)
	for i := range id {
		id[i] = i
	}
	h.perm = id
	return h.perm
}

func validPerm(p []int) bool {
	seen := make([]bool, len(p))
	for _, v := range p {
		if v < 0 || v >= len(p) || seen[v] {
			return false
		}
		seen[v] = true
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
