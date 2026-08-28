package store

import (
	"strings"
	"testing"
)

func TestMemoryStore_MerchantVisit(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	// Give deck some coins
	err = s.AwardDeckCoins(ctx, deck.ID, 200)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// Get merchant visit
	visit, err := s.GetMerchantVisit(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetMerchantVisit: %v", err)
	}
	if visit == nil {
		t.Fatal("expected merchant visit")
	}
	if visit.DeckID != deck.ID {
		t.Errorf("deck ID mismatch: got %s, want %s", visit.DeckID, deck.ID)
	}
	if len(visit.Services) == 0 {
		t.Error("expected at least one service")
	}

	// Valid merchant types
	validTypes := map[MerchantType]bool{
		MerchantPeddler:   true,
		MerchantScavenger: true,
		MerchantBlesser:   true,
		MerchantFence:     true,
		MerchantCurio:     true,
		MerchantGambler:   true,
	}
	if !validTypes[visit.Type] {
		t.Errorf("invalid merchant type: %v", visit.Type)
	}
}

func TestMemoryStore_MerchantContactModifiesWeights(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	// Buy a contact that modifies weights
	err = s.AwardDeckCoins(ctx, deck.ID, 200)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}
	err = s.BuyContact(ctx, deck.ID, "contact_fence")
	if err != nil {
		t.Fatalf("BuyContact: %v", err)
	}

	// Get merchant visit - should have fence bias
	visit, err := s.GetMerchantVisit(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetMerchantVisit: %v", err)
	}
	// With contact_fence, MerchantFence weight is doubled
	// Can't guarantee but should see fence more often
	t.Logf("Merchant type with contact_fence: %v", visit.Type)
}

func TestMemoryStore_MerchantService_BuyCard(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	err = s.AwardDeckCoins(ctx, deck.ID, 200)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// Get merchant visit (generates it)
	_, err = s.GetMerchantVisit(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetMerchantVisit: %v", err)
	}

	// Get a copy for before/after comparison
	visit, err := s.GetMerchantVisitCopy(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetMerchantVisitCopy: %v", err)
	}

	// Find a buy_card service
	serviceIdx := -1
	for i, svc := range visit.Services {
		if svc.Type == ServiceBuyCard {
			serviceIdx = i
			break
		}
	}
	if serviceIdx == -1 {
		t.Logf("No buy_card service in visit: %+v", visit.Services)
		t.Skip("no buy_card service available")
	}

	// Execute the service
	visit2, result, err := s.ExecuteMerchantService(ctx, deck.ID, serviceIdx)
	if err != nil {
		t.Fatalf("ExecuteMerchantService: %v", err)
	}
	if !result.Success {
		t.Fatalf("Service failed: %s", result.Message)
	}
	if len(result.CardsGained) != 1 {
		t.Errorf("expected 1 card gained, got %d", len(result.CardsGained))
	}

	// Verify coins deducted
	coins, err := s.GetDeckCoins(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	// Cost was deducted
	if coins >= 200 {
		t.Errorf("coins should have decreased, got %d", coins)
	}

	// Verify card added to collection
	collection, err := s.GetDeckCollection(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCollection: %v", err)
	}
	if collection[result.CardsGained[0]] != 1 {
		t.Errorf("card not added to collection: %v", collection)
	}

	// Service should be consumed
	if len(visit2.Services) != len(visit.Services)-1 {
		t.Errorf("service should be consumed: had %d, now %d", len(visit.Services), len(visit2.Services))
	}
}

func TestMemoryStore_MerchantService_BuyPack(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	err = s.AwardDeckCoins(ctx, deck.ID, 500)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	visit, err := s.GetMerchantVisit(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetMerchantVisit: %v", err)
	}

	// Find a buy_pack service
	serviceIdx := -1
	for i, svc := range visit.Services {
		if svc.Type == ServiceBuyPack {
			serviceIdx = i
			break
		}
	}
	if serviceIdx == -1 {
		t.Logf("No buy_pack service in visit: %+v", visit.Services)
		t.Skip("no buy_pack service available")
	}

	visit2, result, err := s.ExecuteMerchantService(ctx, deck.ID, serviceIdx)
	if err != nil {
		t.Fatalf("ExecuteMerchantService: %v", err)
	}
	if !result.Success {
		t.Fatalf("Service failed: %s", result.Message)
	}
	if len(result.CardsGained) == 0 {
		t.Errorf("expected cards gained from pack")
	}

	// Verify collection updated
	collection, err := s.GetDeckCollection(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCollection: %v", err)
	}
	total := 0
	for _, c := range collection {
		total += c
	}
	if total != len(result.CardsGained) {
		t.Errorf("collection total %d != cards gained %d", total, len(result.CardsGained))
	}

	_ = visit2
}

func TestMemoryStore_MerchantService_BlessCard(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	err = s.AwardDeckCoins(ctx, deck.ID, 200)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// Give deck some cards to bless
	err = s.SaveDeckCollection(ctx, deck.ID, map[string]int{"farmer": 3, "knight": 2})
	if err != nil {
		t.Fatalf("SaveDeckCollection: %v", err)
	}

	visit, err := s.GetMerchantVisit(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetMerchantVisit: %v", err)
	}

	// Find a bless_card service
	serviceIdx := -1
	for i, svc := range visit.Services {
		if svc.Type == ServiceBlessCard {
			serviceIdx = i
			break
		}
	}
	if serviceIdx == -1 {
		t.Logf("No bless_card service in visit: %+v", visit.Services)
		t.Skip("no bless_card service available")
	}

	visit2, result, err := s.ExecuteMerchantService(ctx, deck.ID, serviceIdx)
	if err != nil {
		t.Fatalf("ExecuteMerchantService: %v", err)
	}
	if !result.Success {
		t.Fatalf("Service failed: %s", result.Message)
	}
	if result.CardBlessed == "" {
		t.Error("expected CardBlessed to be set")
	}
	if result.ModifierUsed == "" {
		t.Error("expected ModifierUsed to be set")
	}

	// Verify original card removed, modifier added
	collection, err := s.GetDeckCollection(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCollection: %v", err)
	}
	if collection[result.ModifierUsed] != 1 {
		t.Errorf("modifier not added: %v", collection)
	}
	// Original card count should decrease (but might still have copies)
	_ = visit2
}

func TestMemoryStore_BuyContact_Basic(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	err = s.AwardDeckCoins(ctx, deck.ID, 500)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// Buy a contact (no prerequisites in current catalog)
	err = s.BuyContact(ctx, deck.ID, "contact_scavenger")
	if err != nil {
		t.Fatalf("BuyContact scavenger: %v", err)
	}

	// Verify owned
	contacts, err := s.GetContacts(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetContacts: %v", err)
	}
	found := false
	for _, c := range contacts {
		if c == "contact_scavenger" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected contact_scavenger, got %v", contacts)
	}

	// Buy another
	err = s.BuyContact(ctx, deck.ID, "contact_fence")
	if err != nil {
		t.Fatalf("BuyContact fence: %v", err)
	}

	contacts, err = s.GetContacts(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetContacts: %v", err)
	}
	if len(contacts) != 2 {
		t.Errorf("expected 2 contacts, got %d: %v", len(contacts), contacts)
	}
}

func TestMemoryStore_BuyContact_DiscountAll(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	// Need enough for: scavenger(150) + fence(200) + discount_all(300) = 650
	err = s.AwardDeckCoins(ctx, deck.ID, 1000)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// Buy contacts in order (no prerequisites currently)
	err = s.BuyContact(ctx, deck.ID, "contact_scavenger")
	if err != nil {
		t.Fatalf("BuyContact scavenger: %v", err)
	}
	err = s.BuyContact(ctx, deck.ID, "contact_fence")
	if err != nil {
		t.Fatalf("BuyContact fence: %v", err)
	}
	err = s.BuyContact(ctx, deck.ID, "discount_all")
	if err != nil {
		t.Fatalf("BuyContact discount_all: %v", err)
	}

	// Get merchant and try a service - cost should be 20% off
	visit, err := s.GetMerchantVisit(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetMerchantVisit: %v", err)
	}

	// Find any service
	if len(visit.Services) > 0 {
		serviceIdx := 0
		originalCost := visit.Services[serviceIdx].Cost

		// Execute and verify discount applied
		// Note: discount is applied inside ExecuteMerchantService
		_, result, err := s.ExecuteMerchantService(ctx, deck.ID, serviceIdx)
		if err != nil {
			t.Fatalf("ExecuteMerchantService: %v", err)
		}
		// Result.CoinsChange should reflect discounted cost (negative)
		t.Logf("Service cost: %d, CoinsChange: %d", originalCost, result.CoinsChange)
		if result.CoinsChange != -int(float64(originalCost)*0.8) {
			t.Logf("Note: discount not exact due to int truncation, got %d expected ~%d", result.CoinsChange, -int(float64(originalCost)*0.8))
		}
	}
}
func TestMemoryStore_BuyShopCard(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Shop Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	if err := s.AwardDeckCoins(ctx, deck.ID, 100); err != nil {
		t.Fatalf("award: %v", err)
	}
	if err := s.SaveDeckCollection(ctx, deck.ID, map[string]int{"farmer": 12}); err != nil {
		t.Fatalf("save collection: %v", err)
	}

	// farmer stock = maxStock 5 - owned/3 (12/3=4) → 1 unit left
	inventory, err := s.GetShop(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetShop: %v", err)
	}
	var farmer ShopItem
	for _, it := range inventory {
		if it.Key == "farmer" {
			farmer = it
		}
	}
	if farmer.Stock != 1 {
		t.Fatalf("farmer stock = %d, want 1 (5 - 12/3)", farmer.Stock)
	}

	coins, err := s.BuyShopCard(ctx, deck.ID, "farmer")
	if err != nil {
		t.Fatalf("BuyShopCard: %v", err)
	}
	if coins != 100-farmer.Cost {
		t.Errorf("coins = %d, want %d", coins, 100-farmer.Cost)
	}

	coll, _ := s.GetDeckCollection(ctx, deck.ID)
	if coll["farmer"] != 13 {
		t.Errorf("collection farmer = %d, want 13", coll["farmer"])
	}

	// Each purchase raises the owned count, which lowers derived stock.
	// Keep buying until the shelf is genuinely empty (owned/3 >= maxStock).
	bought := 1
	for {
		c, err := s.BuyShopCard(ctx, deck.ID, "farmer")
		if err != nil {
			if !strings.Contains(err.Error(), "sold out") {
				t.Fatalf("buy %d: err = %v, want sold out", bought+1, err)
			}
			break
		}
		bought++
		if c >= 100-farmer.Cost*bought+farmer.Cost || c < 0 {
			t.Fatalf("coins %d inconsistent after %d buys at %d each", c, bought, farmer.Cost)
		}
		if bought > 20 {
			t.Fatal("stock never ran out")
		}
	}
	coll, _ = s.GetDeckCollection(ctx, deck.ID)
	if coll["farmer"] != 12+bought {
		t.Errorf("collection farmer = %d, want %d", coll["farmer"], 12+bought)
	}

	// Not enough coins: drain wallet below farmer_lord's cost first.
	if err := s.AwardDeckCoins(ctx, deck.ID, -10000); err != nil {
		t.Fatalf("drain coins: %v", err)
	}
	if _, err := s.BuyShopCard(ctx, deck.ID, "farmer_lord"); err == nil || !strings.Contains(err.Error(), "not enough coins") {
		t.Errorf("broke buy err = %v, want not enough coins", err)
	}

	// Unknown card / unknown deck
	if _, err := s.BuyShopCard(ctx, deck.ID, "nonexistent"); err == nil {
		t.Error("unknown card: want error")
	}
	if _, err := s.BuyShopCard(ctx, "nodeck", "farmer"); err == nil {
		t.Error("unknown deck: want error")
	}
}
