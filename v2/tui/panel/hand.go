package panel

import (
	"slices"

	"github.com/phil/cardgame/v2/tui/api"
)

const maxHandPlay = 5

type Hand struct {
	me    int
	sel   map[string]bool // selected card IDs
	caret int             // display index for navigation
	cards []api.Card      // local copy with DisplayOrder
}

func NewHand(me int) *Hand {
	return &Hand{me: me, sel: make(map[string]bool)}
}

func (h *Hand) sync(g *api.GameState) {
	serverHand := h.serverHand(g)
	if h.cards == nil || len(h.cards) != len(serverHand) || !sameCards(h.cards, serverHand) {
		// New hand: copy from server, init DisplayOrder. The old selection is
		// per-turn intent — those cards are gone (played/discarded/drawn out),
		// and card IDs repeat across draws, so stale selections would silently
		// eat the 5-slot cap. Clear it for the new hand.
		h.sel = make(map[string]bool)
		h.cards = make([]api.Card, len(serverHand))
		copy(h.cards, serverHand)
		for i := range h.cards {
			h.cards[i].DisplayOrder = i
		}
		h.caret = 0
		return
	}
	// Same cards: preserve DisplayOrder, just update other fields
	for i, s := range serverHand {
		h.cards[i].Key = s.Key
		h.cards[i].Duration = s.Duration
		h.cards[i].TmpScore = s.TmpScore
		h.cards[i].Color = s.Color
	}
}

func (h *Hand) serverHand(g *api.GameState) []api.Card {
	if g == nil || h.me < 0 || h.me >= len(g.Player) {
		return nil
	}
	return g.Player[h.me].Hand
}

func sameCards(a, b []api.Card) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			return false
		}
	}
	return true
}

func (h *Hand) sortedHand() []api.Card {
	if h.cards == nil {
		return nil
	}
	out := make([]api.Card, len(h.cards))
	copy(out, h.cards)
	slices.SortFunc(out, func(a, b api.Card) int {
		return a.DisplayOrder - b.DisplayOrder
	})
	return out
}

func (h *Hand) Toggle(g *api.GameState, idx int) {
	h.sync(g)
	hand := h.sortedHand()
	if idx < 0 || idx >= len(hand) {
		return
	}
	id := hand[idx].ID
	if h.sel[id] {
		delete(h.sel, id)
		return
	}
	if len(h.sel) < maxHandPlay {
		h.sel[id] = true
	}
}

func (h *Hand) MoveCaret(d int) {
	h.caret += d
}

func (h *Hand) clampCaret(n int) {
	if n == 0 {
		h.caret = 0
		return
	}
	if h.caret < 0 {
		h.caret = 0
	}
	if h.caret >= n {
		h.caret = n - 1
	}
}

func (h *Hand) selectedIndices(g *api.GameState) []int {
	h.sync(g)
	hand := h.sortedHand()
	out := make([]int, 0, len(h.sel))
	for i, c := range hand {
		if h.sel[c.ID] {
			out = append(out, i)
		}
	}
	return out
}

func (h *Hand) FocusedCard(g *api.GameState) *api.Card {
	h.sync(g)
	hand := h.sortedHand()
	for _, c := range hand {
		if h.sel[c.ID] {
			return &c
		}
	}
	return nil
}

func (h *Hand) PlayPayload(g *api.GameState) (indices []int, order []string, ok bool) {
	h.sync(g)
	hand := h.sortedHand()
	live := h.selectedIndices(g)
	if g == nil || len(live) > maxHandPlay {
		return nil, nil, false
	}
	if g.Phase == "game_over" || g.CurrentTurn != h.me {
		return nil, nil, false
	}
	order = make([]string, len(hand))
	for i, c := range hand {
		order[i] = c.ID
	}
	return live, order, true
}

func (h *Hand) Shift(g *api.GameState, d int) {
	h.sync(g)
	hand := h.sortedHand()
	live := h.selectedIndices(g)
	if len(live) != 1 {
		return
	}
	n := len(hand)
	if n <= 1 {
		return
	}
	src := live[0]
	dst := (src + d + n) % n
	hand[src].DisplayOrder, hand[dst].DisplayOrder = hand[dst].DisplayOrder, hand[src].DisplayOrder
	// Write back to stable copy
	for i := range h.cards {
		if h.cards[i].ID == hand[src].ID {
			h.cards[i].DisplayOrder = hand[src].DisplayOrder
		}
		if h.cards[i].ID == hand[dst].ID {
			h.cards[i].DisplayOrder = hand[dst].DisplayOrder
		}
	}
}

func (h *Hand) SwapSel(g *api.GameState) {
	h.sync(g)
	hand := h.sortedHand()
	live := h.selectedIndices(g)
	if len(live) != 2 {
		return
	}
	a, b := live[0], live[1]
	hand[a].DisplayOrder, hand[b].DisplayOrder = hand[b].DisplayOrder, hand[a].DisplayOrder
	for i := range h.cards {
		if h.cards[i].ID == hand[a].ID {
			h.cards[i].DisplayOrder = hand[a].DisplayOrder
		}
		if h.cards[i].ID == hand[b].ID {
			h.cards[i].DisplayOrder = hand[b].DisplayOrder
		}
	}
}
