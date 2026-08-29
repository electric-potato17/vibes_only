package panel

import (
	"fmt"
	"strconv"

	"github.com/phil/cardgame/v2/tui/api"
)

// sideTag marks whose event this is in the animation strip — before the strip
// showed both sides' plays identically, so opponent moves were invisible.
func sideTag(p int) string {
	if p == 1 {
		return "🤖"
	}
	return "🧑"
}

// Format maps an event to its two presentations: the log line (column 1) and
// the animation strip text (column 2). Silent events return ("", "").
// One table, two consumers — Log renders the first half, the animation strip
// the second.
func Format(ev api.Event) (logLine, animText string) {
	switch ev.Type {
	case "card_played":
		return fmt.Sprintf("P%d played %s ▶", ev.Player, ev.Detail), fmt.Sprintf("%s %s ▶", sideTag(ev.Player), ev.Detail)
	case "score_update":
		return fmt.Sprintf("P%d score ⚡%s", ev.Player, ev.Detail), "" // AnimText computes it
	case "card_expired":
		return ev.Detail + " expired 💨", ev.Detail + " 💨"
	case "card_drawn":
		return fmt.Sprintf("P%d drew %s 📥", ev.Player, ev.Detail), fmt.Sprintf("%s 📥 %s", sideTag(ev.Player), ev.Detail)
	case "card_discarded":
		return fmt.Sprintf("P%d discarded %s 🗑", ev.Player, ev.Detail), fmt.Sprintf("%s %s 🗑", sideTag(ev.Player), ev.Detail)
	case "turn_end":
		return "→ turn " + ev.Detail, ""
	case "deck_exhausted":
		return "🔄 " + ev.Detail, "🔄 " + ev.Detail
	case "game_over":
		return "🏆 " + ev.Detail, "🏆 " + ev.Detail
	default:
		// hand_reordered / score_gained / anything new: silent until pinned here.
		return "", ""
	}
}

// Dedupe collapses consecutive duplicate animation emits — the engine's
// double card_played (anim event + EventCardPlayed trigger share a CardID).
// Events match on type|player|cardID|detail and only merge when adjacent;
// genuinely separate plays keep their own rows.
func Dedupe(events []api.Event) []api.Event {
	var out []api.Event
	for _, e := range events {
		if len(out) > 0 && evKey(out[len(out)-1]) == evKey(e) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func evKey(e api.Event) string {
	return fmt.Sprintf("%s|p%d|c%s|%s", e.Type, e.Player, e.CardID, e.Detail)
}

// AnimText computes the strip text for a score event by diffing its running
// total (ev.Detail) against prevTotal; zero delta yields no text. Non-score
// events pass through Format's animText with prevTotal unchanged.
//
// Known limitation (by design): totals before the strip's visible window are
// unknown, so deltas fold from wherever the window starts — replay scrubbing
// shows deltas relative to the window's first seen total.
func AnimText(ev api.Event, prevTotal int) (text string, nextTotal int) {
	if ev.Type != "score_update" {
		_, anim := Format(ev)
		return anim, prevTotal
	}
	total, _ := strconv.Atoi(ev.Detail)
	if d := total - prevTotal; d != 0 {
		return fmt.Sprintf("+%d ⚡", d), total
	}
	return "", total
}
