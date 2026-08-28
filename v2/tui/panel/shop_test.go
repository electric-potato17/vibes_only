package panel

import (
	"strings"
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

func shopVisit() *api.MerchantVisit {
	return &api.MerchantVisit{
		DeckID:   "d1",
		Type:     "peddler",
		Name:     "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{
			{Type: "buy_card", Cost: 23, Description: "Random unit"},
			{Type: "buy_pack", Cost: 50, Description: "Basic pack", PackType: "basic"},
		},
	}
}

func TestShopHandleKeyServicesNavigation(t *testing.T) {
	s := NewShop()
	s.SetVisit(shopVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")

	if sel := s.list.Sel(); sel != 0 {
		t.Errorf("initial sel = %d, want 0", sel)
	}

	s.HandleKey(nil, "down")
	if sel := s.list.Sel(); sel != 1 {
		t.Errorf("after down sel = %d, want 1", sel)
	}

	s.HandleKey(nil, "up")
	if sel := s.list.Sel(); sel != 0 {
		t.Errorf("after up sel = %d, want 0", sel)
	}

	s.HandleKey(nil, "j")
	if sel := s.list.Sel(); sel != 1 {
		t.Errorf("after j sel = %d, want 1", sel)
	}
	s.HandleKey(nil, "k")
	if sel := s.list.Sel(); sel != 0 {
		t.Errorf("after k sel = %d, want 0", sel)
	}

	for i := 0; i < 5; i++ {
		s.HandleKey(nil, "down")
	}
	if sel := s.list.Sel(); sel != 1 {
		t.Errorf("clamp down: sel = %d, want 1 (2 services)", sel)
	}
}

func TestShopHandleKeyEnterEmitsAction(t *testing.T) {
	s := NewShop()
	s.SetVisit(shopVisit(), []string{}, 100, map[string]int{"farmer": 10}, "")

	a := s.HandleKey(nil, "enter")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "buy_service" || a.Payload["index"] != 0 {
		t.Errorf("enter on first: got %+v", a)
	}

	s.HandleKey(nil, "down")
	a = s.HandleKey(nil, " ")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "buy_service" || a.Payload["index"] != 1 {
		t.Errorf("space on second: got %+v", a)
	}
}

func TestShopHandleKeyCTogglesToContacts(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID:   "d1",
		Type:     "peddler",
		Name:     "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{{Type: "buy_card", Cost: 23, Description: "Random unit"}},
	}, []string{"contact_fence"}, 100, map[string]int{"farmer": 10}, "")

	if s.Mode() != ShopModeServices {
		t.Errorf("initial mode = %d, want services", s.Mode())
	}

	s.HandleKey(nil, "c")
	if s.Mode() != ShopModeContacts {
		t.Errorf("after c mode = %d, want contacts", s.Mode())
	}
	if sel := s.list.Sel(); sel != 0 {
		t.Errorf("cursor reset to %d, want 0", sel)
	}

	// c again toggles back
	s.HandleKey(nil, "c")
	if s.Mode() != ShopModeServices {
		t.Errorf("after c again mode = %d, want services", s.Mode())
	}
}

func TestShopHandleKeyEscExitsContacts(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID:   "d1",
		Type:     "peddler",
		Name:     "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{"contact-fence"}, 100, map[string]int{}, "")

	s.HandleKey(nil, "c")
	if s.Mode() != ShopModeContacts {
		t.Error("mode not contacts")
	}

	s.HandleKey(nil, "esc")
	if s.Mode() != ShopModeServices {
		t.Errorf("esc didn't return to services")
	}
}

func TestShopHandleKeyContactNavigation(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID:   "d1",
		Type:     "peddler",
		Name:     "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{"contact_fence", "discount_all"}, 100, map[string]int{}, "")

	s.HandleKey(nil, "c") // switch to contacts mode

	// Owned: contact_fence, discount_all (2)
	// Available: contact_blesser, contact_scavenger, extra_service, blessing_control (4)
	// Total: 6
	if sel := s.list.Sel(); sel != 0 {
		t.Errorf("initial contacts sel = %d, want 0", sel)
	}
	if n := len(s.list.items); n != 6 {
		t.Errorf("contacts item count = %d, want 6", n)
	}

	s.HandleKey(nil, "down")
	if sel := s.list.Sel(); sel != 1 {
		t.Errorf("after down sel = %d, want 1", sel)
	}

	// Clamp at bottom (6 rows, last index 5)
	for i := 0; i < 8; i++ {
		s.HandleKey(nil, "down")
	}
	if sel := s.list.Sel(); sel != 5 {
		t.Errorf("clamp bottom: sel = %d, want 5", sel)
	}
}

func TestShopHandleKeyBuyContactEmitsAction(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID:   "d1",
		Type:     "peddler",
		Name:     "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{"contact_fence"}, 300, map[string]int{}, "")

	s.HandleKey(nil, "c") // contacts mode

	// Enter on first owned contact (should NOT buy - owned)
	a := s.HandleKey(nil, "enter")
	if a != nil {
		t.Errorf("enter on owned contact: got %+v, want nil", a)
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
	if !strings.Contains(view, "loading") {
		t.Errorf("view should show loading: %s", view)
	}
}

func TestShopViewWithError(t *testing.T) {
	s := NewShop()
	s.SetVisit(nil, nil, 0, nil, "connection refused")
	view := s.View(nil, 80, 24)
	if !strings.Contains(view, "connection refused") {
		t.Errorf("view should show error: %s", view)
	}
	if !strings.Contains(view, "press q to exit") {
		t.Errorf("view should show exit hint: %s", view)
	}
}

func TestShopViewWithVisit(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID:   "d1",
		Type:     "peddler",
		Name:     "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{
			{Type: "buy_card", Cost: 23, Description: "Random unit"},
			{Type: "buy_pack", Cost: 50, Description: "Basic pack", PackType: "basic"},
		},
	}, []string{"contact-fence"}, 147, map[string]int{"farmer": 10, "knight": 8}, "")

	view := s.View(nil, 80, 24)
	if !strings.Contains(view, "Old Pete") || !strings.Contains(view, "peddler") {
		t.Errorf("view should show merchant name/type: %s", view)
	}
	if !strings.Contains(view, "Cards for coin") {
		t.Errorf("view should show dialogue: %s", view)
	}
	if !strings.Contains(view, "buy_card") || !strings.Contains(view, "basic pack") {
		t.Errorf("view should show services: %s", view)
	}
	if !strings.Contains(view, "147💰") {
		t.Errorf("view should show coins: %s", view)
	}
	if !strings.Contains(view, "▶") {
		t.Errorf("view should show selection indicator: %s", view)
	}
}

func TestShopViewContactsMode(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID:   "d1",
		Type:     "peddler",
		Name:     "Old Pete",
		Dialogue: "Cards for coin!",
		Services: []api.MerchantService{},
	}, []string{"contact_fence"}, 300, map[string]int{}, "")

	s.HandleKey(nil, "c")
	view := s.View(nil, 80, 24)
	if !strings.Contains(view, "Contacts") {
		t.Errorf("view should show contacts header: %s", view)
	}
	if !strings.Contains(view, "Fence Connection") {
		t.Errorf("view should show contact name: %s", view)
	}
	if !strings.Contains(view, "Blesser Connection") || !strings.Contains(view, "Scavenger Connection") {
		t.Errorf("view should show available contacts: %s", view)
	}
}

func TestShopEnterOnExpandedItemSelects(t *testing.T) {
	s := NewShop()
	s.SetVisit(shopVisit(), []string{}, 100, map[string]int{}, "")

	// Right expands the focused (first) service.
	s.HandleKey(nil, "right")
	if rows := s.list.visibleRows(); rows != 3 {
		t.Fatalf("after right rows = %d, want 3 (2 items + 1 content)", rows)
	}

	// Enter from the open content row still fires the first item's action.
	a := s.HandleKey(nil, "enter")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "buy_service" || a.Payload["index"] != 0 {
		t.Errorf("enter after expand: got %+v", a)
	}

	// Left collapses back to header-only count.
	s.HandleKey(nil, "left")
	if rows := s.list.visibleRows(); rows != 2 {
		t.Errorf("after left rows = %d, want 2", rows)
	}
}

func TestShopLeftCollapsesOpenItem(t *testing.T) {
	s := NewShop()
	s.SetVisit(shopVisit(), []string{}, 100, map[string]int{}, "")

	s.HandleKey(nil, "right")
	if rows := s.list.visibleRows(); rows != 3 {
		t.Fatalf("after right rows = %d, want 3", rows)
	}
	s.HandleKey(nil, "left")
	if rows := s.list.visibleRows(); rows != 2 {
		t.Errorf("left should collapse: rows = %d, want 2", rows)
	}
}

func TestShopViewExpandedPackShowsContents(t *testing.T) {
	s := NewShop()
	s.SetVisit(&api.MerchantVisit{
		DeckID: "d1", Type: "peddler", Name: "Old Pete", Dialogue: "Cards for coin!",
		Services: []api.MerchantService{
			{Type: "buy_pack", Cost: 50, PackType: "starter", Description: "Starter pack"},
		},
	}, []string{}, 100, map[string]int{}, "")

	// Collapsed: pack header with cost tag.
	base := s.View(nil, 80, 24)
	if !strings.Contains(base, "starter pack") {
		t.Errorf("collapsed should show pack header: %s", base)
	}

	// Expand: contents breakdown renders (farmer×3, knight×2).
	s.HandleKey(nil, "right")
	exp := strings.ToLower(s.View(nil, 80, 24))
	if !strings.Contains(exp, "farmer") || !strings.Contains(exp, "knight") {
		t.Errorf("expanded pack should show card contents: %s", exp)
	}
}

func TestShopHandleKeyQExits(t *testing.T) {
	s := NewShop()
	s.SetVisit(shopVisit(), []string{}, 100, map[string]int{}, "")

	a := s.HandleKey(nil, "q")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "exit_shop" {
		t.Errorf("q should emit exit_shop: got %+v", a)
	}
}

func TestShopHandleKeyEscExitsAtRoot(t *testing.T) {
	s := NewShop()
	s.SetVisit(shopVisit(), []string{}, 100, map[string]int{}, "")

	// Services at root (nothing expanded): esc backs out of the shop.
	a := s.HandleKey(nil, "esc")
	if a == nil || a.Type != ShopActionType || a.Payload["action_type"] != "exit_shop" {
		t.Errorf("esc at root should emit exit_shop: got %+v", a)
	}
}

func TestShopHandleKeyEscCollapsesOpenItem(t *testing.T) {
	s := NewShop()
	s.SetVisit(shopVisit(), []string{}, 100, map[string]int{}, "")

	s.HandleKey(nil, "right") // expand first service (openable: has description)
	if rows := s.list.visibleRows(); rows != 3 {
		t.Fatalf("after right rows = %d, want 3 (2 items + 1 content)", rows)
	}

	s.HandleKey(nil, "esc")
	if rows := s.list.visibleRows(); rows != 2 {
		t.Errorf("after esc rows = %d, want 2", rows)
	}

	// Now at root, esc backs out of the shop.
	a := s.HandleKey(nil, "esc")
	if a == nil || a.Payload["action_type"] != "exit_shop" {
		t.Errorf("esc after collapse should exit_shop: got %+v", a)
	}
}

func TestShopSetToast(t *testing.T) {
	s := NewShop()
	s.SetVisit(shopVisit(), []string{}, 100, map[string]int{}, "")

	s.SetToast("Purchased farmer for 23💰")
	view := s.View(nil, 80, 24)
	if !strings.Contains(view, "Purchased farmer") {
		t.Errorf("view should show toast: %s", view)
	}
}

