package panel

import (
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

// TestFormatTable pins every row of the D07 table — both columns — verbatim
// from the legacy TUI's strings.
func TestFormatTable(t *testing.T) {
	tests := []struct {
		name            string
		ev              api.Event
		wantLog, wantAn string
	}{
		{"card_played", api.Event{Type: "card_played", Player: 0, CardID: "c1", Detail: "Farmer"},
			"P0 played Farmer ▶", "🧑 Farmer ▶"},
		{"score_update_log_only", api.Event{Type: "score_update", Player: 1, Detail: "13"},
			"P1 score ⚡13", ""},
		{"card_expired", api.Event{Type: "card_expired", Detail: "Knight"},
			"Knight expired 💨", "Knight 💨"},
		{"card_drawn", api.Event{Type: "card_drawn", Player: 0, Detail: "Dog"},
			"P0 drew Dog 📥", "🧑 📥 Dog"},
		{"card_discarded", api.Event{Type: "card_discarded", Player: 1, Detail: "Cat"},
			"P1 discarded Cat 🗑", "🤖 Cat 🗑"},
		{"turn_end_no_anim", api.Event{Type: "turn_end", Detail: "4"},
			"→ turn 4", ""},
		{"deck_exhausted", api.Event{Type: "deck_exhausted", Detail: "P0 draws 3"},
			"🔄 P0 draws 3", "🔄 P0 draws 3"},
		{"game_over", api.Event{Type: "game_over", Detail: "P0 wins with 21"},
			"🏆 P0 wins with 21", "🏆 P0 wins with 21"},
		{"silent_hand_reordered", api.Event{Type: "hand_reordered"}, "", ""},
		{"silent_score_gained", api.Event{Type: "score_gained", Player: 0, Detail: "1"}, "", ""},
		{"silent_unknown", api.Event{Type: "mystery_event"}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logLine, anim := Format(tt.ev)
			if logLine != tt.wantLog {
				t.Errorf("log = %q, want %q", logLine, tt.wantLog)
			}
			if anim != tt.wantAn {
				t.Errorf("anim = %q, want %q", anim, tt.wantAn)
			}
		})
	}
}

// TestDedupe: consecutive twins collapse; non-adjacent twins survive.
func TestDedupe(t *testing.T) {
	play := func(id string) api.Event {
		return api.Event{Type: "card_played", Player: 0, CardID: id, Detail: "X"}
	}
	in := []api.Event{
		play("a"),
		play("a"), // twin of previous → dropped
		api.Event{Type: "score_update", Player: 0, Detail: "5"},
		play("a"), // same card again later → survives
		api.Event{Type: "card_drawn", Player: 1, Detail: "Y"},
		api.Event{Type: "card_drawn", Player: 0, Detail: "Y"}, // different player → survives
	}
	got := Dedupe(in)
	if len(got) != 5 {
		t.Fatalf("got %d events, want 5: %+v", len(got), got)
	}
	if got[1].Type != "score_update" || got[2].CardID != "a" {
		t.Errorf("wrong survivors: %+v", got)
	}
}

// TestAnimTextDelta: score diffs against the threaded total.
func TestAnimTextDelta(t *testing.T) {
	text, next := AnimText(api.Event{Type: "score_update", Player: 0, Detail: "13"}, 10)
	if text != "+3 ⚡" || next != 13 {
		t.Errorf("delta = %q,%d; want \"+3 ⚡\",13", text, next)
	}
	text, next = AnimText(api.Event{Type: "score_update", Player: 0, Detail: "10"}, 10)
	if text != "" || next != 10 {
		t.Errorf("zero delta = %q,%d; want \"\",10", text, next)
	}
}

// TestAnimTextPassthrough: non-score events use Format's animText and leave
// the total untouched.
func TestAnimTextPassthrough(t *testing.T) {
	text, next := AnimText(api.Event{Type: "card_drawn", Player: 1, Detail: "Dog"}, 7)
	if text != "🤖 📥 Dog" || next != 7 {
		t.Errorf("passthrough = %q,%d; want \"🤖 📥 Dog\",7", text, next)
	}
}
