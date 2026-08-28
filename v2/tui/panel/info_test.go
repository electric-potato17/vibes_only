package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
)

const infoDB = `{
  "farmer": {"name":"Farmer","description":"Gives one food each harvest season.","score":1,"color":"green"},
  "knight": {"name":"Knight","description":"A brave warrior.","score":2,"color":""}
}`

func withInfoDB(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "card_data.json")
	if err := os.WriteFile(p, []byte(infoDB), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := carddb.Load(p); err != nil {
		t.Fatal(err)
	}
}

// TestNilLensResult: lens returning nil → hint text, no panic.
func TestNilLensResult(t *testing.T) {
	i := NewInfo(func(g *api.GameState) *api.Card { return nil })
	out := ansi.Strip(i.View(nil, 40, 6))
	if !strings.Contains(out, "no card — highlight a card in your hand") {
		t.Errorf("got %q, want the hint line", out)
	}
}

// TestShowsCard: lens returning a farmer → name/icon/score present.
func TestShowsCard(t *testing.T) {
	withInfoDB(t)
	card := &api.Card{ID: "c1", Key: "farmer", Duration: 3}
	i := NewInfo(func(g *api.GameState) *api.Card { return card })
	out := ansi.Strip(i.View(nil, 40, 8))
	for _, want := range []string{"🌾", "Farmer", "score 1", "⌛ 3", "color: green", "harvest"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

// TestScrollMovesWindow: two Views differing only in internal scroll show
// different body slices (body long enough to overflow h).
func TestScrollMovesWindow(t *testing.T) {
	withInfoDB(t)
	// Distinct words so different scroll offsets wrap to visibly different
	// lines — identical words would make the comparison vacuous.
	var sb strings.Builder
	for i := 1; i <= 60; i++ {
		sb.WriteString("w" + pad2(i%100) + "x ")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "card_data.json")
	longDB := `{"knight": {"name":"Knight","description":"` + strings.TrimSpace(sb.String()) + `"}}`
	if err := os.WriteFile(p, []byte(longDB), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := carddb.Load(p); err != nil {
		t.Fatal(err)
	}
	card := &api.Card{ID: "c2", Key: "knight", Duration: 1}
	lens := func(g *api.GameState) *api.Card { return card }

	top := NewInfo(lens)
	bot := NewInfo(lens)
	for n := 0; n < 5; n++ {
		bot.HandleKey(nil, "down")
	}
	a := top.View(nil, 30, 4)
	b := bot.View(nil, 30, 4)
	if a == b {
		t.Errorf("scroll changed nothing:\n%s", a)
	}
}

// TestNoCrossPanelReads: Info must not reference any other panel type —
// structural check over this file's imports.
func TestNoCrossPanelReads(t *testing.T) {
	src, err := os.ReadFile("info.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"NewLog", "NewBoard", "AnimStrip", "*Log", "*Board"} {
		if strings.Contains(string(src), banned) {
			t.Errorf("info.go references %q — cross-panel read", banned)
		}
	}
}
