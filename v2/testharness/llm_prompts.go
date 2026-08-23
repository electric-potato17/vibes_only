// Package testharness provides LLM prompt templates for AI players.
package testharness

import (
	"fmt"
	"strings"
)

// PromptTemplates holds all prompt templates.
type PromptTemplates struct {
	Gameplay string
	Shop     string
}

// NewPromptTemplates creates templates with default prompts.
func NewPromptTemplates() *PromptTemplates {
	return &PromptTemplates{
		Gameplay: defaultGameplayPrompt(),
		Shop:     defaultShopPrompt(),
	}
}

// GameplayPromptData holds data for the gameplay prompt.
type GameplayPromptData struct {
	PlayerIndex    int
	Turn           int
	Phase          string
	MyScore        int
	OppScore       int
	Hand           []CardView
	Board          []CardView
	OpponentBoard  []CardView
	DeckRemaining  int
	PlaysUsed      int
	MaxPlays       int
	DeckComposition map[string]int
	WinLossRecord  string
	StrategyNotes  string
}

// FormatGameplayPrompt fills the gameplay prompt template with data.
func (t *PromptTemplates) FormatGameplayPrompt(data GameplayPromptData) string {
	handStr := formatCards(data.Hand)
	boardStr := formatCards(data.Board)
	oppBoardStr := formatCards(data.OpponentBoard)
	deckCompStr := formatDeckComp(data.DeckComposition)

	result := t.Gameplay
	result = strings.ReplaceAll(result, "{playerIndex}", fmt.Sprintf("%d", data.PlayerIndex))
	result = strings.ReplaceAll(result, "{turn}", fmt.Sprintf("%d", data.Turn))
	result = strings.ReplaceAll(result, "{phase}", data.Phase)
	result = strings.ReplaceAll(result, "{myScore}", fmt.Sprintf("%d", data.MyScore))
	result = strings.ReplaceAll(result, "{oppScore}", fmt.Sprintf("%d", data.OppScore))
	result = strings.ReplaceAll(result, "{hand}", handStr)
	result = strings.ReplaceAll(result, "{board}", boardStr)
	result = strings.ReplaceAll(result, "{opponentBoard}", oppBoardStr)
	result = strings.ReplaceAll(result, "{deckRemaining}", fmt.Sprintf("%d", data.DeckRemaining))
	result = strings.ReplaceAll(result, "{playsUsed}", fmt.Sprintf("%d", data.PlaysUsed))
	result = strings.ReplaceAll(result, "{maxPlays}", fmt.Sprintf("%d", data.MaxPlays))
	result = strings.ReplaceAll(result, "{deckComposition}", deckCompStr)
	result = strings.ReplaceAll(result, "{winLossRecord}", data.WinLossRecord)
	result = strings.ReplaceAll(result, "{strategyNotes}", data.StrategyNotes)
	return result
}

// ShopPromptData holds data for the shop prompt.
type ShopPromptData struct {
	GameNum        int
	Won            bool
	Coins          int
	Collection     map[string]int
	Deck           map[string]int
	PackCatalog    []PackInfo
}

// PackInfo describes a shop pack.
type PackInfo struct {
	Type  string
	Cost  int
	Count int
	Pool  []string
}

// FormatShopPrompt fills the shop prompt template with data.
func (t *PromptTemplates) FormatShopPrompt(data ShopPromptData) string {
	result := strings.ReplaceAll(t.Shop, "{gameNum}", fmt.Sprintf("%d", data.GameNum))
	result = strings.ReplaceAll(result, "{wonLost}", map[bool]string{true: "won", false: "lost"}[data.Won])
	result = strings.ReplaceAll(result, "{coins}", fmt.Sprintf("%d", data.Coins))
	result = strings.ReplaceAll(result, "{collection}", formatMap(data.Collection))
	result = strings.ReplaceAll(result, "{deck}", formatMap(data.Deck))
	result = strings.ReplaceAll(result, "{packCatalog}", formatPackCatalog(data.PackCatalog))
	return result
}

func formatCards(cards []CardView) string {
	if len(cards) == 0 {
		return "empty"
	}
	var parts []string
	for _, c := range cards {
		parts = append(parts, fmt.Sprintf("%s(dur=%d,score=%d)", c.Key, c.Duration, c.TmpScore))
	}
	return strings.Join(parts, ", ")
}

func formatMap(m map[string]int) string {
	if len(m) == 0 {
		return "{}"
	}
	var parts []string
	for k, v := range m {
		parts = append(parts, fmt.Sprintf("%s:%d", k, v))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func formatDeckComp(m map[string]int) string {
	return formatMap(m)
}

func formatPackCatalog(packs []PackInfo) string {
	if len(packs) == 0 {
		return "none"
	}
	var parts []string
	for _, p := range packs {
		parts = append(parts, fmt.Sprintf("%s: %d coins, %d cards, pool: [%s]", p.Type, p.Cost, p.Count, strings.Join(p.Pool, ", ")))
	}
	return strings.Join(parts, "; ")
}

func defaultGameplayPrompt() string {
	return `You are playing a card game. It is YOUR TURN.

Your hand: [{hand}]
Your score: {myScore}
Cards left in deck: {deckRemaining}

CARD VALUES:
- farmer = 2 points
- knight = 3 points

INSTRUCTION: You MUST play at least 1 card. Choose up to 5 cards from your hand by their index (0, 1, 2, etc.). They will be played left-to-right, score points, then go to discard. Your turn ends automatically after playing.

OUTPUT FORMAT (JSON only):
{"action": "play_hand", "payload": {"hand_indices": [0, 2]}}

EXAMPLE: If your hand is [farmer, knight, farmer] and you want to play the first farmer and the knight, output:
{"action": "play_hand", "payload": {"hand_indices": [0, 1]}}`
}

func defaultShopPrompt() string {
	return `SHOP PHASE - Game {gameNum} complete. You {wonLost}.

CURRENT RESOURCES:
- Coins: {coins}
- Collection: {collection}
- Deck: {deck}

PACK CATALOG:
{packCatalog}

VALID ACTIONS:
1. open_pack: { "type": "open_pack", "payload": { "pack_type": "basic|premium|modifier" } }
2. sell_card: { "type": "sell_card", "payload": { "card_key": "farmer" } }
3. save_deck: { "type": "save_deck", "payload": { "cards": { "farmer": 10, "knight": 5 } } }
4. done: { "type": "done", "payload": {} }

RESPOND WITH JSON ONLY:
{
  "action": "open_pack|sell_card|save_deck|done",
  "payload": { ... },
  "reasoning": "brief explanation"
}`
}