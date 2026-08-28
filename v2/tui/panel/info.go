package panel

import (
	"strconv"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/ui"
)

// Info is the card-detail panel. It NEVER reads hand or selection state —
// everything it shows comes from the Lens it was born with (wiring, not
// messaging; see D06). The root points the lens at the focused card.
type Info struct {
	scroll int  // description scroll offset
	lens   Lens // injected at construction, never reassigned
}

// NewInfo wires the panel to its card lens.
func NewInfo(lens Lens) *Info {
	return &Info{lens: lens}
}

// HandleKey scrolls the description: up/k back, down/j forward. Clamped at
// read time, so over-scrolling is harmless. Emits nothing.
func (i *Info) HandleKey(g *api.GameState, k string) *api.Action {
	switch k {
	case "up", "k":
		if i.scroll > 0 {
			i.scroll--
		}
	case "down", "j":
		i.scroll++
	}
	return nil
}

// View renders the focused card's details, or a hint when the lens yields
// nothing. Body only — border and title are Chrome/layout's job.
func (i *Info) View(g *api.GameState, w, h int) string {
	if h <= 0 {
		return ""
	}
	card := i.lens(g)
	if card == nil {
		return ui.Pad(ui.Dim.Render("no card — highlight a card in your hand to view its details"), w)
	}
	meta := metaLine(card)
	body := descBody(card.Key)
	return ui.CardDesc(ui.Desc{
		Icon: carddb.Icon(card.Key),
		Name: carddb.Name(card.Key),
		Meta: meta,
		Body: body,
	}, w, h, i.scroll)
}

// metaLine is the shared "score N  ⌛ N [color: X]" metadata line (legacy
// infoView/boardDescBox).
func metaLine(c *api.Card) string {
	meta := "score " + strconv.Itoa(carddb.ScoreOf(c.Key)) + "  ⌛ " + strconv.Itoa(c.Duration)
	if col := carddb.ColorOf(c.Key); col != "" {
		meta += "  color: " + col
	}
	return meta
}

// descBody is a card's description with the shared empty fallback.
func descBody(key string) string {
	if d := carddb.Describe(key).Description; d != "" {
		return d
	}
	return "(no description available)"
}

