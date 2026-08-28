package panel

import (
	"strings"
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

func scavengerVisit() *api.MerchantVisit {
	return &api.MerchantVisit{
		DeckID:   "d1",
		Type:     "peddler",
		Name:     "Old Pete",
		Dialogue: "Cards for coin!",
		Seed:     42,
		Services: []api.MerchantService{
			{Type: "buy_card", Cost: 23, Description: "Random unit"},
			{Type: api.ServiceSellFromDeck, Cost: 15, Description: "Draw 3, sell 1"},
			{Type: api.ServiceBlessCard, Cost: 45, Description: "Bless a random card", BlessPool: []string{"mod_plus1", "mod_copy"}},
		},
	}
}

func TestShopEnterScavengerMode(t *testing.T) {
	s := NewShop()
	s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")

	a := s.HandleKey(nil, "down") // cursor to scavenger (index 1)
	if a != nil {
		t.Fatalf("down emitted %+v, want nil", a)
	}
	a = s.HandleKey(nil, "enter")
	if a != nil {
		t.Fatalf("enter on scavenger emitted %+v, want nil (mode switch)", a)
	}
	if s.mode != ShopModeScavenger {
		t.Fatalf("mode = %d, want scavenger", s.mode)
	}
	if len(s.scavengerCards) != 3 {
		t.Errorf("cards drawn = %d, want 3", len(s.scavengerCards))
	}
	if s.scavengerSelected != -1 {
		t.Errorf("selected = %d, want -1 (nothing selected)", s.scavengerSelected)
	}
	for _, card := range s.scavengerCards {
		if s.scavengerSellVals[card] == 0 {
			t.Errorf("card %q has no sell value", card)
		}
	}
}

func TestShopScavengerNavigationAndClamp(t *testing.T) {
	s := NewShop()
	s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")
	s.enterScavengerMode()

	s.HandleKey(nil, "right")
	if s.scavengerSelected != 0 {
		t.Errorf("first right from -1: selected = %d, want 0", s.scavengerSelected)
	}
	s.HandleKey(nil, "l")
	s.HandleKey(nil, "l")
	if s.scavengerSelected != 2 {
		t.Errorf("three rights: selected = %d, want 2", s.scavengerSelected)
	}
	s.HandleKey(nil, "l") // clamp
	if s.scavengerSelected != 2 {
		t.Errorf("clamp right: selected = %d, want 2", s.scavengerSelected)
	}
	s.HandleKey(nil, "h")
	s.HandleKey(nil, "h")
	if s.scavengerSelected != 0 {
		t.Errorf("two lefts: selected = %d, want 0", s.scavengerSelected)
	}

	s.HandleKey(nil, "esc")
	if s.mode != ShopModeServices {
		t.Errorf("after esc mode = %d, want services", s.mode)
	}
	if s.scavengerSelected != -1 {
		t.Errorf("after esc selected = %d, want -1", s.scavengerSelected)
	}
}

func TestShopScavengerSellRequiresSelection(t *testing.T) {
	s := NewShop()
	s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")
	s.HandleKey(nil, "down")  // cursor → scavenger
	s.HandleKey(nil, "enter") // enter scavenger mode

	if a := s.HandleKey(nil, "enter"); a != nil {
		t.Fatalf("enter with nothing selected emitted %+v, want nil", a)
	}
}

func TestShopScavengerSellEmitsActionWithPayload(t *testing.T) {
	s := NewShop()
	s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")
	s.HandleKey(nil, "down")  // cursor → scavenger
	s.HandleKey(nil, "enter") // enter scavenger mode

	s.HandleKey(nil, "right")
	s.HandleKey(nil, "right")
	s.HandleKey(nil, "right") // -1 → 0 → 1 → 2 (third card)
	want := s.scavengerCards[2]

	a := s.HandleKey(nil, "enter")
	if a == nil || a.Type != ShopActionType {
		t.Fatalf("got %+v, want shop action", a)
	}
	if a.Payload["action_type"] != "buy_service" {
		t.Errorf("action_type = %v, want buy_service", a.Payload["action_type"])
	}
	if a.Payload["index"] != 1 {
		t.Errorf("index = %v, want 1 (scavenger service)", a.Payload["index"])
	}
	if a.Payload["scavenger_sell"] != want {
		t.Errorf("scavenger_sell = %v, want %q", a.Payload["scavenger_sell"], want)
	}
}

func TestShopScavengerDeterministicDraw(t *testing.T) {
	draw := func() []string {
		s := NewShop()
		s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")
		s.enterScavengerMode()
		return s.scavengerCards
	}
	first, second := draw(), draw()
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("draw %d differs across same-seed visits: %q vs %q", i, first[i], second[i])
		}
	}
}

func TestShopScavengerDeterministicSellValues(t *testing.T) {
	// Known pool values — whatever is drawn must carry its table value.
	want := map[string]int{
		"farmer": 1, "knight": 2, "red_ally": 3, "salvager": 3,
		"gardener": 4, "veteran": 5, "coach": 4,
		"farmer_lord": 6, "modifier_magnet": 4,
	}
	s := NewShop()
	s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")
	s.enterScavengerMode()
	for _, card := range s.scavengerCards {
		if got := s.scavengerSellVals[card]; got != want[card] {
			t.Errorf("%s sells for %d, want %d", card, got, want[card])
		}
	}
}

func TestShopEnterBlesserMode(t *testing.T) {
	s := NewShop()
	coll := map[string]int{"farmer": 10, "knight": 8}
	s.SetVisit(scavengerVisit(), []string{}, 100, coll, "")

	s.HandleKey(nil, "down")
	s.HandleKey(nil, "down") // cursor → blesser (index 2)
	a := s.HandleKey(nil, "enter")
	if a != nil {
		t.Fatalf("enter on blesser emitted %+v, want nil (mode switch)", a)
	}
	if s.mode != ShopModeBlesser {
		t.Fatalf("mode = %d, want blesser", s.mode)
	}
	if s.blesserPhase != 0 {
		t.Errorf("phase = %d, want 0", s.blesserPhase)
	}
	if s.blesserCard == "" {
		t.Error("blesserCard empty, want a card picked from collection")
	}
	switch s.blesserCard {
	case "farmer", "knight":
	default:
		t.Errorf("blesserCard = %q, want one of collection", s.blesserCard)
	}
	if s.blesserModifier != "mod_plus1" && s.blesserModifier != "mod_copy" {
		t.Errorf("modifier = %q, want from BlessPool", s.blesserModifier)
	}
}

func TestShopBlesserPhasesAdvanceToAction(t *testing.T) {
	s := NewShop()
	s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")
	s.enterBlesserMode(s.visit.Services[2])

	// Phases 0→1→2→3 advance with no action; the press leaving phase 3 emits.
	for phase := 0; phase < 3; phase++ {
		if a := s.HandleKey(nil, "enter"); a != nil {
			t.Fatalf("phase %d: enter emitted %+v, want nil", phase, a)
		}
		if s.blesserPhase != phase+1 {
			t.Fatalf("phase = %d, want %d", s.blesserPhase, phase+1)
		}
	}
	a := s.HandleKey(nil, "enter")
	if a == nil || a.Type != ShopActionType {
		t.Fatalf("final enter got %+v, want shop action", a)
	}
	if a.Payload["action_type"] != "buy_service" {
		t.Errorf("action_type = %v, want buy_service", a.Payload["action_type"])
	}
	if a.Payload["index"] != 2 {
		t.Errorf("index = %v, want 2 (blesser service)", a.Payload["index"])
	}
}

func TestShopBlesserDeterministicPick(t *testing.T) {
	pick := func() (string, string) {
		s := NewShop()
		s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10, "knight": 8, "red_ally": 3}, "")
		s.enterBlesserMode(s.visit.Services[2])
		return s.blesserCard, s.blesserModifier
	}
	cardA, modA := pick()
	cardB, modB := pick()
	if cardA != cardB || modA != modB {
		t.Errorf("same seed gave (%q,%q) then (%q,%q), want identical", cardA, modA, cardB, modB)
	}
}

func TestShopViewScavengerShowsKeepFraming(t *testing.T) {
	s := NewShop()
	s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")
	s.enterScavengerMode()
	s.HandleKey(nil, "right")

	v := s.View(nil, 80, 24)
	if !strings.Contains(v, "Sell ONE for coins") {
		t.Errorf("view missing keep-two framing:\n%s", v)
	}
	if !strings.Contains(v, "keep ") {
		t.Errorf("selected view missing 'keep' line:\n%s", v)
	}
}

func TestShopViewBlesserPhasesRender(t *testing.T) {
	s := NewShop()
	s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")
	s.enterBlesserMode(s.visit.Services[2])

	if v := s.View(nil, 80, 24); !strings.Contains(v, "chants ancient words") {
		t.Errorf("phase 0 missing chant line:\n%s", v)
	}
	s.HandleKey(nil, "enter")
	if v := s.View(nil, 80, 24); !strings.Contains(v, "chosen for blessing") {
		t.Errorf("phase 1 missing reveal line:\n%s", v)
	}
	s.HandleKey(nil, "enter")
	if v := s.View(nil, 80, 24); !strings.Contains(v, "BLESSED WITH") {
		t.Errorf("phase 2 missing modifier header:\n%s", v)
	}
}

func TestShopBOpensStreetShop(t *testing.T) {
	s := NewShop()
	s.SetVisit(scavengerVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")

	a := s.HandleKey(nil, "b")
	if a == nil || a.Type != ShopActionType {
		t.Fatalf("b got %+v, want shop action", a)
	}
	if a.Payload["action_type"] != "open_street_shop" {
		t.Errorf("action_type = %v, want open_street_shop", a.Payload["action_type"])
	}
	if s.mode != ShopModeServices {
		t.Errorf("mode = %d, want unchanged services (app owns switch)", s.mode)
	}
}
