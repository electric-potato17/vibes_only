package main

import (
	"strings"
	"testing"
)

func TestView_RendersPlayableState(t *testing.T) {
	g := &GameState{
		Phase: "planning",
		Turn:  3,
		Player: [2]Side{
			{Hand: []Card{{Key: "farmer"}, {Key: "knight"}}, Board: []Card{{Key: "farmer"}}, Score: 2, PlaysUsed: 1, MaxPlays: 3},
			{Board: []Card{{Key: "knight"}}, Score: 0, PlaysUsed: 0, MaxPlays: 3},
		},
	}
	m := &Model{started: true, g: g, me: 0, bot: 1}
	v := m.View()

	for _, want := range []string{"CARDGAME", "YOUR TURN", "🌾", "⚔", "▲", "FLOATING", "HAND"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q", want)
		}
	}
}

func TestView_GameOverBanner(t *testing.T) {
	g := &GameState{Phase: "game_over", Turn: 9, Winner: 1, Player: [2]Side{}}
	m := &Model{started: true, g: g, me: 0, bot: 1}
	v := m.View()

	if !strings.Contains(v, "PLAYER 1 WINS") {
		t.Errorf("game over view missing winner banner:\n%s", v)
	}
}

func TestFloaterFade(t *testing.T) {
	m := &Model{}
	m.addFloaters([]Event{{Type: "card_scored", Detail: "2"}})
	if len(m.floaters) != 1 || m.floaters[0].Text != "+2 ⚡" {
		t.Fatalf("expected +2 floater, got %+v", m.floaters)
	}
	m.ageFloaters()
	m.ageFloaters()
	m.ageFloaters()
	if len(m.floaters) != 0 {
		t.Errorf("floater should be pruned after 3 ticks, got %+v", m.floaters)
	}
}
