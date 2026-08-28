// Package store defines the persistence layer for the card game.
// The Store interface is the contract — swap implementations
// (Postgres for production, memory for tests) without touching engine or API.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/phil/cardgame/v2/game"
)

// Store is the persistence interface for the card game.
// The EVENT LOG is the source of truth. Game state is derived by replaying it.
type Store interface {
	// ─── Lifecycle ────────────────────────────────────────────────────────
	Close() error

	// ─── Players ──────────────────────────────────────────────────────────
	GetOrCreatePlayer(ctx context.Context, username, password string) (*Player, error)

	// ─── Decks ────────────────────────────────────────────────────────────
	// Each deck is a roguelite run with its own currency, collection, and game history.

	// CreateDeck creates a new deck for a player.
	CreateDeck(ctx context.Context, playerID, name string) (*DeckMeta, error)

	// GetDeck returns a deck by ID.
	GetDeck(ctx context.Context, deckID string) (*DeckMeta, error)

	// GetDecksForPlayer returns all decks owned by a player.
	GetDecksForPlayer(ctx context.Context, playerID string) ([]*DeckMeta, error)

	// SaveDeckCards replaces the deck's card list (the cards that go into games).
	SaveDeckCards(ctx context.Context, deckID string, cards Deck) error

	// ─── Games ────────────────────────────────────────────────────────────
	// CreateGameWithDeck creates a new game with the given deck IDs and initial deck.
	// The deckKeys is the combined deck from both decks' card lists.
	// Returns the game ID.
	CreateGameWithDeck(ctx context.Context, deckIDs [2]string, deckKeys []string) (string, error)

	// GetGame returns the game metadata.
	GetGame(ctx context.Context, gameID string) (*GameMeta, error)

	// SetStatus updates the game status. If status is "finished", sets finished_at to now().
	SetStatus(ctx context.Context, gameID, status string) error

	// ─── Event Log ────────────────────────────────────────────────────────
	// AppendEvent appends an event to the game log. The seq is auto-assigned.
	AppendEvent(ctx context.Context, gameID string, e game.Event) error

	// GetEvents returns all events for a game, ordered by seq.
	GetEvents(ctx context.Context, gameID string) ([]game.Event, error)

	// GetEventsFrom returns events with seq >= since, ordered by seq.
	GetEventsFrom(ctx context.Context, gameID string, since int) ([]game.Event, error)

	// ApplyAction performs an atomic read-validate-append for a game event.
	// It replays the event log to get current state, validates the event,
	// and if valid, appends it to the log.
	// Returns the new state and animation events produced by the new event.
	// This replaces the lock-validate-append pattern in API handlers.
	ApplyAction(
		ctx context.Context,
		gameID string,
		ev game.Event,
	) (*game.GameState, []game.Event, error)

	// ─── Deck Currency ────────────────────────────────────────────────────
	// GetDeckCoins returns the deck's coin balance.
	GetDeckCoins(ctx context.Context, deckID string) (int, error)

	// AwardDeckCoins adds the given amount to the deck's coin balance.
	// Use negative amounts to deduct coins.
	AwardDeckCoins(ctx context.Context, deckID string, amount int) error

	// ─── Deck Collection (owned cards for this deck) ──────────────────────
	// GetDeckCollection returns the deck's card collection as card_key -> count.
	GetDeckCollection(ctx context.Context, deckID string) (map[string]int, error)

	// SaveDeckCollection replaces the deck's card collection.
	SaveDeckCollection(ctx context.Context, deckID string, cards map[string]int) error

	// ─── Deck Matchmaking ────────────────────────────────────────────────────────
	// GetDeckElo returns the deck's matchmaking ELO.
	GetDeckElo(ctx context.Context, deckID string) (int, error)

	// UpdateDeckElo updates the deck's matchmaking ELO.
	UpdateDeckElo(ctx context.Context, deckID string, delta int) error

	// ─── Shop ──────────────────────────────────────────────────────────────
	// GetPackCatalog returns available pack types and their costs.
	GetPackCatalog(ctx context.Context) ([]PackInfo, error)

	// OpenPack opens a booster pack for the deck.
	// Deducts the pack cost from deck's coins and adds the cards to its collection.
	// Returns the list of card keys obtained.
	OpenPack(ctx context.Context, deckID, packType string) ([]string, error)

	// GetShop returns the buyable card shop inventory for a deck.
	GetShop(ctx context.Context, deckID string) ([]ShopItem, error)

	// BuyShopCard purchases one unit of cardKey from the shop inventory.
	// Validates stock (derived from the collection) and coin balance,
	// deducts coins, adds the card to the collection. Returns new coins.
	BuyShopCard(ctx context.Context, deckID, cardKey string) (int, error)

	// SellCard sells one copy of a card from the deck's collection.
	// Returns the coins earned.
	SellCard(ctx context.Context, deckID, cardKey string) (int, error)

	// ─── Street Merchant ──────────────────────────────────────────────────
	// GetMerchantVisit generates a new merchant visit for the deck.
	GetMerchantVisit(ctx context.Context, deckID string) (*MerchantVisit, error)

	// ExecuteMerchantService runs a service from the current merchant visit.
	// Returns the updated visit and the service result.
	ExecuteMerchantService(ctx context.Context, deckID string, serviceIndex int) (*MerchantVisit, *ServiceResult, error)

	// GetContacts returns purchased contacts for the deck.
	GetContacts(ctx context.Context, deckID string) ([]string, error)

	// BuyContact purchases a permanent contact for the deck.
	BuyContact(ctx context.Context, deckID string, contactID string) error
}

// ─── Data Types ────────────────────────────────────────────────────────────
type Player struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash,omitempty"`
}

// DeckMeta represents a roguelite run — owns currency, collection, and game history.
type DeckMeta struct {
	ID              string         `json:"id"`
	PlayerID        string         `json:"player_id"`
	Name            string         `json:"name"`
	Cards           Deck           `json:"cards"`              // the deck list for games
	Coins           int            `json:"coins"`              // this deck's currency
	Collection      map[string]int `json:"collection"`         // owned cards for this deck
	MatchmakingElo  int            `json:"matchmaking_elo"`    // for matchmaking
	MatchesPlayed   int            `json:"matches_played"`     // number of games played with this deck
	MerchantVisits  int            `json:"merchant_visits"`    // number of merchant visits for deterministic seed
	Contacts        []string       `json:"contacts"`           // purchased merchant contacts
	CurrentMerchant *MerchantVisit `json:"-"`                  // active merchant visit (not persisted)
	CreatedAt       string         `json:"created_at"`
	UpdatedAt       string         `json:"updated_at"`
}

// Deck is a map of card_key -> count (the cards that go into a game).
type Deck map[string]int

type GameMeta struct {
	ID        string   `json:"id"`
	DeckIDs   [2]string `json:"deck_ids"`
	PlayerIDs [2]string `json:"player_ids"`  // derived for convenience
	DeckKeys  []string `json:"deck_keys,omitempty"` // initial deck for replay
	Status    string   `json:"status"`
}

// PackInfo describes a booster pack available in the shop.
type PackInfo struct {
	Type        string   `json:"type"`         // e.g., "basic", "premium"
	Name        string   `json:"name"`         // display name
	Cost        int      `json:"cost"`         // coin cost
	CardCount   int      `json:"card_count"`   // number of cards in pack
	Pool        []string `json:"pool"`         // possible card keys
	Description string   `json:"description"`  // flavor text
}

// ShopItem describes a card available in the buyable card shop.
type ShopItem struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Cost        int    `json:"cost"`
	Stock       int    `json:"stock"`
	MaxStock    int    `json:"max_stock"`
	Description string `json:"description"`
}

// ErrWrongPassword is returned when password verification fails.
var ErrWrongPassword = errors.New("wrong password")

// ─── Street Merchant System ────────────────────────────────────────────────────

type MerchantType string

const (
	MerchantPeddler   MerchantType = "peddler"
	MerchantScavenger MerchantType = "scavenger"
	MerchantBlesser   MerchantType = "blesser"
	MerchantFence     MerchantType = "fence"
	MerchantCurio     MerchantType = "curio"
	MerchantGambler   MerchantType = "gambler"
)

type MerchantServiceType string

const (
	ServiceBuyCard        MerchantServiceType = "buy_card"
	ServiceSellFromDeck   MerchantServiceType = "sell_from_deck"
	ServiceBlessCard      MerchantServiceType = "bless_card"
	ServiceBuyRare        MerchantServiceType = "buy_rare"
	ServiceBuyModifier    MerchantServiceType = "buy_modifier"
	ServiceBuyMystery     MerchantServiceType = "buy_mystery"
	ServiceBuyPack        MerchantServiceType = "buy_pack"
)

type MerchantVisit struct {
	DeckID    string            `json:"deck_id"`
	Type      MerchantType      `json:"type"`
	Name      string            `json:"name"`
	Dialogue  string            `json:"dialogue"`
	Services  []MerchantService `json:"services"`
	Seed      uint64            `json:"seed"`
}

type MerchantService struct {
	Type        MerchantServiceType `json:"type"`
	Cost        int                 `json:"cost"`
	Description string              `json:"description"`
	BlessPool   []string            `json:"bless_pool,omitempty"` // for bless_card
	PackType    string              `json:"pack_type,omitempty"`  // for buy_pack
}

type ServiceResult struct {
	Success      bool     `json:"success"`
	Message      string   `json:"message"`
	CoinsChange  int      `json:"coins_change"`
	CardsGained  []string `json:"cards_gained,omitempty"`
	CardSold     string   `json:"card_sold,omitempty"`
	CardBlessed  string   `json:"card_blessed,omitempty"`
	ModifierUsed string   `json:"modifier_used,omitempty"`
}

type MerchantContact struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Cost        int      `json:"cost"`
	Description string   `json:"description"`
	Requires    []string `json:"requires,omitempty"`
	Effect      string   `json:"effect"` // "merchant_weight", "discount", "blessing_control", etc.
}

var merchantNames = map[MerchantType][]string{
	MerchantPeddler:   {"Old Pete", "Wandering Will", "Merchant Mae", "Trader Tom"},
	MerchantScavenger: {"Three-Finger Jack", "Rag-Picker Roy", "Scrap Sally", "Junker Jim"},
	MerchantBlesser:   {"Sister Mercy", "Old Seer", "Blessed Bart", "Mystic Moira"},
	MerchantFence:     {"Shady Sam", "Quick-Fingers Quinn", "Back-Alley Ben", "Silent Sal"},
	MerchantCurio:     {"Professor Peculiar", "Curious Carla", "Oddity Ollie", "Whimsy Wes"},
	MerchantGambler:   {"Lucky Lou", "Dicey Dan", "Riverboat Rita", "High-Stakes Hank"},
}

var merchantDialogues = map[MerchantType][]string{
	MerchantPeddler:   {"Cards for coin, friend!", "Fresh stock, just arrived!", "You won't find better prices this side of the river."},
	MerchantScavenger: {"Trash? I'll take it off your hands... for a fee.", "One man's junk, another's treasure — I'm the other.", "Got dead weight in your deck? I'll lighten the load."},
	MerchantBlesser:   {"A touch of fortune for the faithful.", "The cards whisper... I listen.", "Blessings come to those who pay the tithe."},
	MerchantFence:     {"Hot goods, no questions asked.", "Fell off a wagon, if you catch my drift.", "Rare finds for discerning buyers."},
	MerchantCurio:     {"Oddities and curiosities, step right up!", "The strange, the rare, the inexplicable — all here.", "You look like someone who appreciates the... unusual."},
	MerchantGambler:   {"Feeling lucky, friend?", "Fortune favors the bold... and the wealthy.", "Roll the dice, take a chance!"},
}

var contactCatalog = []MerchantContact{
	{
		ID:          "contact_fence",
		Name:        "Fence Connection",
		Cost:        200,
		Description: "The Fence visits twice as often.",
		Effect:      "merchant_weight:fence:2.0",
	},
	{
		ID:          "contact_blesser",
		Name:        "Blesser Connection",
		Cost:        200,
		Description: "The Blesser visits twice as often.",
		Effect:      "merchant_weight:blesser:2.0",
	},
	{
		ID:          "contact_scavenger",
		Name:        "Scavenger Connection",
		Cost:        150,
		Description: "The Scavenger visits twice as often.",
		Effect:      "merchant_weight:scavenger:2.0",
	},
	{
		ID:          "discount_all",
		Name:        "Merchant's Guild",
		Cost:        300,
		Description: "All merchant prices reduced by 20%.",
		Effect:      "discount:0.8",
	},
	{
		ID:          "extra_service",
		Name:        "Extended Wares",
		Cost:        250,
		Description: "Merchants offer one additional service.",
		Effect:      "extra_service:1",
	},
	{
		ID:          "blessing_control",
		Name:        "Guided Blessing",
		Cost:        300,
		Description: "Blesser lets you choose which card to bless.",
		Effect:      "blessing_control:true",
	},
}

// packCatalog defines the available booster packs (shared across implementations).
var packCatalog = []PackInfo{
	{
		Type:        "basic",
		Name:        "Basic Pack",
		Cost:        50,
		CardCount:   5,
		Pool:        []string{"farmer", "knight"},
		Description: "5 common cards",
	},
	{
		Type:        "premium",
		Name:        "Premium Pack",
		Cost:        150,
		CardCount:   5,
		Pool:        []string{"farmer", "knight", "red_ally", "salvager"},
		Description: "5 cards with chance of uncommon",
	},
	{
		Type:        "modifier",
		Name:        "Modifier Booster",
		Cost:        100,
		CardCount:   3,
		Pool:        []string{"mod_plus1", "mod_delete", "mod_copy", "mod_reroll"},
		Description: "3 modifier cards to enhance your deck",
	},
}

// cardSellValue returns the base sell value for a card key.
func cardSellValue(key string) int {
	switch key {
	case "farmer":
		return 1 // 25% of 5
	case "knight":
		return 2 // 25% of 8
	case "red_ally":
		return 3
	case "salvager":
		return 3
	case "mod_plus1":
		return 5
	case "mod_delete":
		return 5
	case "mod_copy":
		return 8
	case "mod_reroll":
		return 8
	default:
		return 1
	}
}

// fastHash returns a fast non-cryptographic hash for test/in-memory use.
// NOT suitable for production password storage — use bcrypt (hashPassword) instead.
func fastHash(pw string) string {
	h := uint64(1469598103934665603) // FNV offset basis
	for _, c := range pw {
		h ^= uint64(c)
		h *= 1099511628211 // FNV prime
	}
	return fmt.Sprintf("%x", h)
}

func fastCheck(hash, pw string) bool {
	return fastHash(pw) == hash
}

// rollMerchantType rolls a merchant type based on weights using the provided RNG.
func rollMerchantType(weights map[MerchantType]float64, rng *game.XorShift64) MerchantType {
	var total float64
	for _, w := range weights {
		total += w
	}
	r := float64(rng.Next()) / float64(^uint64(0)) * total
	var cum float64
	for t, w := range weights {
		cum += w
		if r <= cum {
			return t
		}
	}
	return MerchantPeddler
}

// generateServices generates services for a merchant type based on contacts and RNG.
func generateServices(mType MerchantType, contacts []string, rng *game.XorShift64) []MerchantService {
	var services []MerchantService

	switch mType {
	case MerchantPeddler:
		count := 2 + rng.IntN(2)
		for i := 0; i < count; i++ {
			cost := 10 + rng.IntN(40)
			services = append(services, MerchantService{
				Type:        ServiceBuyCard,
				Cost:        cost,
				Description: "Random unit card",
			})
		}
		if rng.IntN(3) == 0 {
			packTypes := []string{"basic", "premium"}
			packType := packTypes[rng.IntN(len(packTypes))]
			packCost := 50
			if packType == "premium" {
				packCost = 150
			}
			services = append(services, MerchantService{
				Type:        ServiceBuyPack,
				Cost:        packCost,
				Description: packType + " booster pack",
				PackType:    packType,
			})
		}

	case MerchantScavenger:
		cost := 5 + rng.IntN(15)
		services = append(services, MerchantService{
			Type:        ServiceSellFromDeck,
			Cost:        cost,
			Description: "Draw 3 from deck, sell 1",
		})

	case MerchantBlesser:
		cost := 30 + rng.IntN(50)
		blessPool := []string{"mod_plus1", "mod_copy", "mod_reroll"}
		services = append(services, MerchantService{
			Type:        ServiceBlessCard,
			Cost:        cost,
			Description: "Bless a random owned card",
			BlessPool:   blessPool,
		})

	case MerchantFence:
		cost := 80 + rng.IntN(70)
		services = append(services, MerchantService{
			Type:        ServiceBuyRare,
			Cost:        cost,
			Description: "Guaranteed rare unit",
		})
		if rng.IntN(2) == 0 {
			cost2 := 15 + rng.IntN(35)
			services = append(services, MerchantService{
				Type:        ServiceBuyCard,
				Cost:        cost2,
				Description: "Random unit",
			})
		}
		if rng.IntN(3) == 0 {
			services = append(services, MerchantService{
				Type:        ServiceBuyPack,
				Cost:        100,
				Description: "Modifier booster pack",
				PackType:    "modifier",
			})
		}

	case MerchantCurio:
		cost := 15 + rng.IntN(25)
		services = append(services, MerchantService{
			Type:        ServiceBuyModifier,
			Cost:        cost,
			Description: "Random modifier",
		})
		if rng.IntN(2) == 0 {
			cost2 := 20
			services = append(services, MerchantService{
				Type:        ServiceBuyMystery,
				Cost:        cost2,
				Description: "Mystery card (any pool)",
			})
		}
		if rng.IntN(2) == 0 {
			services = append(services, MerchantService{
				Type:        ServiceBuyPack,
				Cost:        150,
				Description: "Premium booster pack",
				PackType:    "premium",
			})
		}

	case MerchantGambler:
		count := 1 + rng.IntN(2)
		for i := 0; i < count; i++ {
			cost := 15 + rng.IntN(20)
			services = append(services, MerchantService{
				Type:        ServiceBuyMystery,
				Cost:        cost,
				Description: "Mystery card (any pool)",
			})
		}
		if rng.IntN(3) == 0 {
			services = append(services, MerchantService{
				Type:        ServiceBuyPack,
				Cost:        50,
				Description: "Basic booster pack",
				PackType:    "basic",
			})
		}
	}

	return services
}

