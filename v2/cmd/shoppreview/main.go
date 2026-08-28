// Command shoppreview dumps every shop panel state as plain text so the
// layout can be eyeballed without launching the full TUI. Throwaway tool.
package main

import (
	"fmt"
	"os"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/panel"
)

func main() {
	_ = carddb.Load("card_data.json")

	w := 80

	visit := &api.MerchantVisit{
		DeckID:   "d1",
		Type:     "peddler",
		Name:     "Old Pete",
		Dialogue: "Cards for coin, friend! Fresh batch from the valley.",
		Services: []api.MerchantService{
			{Type: "buy_card", Cost: 23, Description: "Random unit card"},
			{Type: "buy_rare", Cost: 60, Description: "Guaranteed uncommon+"},
			{Type: "sell_from_deck", Cost: 15, Description: "Draw 3, sell 1", BlessPool: nil},
			{Type: "bless_card", Cost: 45, Description: "Bless a random card", BlessPool: []string{"mod_plus1", "mod_copy"}},
			{Type: "buy_pack", Cost: 50, Description: "Basic pack", PackType: "basic"},
		},
		Seed: 42,
	}
	coll := map[string]int{"farmer": 10, "knight": 8, "gardener": 2, "mod_plus1": 1}

	dump := func(title string, lines []string) {
		fmt.Println("╔" + rep("═", w) + "╗")
		fmt.Printf("║ %-76s ║\n", title)
		fmt.Println("╠" + rep("═", w) + "╣")
		for _, l := range lines {
			fmt.Println(stripANSI(l))
		}
		fmt.Println()
	}

	// ── services ──
	s := panel.NewShop()
	s.SetVisit(visit, []string{"contact_fence"}, 147, coll, "")
	dump("SERVICES MODE (cursor 0)", split(s.View(nil, w, 30)))
	s.HandleKey(nil, "down")
	s.HandleKey(nil, "down")
	dump("SERVICES MODE (cursor 2 — scavenger)", split(s.View(nil, w, 30)))

	// ── scavenger ──
	s.HandleKey(nil, "enter")
	dump("SCAVENGER MODE (nothing selected)", split(s.View(nil, w, 30)))
	s.HandleKey(nil, "right")
	s.HandleKey(nil, "right")
	dump("SCAVENGER MODE (third selected)", split(s.View(nil, w, 30)))

	// back out, enter blesser
	s.HandleKey(nil, "esc")

	// ── blesser ──
	s.SetVisit(visit, []string{}, 147, coll, "")
	s.HandleKey(nil, "down")
	s.HandleKey(nil, "down")
	s.HandleKey(nil, "down")
	s.HandleKey(nil, "enter") // bless_card → blesser mode
	dump("BLESSER PHASE 0 (sparkles)", split(s.View(nil, w, 30)))
	s.HandleKey(nil, "enter")
	dump("BLESSER PHASE 1 (card reveal)", split(s.View(nil, w, 30)))
	s.HandleKey(nil, "enter")
	dump("BLESSER PHASE 2 (modifier reveal)", split(s.View(nil, w, 30)))

	// ── contacts ──
	s2 := panel.NewShop()
	s2.SetVisit(visit, []string{"contact_fence"}, 300, map[string]int{}, "")
	s2.HandleKey(nil, "c")
	dump("CONTACTS MODE", split(s2.View(nil, w, 30)))

	// ── buy shop ──
	bs := panel.NewBuyShop()
	items := []api.ShopItem{
		{Key: "farmer", Cost: 12, Stock: 5, MaxStock: 5, Description: "Score 2"},
		{Key: "knight", Cost: 20, Stock: 4, MaxStock: 4, Description: "Score 3"},
		{Key: "farmer_lord", Cost: 40, Stock: 1, MaxStock: 1, Description: "Turn end: 3+ farmers = +3"},
		{Key: "mod_copy", Cost: 25, Stock: 0, MaxStock: 2, Description: "Duplicate a card"},
		{Key: "veteran", Cost: 999, Stock: 2, MaxStock: 2, Description: "+1 per 2 knights in discard"},
	}
	bs.SetInventory("d1", items, 35, map[string]int{"farmer": 6, "knight": 4}, "")
	dump("BUY SHOP (browse, coins 35)", split(bs.View(nil, w, 30)))
	bs.HandleKey(nil, "down")
	bs.HandleKey(nil, "down")
	dump("BUY SHOP (cursor on farmer_lord)", split(bs.View(nil, w, 30)))
	bs.HandleKey(nil, "enter")
	dump("BUY SHOP (confirm prompt)", split(bs.View(nil, w, 30)))

	os.Exit(0)
}

func rep(c string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += c
	}
	return out
}

func split(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			out = append(out, cur)
			cur = ""
		} else {
			cur += string(r)
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func stripANSI(s string) string {
	out := ""
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if r == 'm' {
				inEsc = false
			}
			continue
		}
		out += string(r)
	}
	return out
}
