package store

import (
	"context"
	"testing"
)

var ctx = context.Background()

func TestMemoryStore_DeckCards(t *testing.T) {
	s := NewMemoryStore()

	// Create a deck first
	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	// Empty cards for new deck
	cards, err := s.GetDeck(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeck: %v", err)
	}
	if len(cards.Cards) != 0 {
		t.Errorf("expected empty cards, got %v", cards.Cards)
	}

	// Save some cards to deck
	err = s.SaveDeckCards(ctx, deck.ID, Deck{"farmer": 3, "knight": 1})
	if err != nil {
		t.Fatalf("SaveDeckCards: %v", err)
	}

	// Retrieve them
	cards, err = s.GetDeck(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeck: %v", err)
	}
	if cards.Cards["farmer"] != 3 {
		t.Errorf("farmer count: got %d, want 3", cards.Cards["farmer"])
	}
	if cards.Cards["knight"] != 1 {
		t.Errorf("knight count: got %d, want 1", cards.Cards["knight"])
	}
}

func TestMemoryStore_SaveDeckCards(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	// Save initial cards
	err = s.SaveDeckCards(ctx, deck.ID, Deck{"farmer": 5})
	if err != nil {
		t.Fatalf("SaveDeckCards: %v", err)
	}

	// Overwrite with new cards
	err = s.SaveDeckCards(ctx, deck.ID, Deck{"knight": 2})
	if err != nil {
		t.Fatalf("SaveDeckCards: %v", err)
	}

	cards, err := s.GetDeck(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeck: %v", err)
	}
	if len(cards.Cards) != 1 {
		t.Errorf("expected 1 card type, got %d", len(cards.Cards))
	}
	if cards.Cards["knight"] != 2 {
		t.Errorf("knight count: got %d, want 2", cards.Cards["knight"])
	}
	if cards.Cards["farmer"] != 0 {
		t.Errorf("farmer should be gone, got %d", cards.Cards["farmer"])
	}
}

func TestMemoryStore_DeckCoins(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	// Default balance is 0
	coins, err := s.GetDeckCoins(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 0 {
		t.Errorf("expected 0 coins, got %d", coins)
	}
}

func TestMemoryStore_AwardDeckCoins(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	// Award positive coins
	err = s.AwardDeckCoins(ctx, deck.ID, 10)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	coins, err := s.GetDeckCoins(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 10 {
		t.Errorf("expected 10 coins, got %d", coins)
	}

	// Award more coins
	err = s.AwardDeckCoins(ctx, deck.ID, 5)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	coins, err = s.GetDeckCoins(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 15 {
		t.Errorf("expected 15 coins, got %d", coins)
	}

	// Deduct coins (negative amount)
	err = s.AwardDeckCoins(ctx, deck.ID, -3)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	coins, err = s.GetDeckCoins(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 12 {
		t.Errorf("expected 12 coins, got %d", coins)
	}
}

func TestMemoryStore_IndependentDecks(t *testing.T) {
	s := NewMemoryStore()

	deck1, err := s.CreateDeck(ctx, "p1", "Deck 1")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	deck2, err := s.CreateDeck(ctx, "p1", "Deck 2")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	err = s.SaveDeckCards(ctx, deck1.ID, Deck{"farmer": 3})
	if err != nil {
		t.Fatalf("SaveDeckCards: %v", err)
	}
	err = s.AwardDeckCoins(ctx, deck1.ID, 10)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// deck2 should have nothing
	cards, err := s.GetDeck(ctx, deck2.ID)
	if err != nil {
		t.Fatalf("GetDeck: %v", err)
	}
	if len(cards.Cards) != 0 {
		t.Errorf("deck2 should have no cards, got %v", cards.Cards)
	}

	coins, err := s.GetDeckCoins(ctx, deck2.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 0 {
		t.Errorf("deck2 should have 0 coins, got %d", coins)
	}

	// deck1 should still have its data
	cards, err = s.GetDeck(ctx, deck1.ID)
	if err != nil {
		t.Fatalf("GetDeck: %v", err)
	}
	if cards.Cards["farmer"] != 3 {
		t.Errorf("deck1 farmer count: got %d, want 3", cards.Cards["farmer"])
	}

	coins, err = s.GetDeckCoins(ctx, deck1.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 10 {
		t.Errorf("deck1 coins: got %d, want 10", coins)
	}
}

// ─── Shop Tests ───────────────────────────────────────────────────────────

func TestMemoryStore_GetPackCatalog(t *testing.T) {
	s := NewMemoryStore()

	catalog, err := s.GetPackCatalog(ctx)
	if err != nil {
		t.Fatalf("GetPackCatalog: %v", err)
	}
	if len(catalog) != 3 {
		t.Errorf("expected 3 pack types, got %d", len(catalog))
	}
	if catalog[0].Type != "basic" {
		t.Errorf("first pack type: got %s, want basic", catalog[0].Type)
	}
	if catalog[1].Type != "premium" {
		t.Errorf("second pack type: got %s, want premium", catalog[1].Type)
	}
	if catalog[2].Type != "modifier" {
		t.Errorf("third pack type: got %s, want modifier", catalog[2].Type)
	}
}

func TestMemoryStore_OpenPack_Basic(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	// Give deck some coins
	err = s.AwardDeckCoins(ctx, deck.ID, 100)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// Open a basic pack
	cards, err := s.OpenPack(ctx, deck.ID, "basic")
	if err != nil {
		t.Fatalf("OpenPack: %v", err)
	}
	if len(cards) != 5 {
		t.Errorf("expected 5 cards, got %d", len(cards))
	}

	// Check coins were deducted (50)
	coins, err := s.GetDeckCoins(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 50 {
		t.Errorf("expected 50 coins remaining, got %d", coins)
	}

	// Check cards were added to collection
	collection, err := s.GetDeckCollection(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCollection: %v", err)
	}
	total := 0
	for _, count := range collection {
		total += count
	}
	if total != 5 {
		t.Errorf("expected 5 total cards in collection, got %d", total)
	}
}

func TestMemoryStore_OpenPack_InsufficientCoins(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	// Try to open pack with 0 coins
	_, err = s.OpenPack(ctx, deck.ID, "basic")
	if err == nil {
		t.Fatal("expected error for insufficient coins")
	}
	if err.Error() != "not enough coins: have 0, need 50" {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestMemoryStore_OpenPack_UnknownType(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	err = s.AwardDeckCoins(ctx, deck.ID, 100)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	_, err = s.OpenPack(ctx, deck.ID, "nonexistent")
	if err == nil {
		t.Fatal("expected error for unknown pack type")
	}
	if err.Error() != "unknown pack type: nonexistent" {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestMemoryStore_SellCard(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}

	// Give deck some cards and coins
	err = s.SaveDeckCollection(ctx, deck.ID, map[string]int{"farmer": 3, "knight": 1})
	if err != nil {
		t.Fatalf("SaveDeckCollection: %v", err)
	}
	err = s.AwardDeckCoins(ctx, deck.ID, 10)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// Sell a farmer (sell value = 1)
	earned, err := s.SellCard(ctx, deck.ID, "farmer")
	if err != nil {
		t.Fatalf("SellCard: %v", err)
	}
	if earned != 1 {
		t.Errorf("expected 1 coin for farmer, got %d", earned)
	}

	// Check coins increased
	coins, err := s.GetDeckCoins(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 11 {
		t.Errorf("expected 11 coins, got %d", coins)
	}

	// Check collection decreased
	collection, err := s.GetDeckCollection(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCollection: %v", err)
	}
	if collection["farmer"] != 2 {
		t.Errorf("expected 2 farmers remaining, got %d", collection["farmer"])
	}
	if collection["knight"] != 1 {
		t.Errorf("knight should be unchanged, got %d", collection["knight"])
	}
}

func TestMemoryStore_SellCard_NotOwned(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	err = s.SaveDeckCollection(ctx, deck.ID, map[string]int{"farmer": 1})
	if err != nil {
		t.Fatalf("SaveDeckCollection: %v", err)
	}

	// Try to sell a knight they don't have
	_, err = s.SellCard(ctx, deck.ID, "knight")
	if err == nil {
		t.Fatal("expected error for selling unowned card")
	}
	if err.Error() != "deck does not have card: knight" {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestMemoryStore_SellCard_RemovesLastCopy(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	err = s.SaveDeckCollection(ctx, deck.ID, map[string]int{"farmer": 1})
	if err != nil {
		t.Fatalf("SaveDeckCollection: %v", err)
	}

	// Sell the only farmer
	earned, err := s.SellCard(ctx, deck.ID, "farmer")
	if err != nil {
		t.Fatalf("SellCard: %v", err)
	}
	if earned != 1 {
		t.Errorf("expected 1 coin, got %d", earned)
	}

	// Collection should be empty for that card
	collection, err := s.GetDeckCollection(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCollection: %v", err)
	}
	if _, ok := collection["farmer"]; ok {
		t.Errorf("farmer should be removed from collection")
	}
}

func TestMemoryStore_OpenPack_Premium(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	err = s.AwardDeckCoins(ctx, deck.ID, 200)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	cards, err := s.OpenPack(ctx, deck.ID, "premium")
	if err != nil {
		t.Fatalf("OpenPack: %v", err)
	}
	if len(cards) != 5 {
		t.Errorf("expected 5 cards, got %d", len(cards))
	}

	coins, err := s.GetDeckCoins(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 50 { // 200 - 150
		t.Errorf("expected 50 coins remaining, got %d", coins)
	}

	// All cards should be from the premium pool
	validKeys := map[string]bool{"farmer": true, "knight": true, "red_ally": true, "salvager": true}
	for _, key := range cards {
		if !validKeys[key] {
			t.Errorf("got unexpected card key: %s", key)
		}
	}
}

func TestMemoryStore_OpenPack_Modifier(t *testing.T) {
	s := NewMemoryStore()

	deck, err := s.CreateDeck(ctx, "p1", "Test Deck")
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	err = s.AwardDeckCoins(ctx, deck.ID, 200)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	cards, err := s.OpenPack(ctx, deck.ID, "modifier")
	if err != nil {
		t.Fatalf("OpenPack: %v", err)
	}
	if len(cards) != 3 {
		t.Errorf("expected 3 cards, got %d", len(cards))
	}

	coins, err := s.GetDeckCoins(ctx, deck.ID)
	if err != nil {
		t.Fatalf("GetDeckCoins: %v", err)
	}
	if coins != 100 { // 200 - 100
		t.Errorf("expected 100 coins remaining, got %d", coins)
	}

	// All cards should be from the modifier pool
	validKeys := map[string]bool{"mod_plus1": true, "mod_delete": true, "mod_copy": true, "mod_reroll": true}
	for _, key := range cards {
		if !validKeys[key] {
			t.Errorf("got unexpected card key: %s", key)
		}
	}
}