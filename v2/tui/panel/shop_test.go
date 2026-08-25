package panel

import (
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

func TestShopHandleKeyServicesNavigation(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{
			{Type: "buy_card", Cost: 23, Description: "Random unit"},
			{Type: "buy_pack", Cost: 50, Description: "Basic pack", PackType: "basic"},
		},
	}, []string{}, 100, map[string]int{"farmer": 10}, "")

	if s.cursor != 0 {
		t.Errorf("initial cursor = %d, want 0", s.cursor)
	}

	s.HandleKey(nil, "down")
	if s.cursor != 1 {
		t.Errorf("after down cursor = %d, want 1", s.cursor)
	}

	s.HandleKey(nil, "up")
	if s.cursor != 0 {
		t.Errorf("after up cursor = %d, want 0", s.cursor)
	}

	// J/K aliases
	s.HandleKey(nil, "j")
	if s.cursor != 1 {
		t.Errorf("after j cursor = %d, want 1", s.cursor)
	}
	s.HandleKey(nil, "k")
	if s.cursor != 0 {
		t.Errorf("after k cursor = %d, want 0", s.cursor)
	}

	// Clamp at bounds
	s.HandleKey(nil, "up")
	if s.cursor != 0 {
		t.Errorf("clamp up: cursor = %d, want 0", s.cursor)
	}
	for i := 0; i < 5; i++ {
		s.HandleKey(nil, "down")
	}
	if s.cursor != 1 {
		t.Errorf("clamp down: cursor = %d, want 1", s.cursor)
	}
}

func TestShopHandleKeyServicesEnterEmitsAction(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{
			{Type: "buy_card", Cost: 23, Description: "Random unit"},
			{Type: "buy_pack", Cost: 50, Description: "Basic pack", PackType: "basic"},
		},
	}, []string{}, 100, map[string]int{"farmer": 10}, "")

	// Enter on first service
	a := s.HandleKey(nil, "enter")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "buy_service" || a.Payload["index"] != 0 {
		t.Errorf("enter on first: got %+v", a)
	}

	// Space also works
	s.HandleKey(nil, "down")
	a = s.HandleKey(nil, " ")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "buy_service" || a.Payload["index"] != 1 {
		t.Errorf("space on second: got %+v", a)
	}
}

func TestShopHandleKeyCTogglesToContacts(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{
			{Type: "buy_card", Cost: 23, Description: "Random unit"},
		},
	}, []string{"contact_fence"}, 100, map[string]int{"farmer": 10}, "")

	if s.mode != ShopModeServices {
		t.Errorf("initial mode = %d, want services", s.mode)
	}

	s.HandleKey(nil, "c")
	if s.mode != ShopModeContacts {
		t.Errorf("after c mode = %d, want contacts", s.mode)
	}
	if s.cursor != 0 {
		t.Errorf("cursor reset to %d, want 0", s.cursor)
	}

	// c again toggles back
	s.HandleKey(nil, "c")
	if s.mode != ShopModeServices {
		t.Errorf("after c again mode = %d, want services", s.mode)
	}
}

func TestShopHandleKeyEscExitsContacts(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{"contact_fence"}, 100, map[string]int{}, "")

	s.HandleKey(nil, "c")
	if s.mode != ShopModeContacts {
		t.Errorf("mode not contacts")
	}

	s.HandleKey(nil, "esc")
	if s.mode != ShopModeServices {
		t.Errorf("esc didn't return to services")
	}
}

func TestShopHandleKeyContactNavigation(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{"contact_fence", "discount_all"}, 100, map[string]int{}, "")

	s.HandleKey(nil, "c") // switch to contacts mode

	// Should have owned + available contacts
	// Owned: contact_fence, discount_all (2)
	// Available: contact_blesser, contact_scavenger, extra_service, blessing_control (4)
	// Total: 6
	if s.cursor != 0 {
		t.Errorf("initial contacts cursor = %d, want 0", s.cursor)
	}

	s.HandleKey(nil, "down")
	if s.cursor != 1 {
		t.Errorf("after down cursor = %d, want 1", s.cursor)
	}

	// Navigate to available contacts
	for i := 0; i < 4; i++ {
		s.HandleKey(nil, "down")
	}
	if s.cursor != 5 {
		t.Errorf("cursor = %d, want 5 (last available)", s.cursor)
	}

	// Clamp at bottom
	s.HandleKey(nil, "down")
	if s.cursor != 5 {
		t.Errorf("clamp down: cursor = %d, want 5", s.cursor)
	}
}

func TestShopHandleKeyBuyContactEmitsAction(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{"contact_fence"}, 300, map[string]int{}, "")

	s.HandleKey(nil, "c") // contacts mode

	// Enter on first owned contact (should still emit buy_contact)
	a := s.HandleKey(nil, "enter")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "buy_contact" || a.Payload["contact_id"] != "contact_fence" {
		t.Errorf("enter on owned contact: got %+v", a)
	}

	// Navigate to first available contact (contact_blesser at index 1)
	s.HandleKey(nil, "down")
	a = s.HandleKey(nil, "enter")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "buy_contact" || a.Payload["contact_id"] != "contact_blesser" {
		t.Errorf("enter on available contact: got %+v", a)
	}
}

func TestShopViewNotLoaded(t *testing.T) {
	s := NewShop()
	view := s.View(nil, 80, 24)
	if view == "" {
		t.Error("view should not be empty")
	}
	if !contains(view, "loading") {
		t.Errorf("view should show loading: %s", view)
	}
}

func TestShopViewWithError(t *testing.T) {
	s := NewShop()
	s.SetVisit(nil, nil, 0, nil, "connection refused")
	view := s.View(nil, 80, 24)
	if !contains(view, "connection refused") {
		t.Errorf("view should show error: %s", view)
	}
	if !contains(view, "press q to exit") {
		t.Errorf("view should show exit hint: %s", view)
	}
}

func TestShopViewWithVisit(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{
			{Type: "buy_card", Cost: 23, Description: "Random unit"},
			{Type: "buy_pack", Cost: 50, Description: "Basic pack", PackType: "basic"},
		},
	}, []string{"contact_fence"}, 147, map[string]int{"farmer": 10, "knight": 8}, "")

	view := s.View(nil, 80, 24)
	if !contains(view, "Old Pete") || !contains(view, "peddler") {
		t.Errorf("view should show merchant name/type: %s", view)
	}
	if !contains(view, "Cards for coin") {
		t.Errorf("view should show dialogue: %s", view)
	}
	if !contains(view, "buy_card") || !contains(view, "buy_pack") {
		t.Errorf("view should show services: %s", view)
	}
	if !contains(view, "147💰") {
		t.Errorf("view should show coins: %s", view)
	}
	if !contains(view, "farmer") || !contains(view, "knight") {
		t.Errorf("view should show collection: %s", view)
	}
	if !contains(view, "▶") {
		t.Errorf("view should show selection indicator: %s", view)
	}
}

func TestShopViewContactsMode(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{"contact_fence"}, 300, map[string]int{}, "")

	s.HandleKey(nil, "c")
	view := s.View(nil, 80, 24)
	if !contains(view, "Contacts") {
		t.Errorf("view should show contacts header: %s", view)
	}
	if !contains(view, "Fence Connection") {
		t.Errorf("view should show contact name: %s", view)
	}
	if !contains(view, "Blesser Connection") || !contains(view, "Scavenger Connection") {
		t.Errorf("view should show available contacts: %s", view)
	}
}

func TestShopHandleKeyQExits(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{}, 100, map[string]int{}, "")

	a := s.HandleKey(nil, "q")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "exit_shop" {
		t.Errorf("q should emit exit_shop: got %+v", a)
	}

	// Also test in contacts mode
	s.HandleKey(nil, "c")
	a = s.HandleKey(nil, "q")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "exit_shop" {
		t.Errorf("q in contacts mode should emit exit_shop: got %+v", a)
	}
}

func TestShopSetToast(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1",
		Type:   "peddler",
		Name:   "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{}, 100, map[string]int{}, "")

	s.SetToast("Purchased farmer for 23💰")
	view := s.View(nil, 80, 24)
	if !contains(view, "Purchased farmer") {
		t.Errorf("view should show toast: %s", view)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || contains(s[1:], substr)))
}