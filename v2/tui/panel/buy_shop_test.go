package panel

import (
	"strings"
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

func buyShopFixture() []api.ShopItem {
	return []api.ShopItem{
		{Key: "farmer", Name: "Farmer", Cost: 12, Stock: 5, Description: "Score 2"},
		{Key: "farmer_lord", Name: "Farmer Lord", Cost: 40, Stock: 1, Description: "Turn end: 3+ farmers = +3"},
		{Key: "mod_copy", Name: "Duplicate Card", Cost: 25, Stock: 0, Description: "Duplicate a card"},
	}
}

func TestBuyShopBrowseNavigationClamps(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 100, map[string]int{}, "")

	b.HandleKey(nil, "down")
	if b.cursor != 1 {
		t.Errorf("after down cursor = %d, want 1", b.cursor)
	}
	for i := 0; i < 10; i++ {
		b.HandleKey(nil, "j")
	}
	if b.cursor != len(b.inventory)-1 {
		t.Errorf("clamp down: cursor = %d, want %d", b.cursor, len(b.inventory)-1)
	}
	for i := 0; i < 10; i++ {
		b.HandleKey(nil, "k")
	}
	if b.cursor != 0 {
		t.Errorf("clamp up: cursor = %d, want 0", b.cursor)
	}
}

func TestBuyShopEnterAffordableEntersConfirm(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 100, map[string]int{}, "")

	a := b.HandleKey(nil, "enter")
	if a != nil {
		t.Fatalf("enter emitted %+v, want nil (mode switch)", a)
	}
	if b.mode != BuyShopModeConfirm {
		t.Errorf("mode = %d, want confirm", b.mode)
	}
	if b.confirmIndex != 0 {
		t.Errorf("confirmIndex = %d, want 0", b.confirmIndex)
	}
}

func TestBuyShopConfirmYesEmitsBuyAction(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 100, map[string]int{}, "")
	b.HandleKey(nil, "down") // farmer_lord
	b.HandleKey(nil, "enter")

	a := b.HandleKey(nil, "y")
	if a == nil || a.Type != BuyShopActionType {
		t.Fatalf("got %+v, want buy_shop action", a)
	}
	if a.Payload["action_type"] != "buy_card" {
		t.Errorf("action_type = %v, want buy_card", a.Payload["action_type"])
	}
	if _, ok := a.Payload["index"]; ok {
		t.Error("payload should not carry index — server buys by card_key")
	}
	if a.Payload["card_key"] != "farmer_lord" {
		t.Errorf("card_key = %v, want farmer_lord", a.Payload["card_key"])
	}
	if a.Payload["cost"] != 40 {
		t.Errorf("cost = %v, want 40", a.Payload["cost"])
	}

	// enter and space also confirm
	b2 := NewBuyShop()
	b2.SetInventory("d1", buyShopFixture(), 100, map[string]int{}, "")
	b2.HandleKey(nil, "enter")
	if a := b2.HandleKey(nil, " "); a == nil || a.Payload["card_key"] != "farmer" {
		t.Errorf("space confirm got %+v", a)
	}
}

func TestBuyShopConfirmNoReturnsToBrowse(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 100, map[string]int{}, "")
	b.HandleKey(nil, "enter")

	if a := b.HandleKey(nil, "n"); a != nil {
		t.Fatalf("n emitted %+v, want nil", a)
	}
	if b.mode != BuyShopModeBrowse {
		t.Errorf("mode = %d, want browse", b.mode)
	}
	if b.confirmIndex != -1 {
		t.Errorf("confirmIndex = %d, want -1", b.confirmIndex)
	}

	// esc cancels too
	b.HandleKey(nil, "enter")
	if a := b.HandleKey(nil, "esc"); a != nil {
		t.Fatalf("esc in confirm emitted %+v, want nil", a)
	}
	if b.mode != BuyShopModeBrowse {
		t.Errorf("esc mode = %d, want browse", b.mode)
	}
}

func TestBuyShopSoldOutToast(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 100, map[string]int{}, "")
	b.HandleKey(nil, "j") // sold-out mod_copy
	b.HandleKey(nil, "j")

	a := b.HandleKey(nil, "enter")
	if a != nil {
		t.Fatalf("enter on sold out emitted %+v, want nil", a)
	}
	if !strings.Contains(b.toast, "sold out") {
		t.Errorf("toast = %q, want sold-out message", b.toast)
	}
	if b.mode != BuyShopModeBrowse {
		t.Errorf("mode = %d, want browse (no confirm)", b.mode)
	}
}

func TestBuyShopCantAffordToast(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 35, map[string]int{}, "")
	b.HandleKey(nil, "j") // farmer_lord, cost 40

	if a := b.HandleKey(nil, "enter"); a != nil {
		t.Fatalf("enter on unaffordable emitted %+v, want nil", a)
	}
	if !strings.Contains(b.toast, "Need 5💰 more") {
		t.Errorf("toast = %q, want 'Need 5💰 more'", b.toast)
	}
}

func TestBuyShopQExits(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 100, map[string]int{}, "")

	a := b.HandleKey(nil, "q")
	if a == nil || a.Type != BuyShopActionType || a.Payload["action_type"] != "exit_buy_shop" {
		t.Fatalf("q got %+v, want exit_buy_shop action", a)
	}
}

func TestBuyShopViewRendersInventoryAndToast(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 35, map[string]int{"farmer": 6}, "")
	v := b.View(nil, 80, 24)

	for _, want := range []string{"Farmer Lord", "SOLD OUT", "Your Coins"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}

	b.HandleKey(nil, "j")
	b.HandleKey(nil, "enter") // can't afford → toast
	v = b.View(nil, 80, 24)
	if !strings.Contains(v, "Need 5💰 more") {
		t.Errorf("view missing toast:\n%s", v)
	}
}

func TestBuyShopViewConfirmShowsPrompt(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 100, map[string]int{}, "")
	b.HandleKey(nil, "down")
	b.HandleKey(nil, "enter") // confirm mode

	v := b.View(nil, 80, 24)
	if !strings.Contains(v, "(y/n)") {
		t.Errorf("confirm view missing y/n prompt:\n%s", v)
	}
}

func TestBuyShopViewNotLoadedAndError(t *testing.T) {
	b := NewBuyShop()
	if v := b.View(nil, 40, 10); !strings.Contains(v, "loading shop") {
		t.Errorf("unloaded view = %q, want loading message", v)
	}

	b.SetInventory("d1", nil, 0, nil, "deck not found")
	if v := b.View(nil, 40, 10); !strings.Contains(v, "deck not found") {
		t.Errorf("error view = %q, want error text", v)
	}
	// Error state swallows keys except q/esc
	if a := b.HandleKey(nil, "enter"); a != nil {
		t.Errorf("enter in error state emitted %+v, want nil", a)
	}
	if a := b.HandleKey(nil, "q"); a == nil || a.Payload["action_type"] != "exit_buy_shop" {
		t.Errorf("q in error state got %+v, want exit_buy_shop", a)
	}
}

func TestBuyShopApplyPurchase(t *testing.T) {
	b := NewBuyShop()
	b.SetInventory("d1", buyShopFixture(), 100, map[string]int{"farmer": 6}, "")
	b.HandleKey(nil, "down") // farmer_lord
	b.HandleKey(nil, "enter")

	b.ApplyPurchase("farmer_lord", 60)

	if b.coins != 60 {
		t.Errorf("coins = %d, want 60", b.coins)
	}
	if b.inventory[1].Stock != 0 {
		t.Errorf("stock = %d, want 0", b.inventory[1].Stock)
	}
	if b.mode != BuyShopModeBrowse || b.confirmIndex != -1 {
		t.Errorf("mode/index = %d/%d, want browse/-1", b.mode, b.confirmIndex)
	}
	// Success toast set after ApplyPurchase survives; sold-out row now toasts.
	b.SetToast("Bought Farmer Lord")
	if v := b.View(nil, 80, 24); !strings.Contains(v, "Bought Farmer Lord") {
		t.Errorf("view missing success toast:\n%s", v)
	}
}
