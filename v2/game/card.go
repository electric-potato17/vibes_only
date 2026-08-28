package game

import (
	"encoding/json"
	"fmt"
	"os"
)

// CardTemplate is the static definition of a card type.
// Loaded once from card_data.json. Never modified at runtime.
type CardTemplate struct {
	Key         string `json:"-"`
	Name        string `json:"name"`
	Score       int    `json:"score"`
	Duration    int    `json:"duration"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

// CardInstance is a specific card in play.
// References a template and carries mutable runtime state.
type CardInstance struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Duration int    `json:"duration"`
	TmpScore int    `json:"tmp_score"`
	Color    string `json:"color"`
}

// Score returns the card's base score value.
func (ci CardInstance) Score() int {
	t := registry[ci.Key]
	if t == nil {
		return ci.TmpScore // reuse field for temp score
	}
	return t.Score + ci.TmpScore
}

// Name returns the display name.
func (ci CardInstance) Name() string {
	t := registry[ci.Key]
	if t == nil {
		return ci.Key
	}
	return t.Name
}

// CardRef is a lightweight reference to a card on the board or in hand.
type CardRef struct {
	Player int
	Index  int
	InHand bool // true if referencing hand, false for board
}

// registry holds all loaded card templates.
// Loaded once at startup. Never modified after that.
var registry = make(map[string]*CardTemplate)
var registryLoaded bool

// LoadCards loads card templates from a JSON file.
// Panics if called more than once — cards are immutable after loading.
func LoadCards(path string) error {
	if registryLoaded {
		panic("LoadCards called twice — cards are immutable after loading")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read card data: %w", err)
	}

	var raw map[string]struct {
		Name        string `json:"name"`
		Score       int    `json:"score"`
		Duration    int    `json:"duration"`
		Color       string `json:"color"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parse card data: %w", err)
	}

	for key, tmpl := range raw {
		registry[key] = &CardTemplate{
			Key:         key,
			Name:        tmpl.Name,
			Score:       tmpl.Score,
			Duration:    tmpl.Duration,
			Color:       tmpl.Color,
			Description: tmpl.Description,
		}
	}

	registryLoaded = true
	return nil
}

// GetTemplate returns the template for a card key.
func GetTemplate(key string) *CardTemplate {
	return registry[key]
}

// MustLoadCards is LoadCards but panics on error. For tests.
func MustLoadCards(path string) {
	if err := LoadCards(path); err != nil {
		panic(err)
	}
}

// AllTemplates returns a copy of all loaded card templates.
func AllTemplates() map[string]*CardTemplate {
	out := make(map[string]*CardTemplate, len(registry))
	for k, v := range registry {
		out[k] = v
	}
	return out
}

// ─── Card Action Registrations ───────────────────────────────────────
// Each card's behavior lives next to its template definition.

func init() {
	RegisterAction("farmer", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "farmer" {
			return nil
		}
		score := card.Score()
		if score == 0 {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": score},
		}
	})

	// red_ally: when ANY card is played, gain 1 score. Chain-trigger test —
	// the ActionAddScore emits EventScoreGained, which other red_ally copies
	// can listen to, demonstrating multi-step chain responses.
	RegisterAction("red_ally", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 1},
		}
	})

	// red_ally_score: when ANY score is gained (including from another
	// red_ally's chain), gain 1 more. Demonstrates chain depth > 1.
	RegisterAction("red_ally_score", EventScoreGained, func(ev Event, gs *GameState, self CardRef) *Action {
		amount := PayloadInt(ev.Payload, "amount", 0)
		if amount <= 0 {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 1},
		}
	})

	// salvager: when any card is discarded, draw one. Validates EventBeforeDiscard
	// fires and that the draw itself chains (other cards can listen to EventDrawGained).
	RegisterAction("salvager", EventBeforeDiscard, func(ev Event, gs *GameState, self CardRef) *Action {
		return &Action{
			Type:    ActionDrawCard,
			Player:  self.Player,
			Payload: map[string]any{"amount": 1},
		}
	})

	// Witness cards — pure validation listeners. They prove that each event
	// type fires end-to-end. They emit no action; the engine still processes
	// them (returns nil from GetAction) but produces no chain effects.

	// end_turn_witness: triggered on EventTurnEnd, no action.
	RegisterAction("end_turn_witness", EventTurnEnd, func(ev Event, gs *GameState, self CardRef) *Action {
		return nil
	})

	// discard_witness: triggered on EventBeforeDiscard, no action.
	RegisterAction("discard_witness", EventBeforeDiscard, func(ev Event, gs *GameState, self CardRef) *Action {
		return nil
	})

	// draw_witness: triggered on EventCardDrawn, no action.
	RegisterAction("draw_witness", EventCardDrawn, func(ev Event, gs *GameState, self CardRef) *Action {
		return nil
	})

	// ─── Test Cards ───────────────────────────────────────────────────────────
	// These cards exercise specific mechanics for testing.

	// test_chain_starter: when played, gains 2 score (triggering chain).
	RegisterAction("test_chain_starter", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 2},
		}
	})

	// test_chain_reactor: when any score is gained, deal 1 damage to opponent.
	RegisterAction("test_chain_reactor", EventScoreGained, func(ev Event, gs *GameState, self CardRef) *Action {
		amount := PayloadInt(ev.Payload, "amount", 0)
		if amount <= 0 {
			return nil
		}
		// Damage opponent by adding score to self (simulating damage)
		return &Action{
			Type:    ActionAddScore,
			Player:  1 - self.Player, // opponent
			Payload: map[string]any{"amount": 1},
		}
	})

	// test_draw_on_discard: when any card is discarded, draw 2 cards.
	RegisterAction("test_draw_on_discard", EventBeforeDiscard, func(ev Event, gs *GameState, self CardRef) *Action {
		return &Action{
			Type:    ActionDrawCard,
			Player:  self.Player,
			Payload: map[string]any{"amount": 2},
		}
	})

	// test_board_scorer: at turn end, gains score equal to cards on your board.
	RegisterAction("test_board_scorer", EventTurnEnd, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "test_board_scorer" {
			return nil
		}
		boardCount := len(gs.Player[self.Player].Board)
		if boardCount == 0 {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": boardCount},
		}
	})

	// test_hand_scorer: at turn end, gains score equal to cards in your hand.
	RegisterAction("test_hand_scorer", EventTurnEnd, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "test_hand_scorer" {
			return nil
		}
		handCount := len(gs.Player[self.Player].Hand)
		if handCount == 0 {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": handCount},
		}
	})

	// test_explosive: when played, discards a random card from hand.
	RegisterAction("test_explosive", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		// Check if this is the explosive being played
		card := gs.getCard(self)
		if card == nil || card.Key != "test_explosive" {
			return nil
		}
		// Note: we can't directly discard from here, but the card play itself
		// removes the card from hand. For a "discard another" effect,
		// we'd need a new action type. For now, this just scores.
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 3},
		}
	})

	// test_sacrifice: when played, destroy a friendly card on board to gain 3 score.
	RegisterAction("test_sacrifice", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		// Check if this is the sacrifice being played
		card := gs.getCard(self)
		if card == nil || card.Key != "test_sacrifice" {
			return nil
		}
		// Note: destroying another card on board requires a new action type.
		// For now, this just scores.
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 3},
		}
	})

	// ─── V0-Inspired Cards ────────────────────────────────────────────────

	// gardener: at turn end, gain 1 score for each farmer on your board.
	// Inspired by v0's "turn_right_green" effect (board-state conditional).
	RegisterAction("gardener", EventTurnEnd, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "gardener" {
			return nil
		}
		// Count farmers on board
		farmerCount := 0
		for _, c := range gs.Player[self.Player].Board {
			if c.Key == "farmer" {
				farmerCount++
			}
		}
		if farmerCount == 0 {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": farmerCount},
		}
	})

	// veteran: when played, gain 1 score for each knight in your discard pile.
	// Inspired by v0's "all_green_plus_one" effect (global buff).
	RegisterAction("veteran", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "veteran" {
			return nil
		}
		// Count knights in discard pile
		knightCount := 0
		for _, key := range gs.Discard {
			if key == "knight" {
				knightCount++
			}
		}
		if knightCount == 0 {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": knightCount},
		}
	})

	// coach: when played, draw 1 card.
	// Inspired by v0's "buff_left_green" effect (buff next card).
	RegisterAction("coach", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "coach" {
			return nil
		}
		return &Action{
			Type:    ActionDrawCard,
			Player:  self.Player,
			Payload: map[string]any{"amount": 1},
		}
	})

	// farmer_lord: at turn end, if 3+ farmers on board, gain +3 score.
	// From NEW_CARDS.md — tests conditional board counting.
	RegisterAction("farmer_lord", EventTurnEnd, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "farmer_lord" {
			return nil
		}
		// Count farmers on board
		farmerCount := 0
		for _, c := range gs.Player[self.Player].Board {
			if c.Key == "farmer" {
				farmerCount++
			}
		}
		if farmerCount < 3 {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 3},
		}
	})

	// modifier_magnet: when a modifier is applied to any card, gain +2 score.
	// From NEW_CARDS.md — tests modifier chain trigger.
	RegisterAction("modifier_magnet", EventModifierApplied, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "modifier_magnet" {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 2},
		}
	})

	// area_scorer: when played, gain score equal to cards on your board.
	// Counts the pre-existing board only — the played card itself sits on
	// the board transiently while its own trigger resolves, so it is
	// excluded here rather than by ActionAddScoreBoard's raw count.
	RegisterAction("area_scorer", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "area_scorer" {
			return nil
		}
		count := len(gs.Player[self.Player].Board) - 1
		if count <= 0 {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": count},
		}
	})

	// right_trigger: when played, next card in same hand play gains +3 score.
	// Tests positional play_index effect using CurrentHandPlay.
	RegisterAction("right_trigger", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "right_trigger" {
			return nil
		}
		playIdx := PayloadInt(ev.Payload, "play_index", -1)
		handPlayLen := PayloadInt(ev.Payload, "hand_play_len", 0)
		if playIdx < 0 {
			return nil
		}
		// If not the last card played, boost the next card
		if playIdx < handPlayLen-1 && playIdx+1 < len(gs.CurrentHandPlay) {
			nextCard := &gs.CurrentHandPlay[playIdx+1]
			nextCard.TmpScore += 3
		}
		return nil // no action, just side-effect on next card
	})

	// early_bird: at turn start, gain 1 score.
	// Tests EventTurnStart hook.
	RegisterAction("early_bird", EventTurnStart, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "early_bird" {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 1},
		}
	})

	// hoarder: at turn start, draw 1 then discard 1.
	// Tests EventTurnStart + ActionDrawCard + discard flow.
	RegisterAction("hoarder", EventTurnStart, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "hoarder" {
			return nil
		}
		// Draw 1, then we'll need to discard 1 - for now just draw
		// The discard could be a separate action or player choice
		return &Action{
			Type:    ActionDrawCard,
			Player:  self.Player,
			Payload: map[string]any{"amount": 1},
	}
})

	// ─── Prevention / Disruption Cards ──────────────────────────────────────
	// These use opponent_card_played event + ghost system for duration

	// color_ward: when played, becomes a ghost for 3 turns.
	// Ghost triggers on opponent_card_played of chosen color, negates it.
	RegisterAction("color_ward", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "color_ward" {
			return nil
		}
		return nil // ghost handles the effect
	})

	// color_ward ghost: handles opponent_card_played (and others)
	RegisterAction("color_ward", EventOpponentCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		color := PayloadString(ev.Payload, "color")
		if color != "red" {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 2},
		}
	})

	// max_plays_ward: limits opponent to 1 card play per turn for 3 turns
	RegisterAction("max_plays_ward", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "max_plays_ward" {
			return nil
		}
		return nil
	})

	// max_plays_ward ghost: on opponent_card_played, if they played 2nd+ card, punish
	RegisterAction("max_plays_ward", EventOpponentCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		playIdx := PayloadInt(ev.Payload, "play_index", -1)
		if playIdx > 0 {
			return &Action{
				Type:    ActionAddScore,
				Player:  self.Player,
				Payload: map[string]any{"amount": 3},
			}
		}
		return nil
	})

	// silence_ward: disables opponent's hand effects for 2 turns
	RegisterAction("silence_ward", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "silence_ward" {
			return nil
		}
		return nil
	})

	// silence_ward ghost: on opponent_card_played, negate their on-play score effects
	RegisterAction("silence_ward", EventOpponentCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 2},
		}
	})

	// draw_denial: on opponent turn start, they draw less for 2 turns
	RegisterAction("draw_denial", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "draw_denial" {
			return nil
		}
		return nil
	})

	// draw_denial ghost: triggers on opponent's turn_start
	RegisterAction("draw_denial", EventTurnStart, func(ev Event, gs *GameState, self CardRef) *Action {
		if ev.Player != self.Player {
			return &Action{
				Type:    ActionAddScore,
				Player:  self.Player,
				Payload: map[string]any{"amount": 1},
			}
		}
		return nil
	})

	// ─── Multi-Turn Ritual Cards ────────────────────────────────────────────
	// Track play patterns across turns using turn_start

	// ritual_tracker: tracks color sequences across turns
	RegisterAction("ritual_tracker", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "ritual_tracker" {
			return nil
		}
		return nil
	})

	// ritual_tracker ghost: on turn_end, check if sequence completed
	RegisterAction("ritual_tracker", EventTurnEnd, func(ev Event, gs *GameState, self CardRef) *Action {
		boardCount := len(gs.Player[self.Player].Board)
		if boardCount >= 3 {
			return &Action{
				Type:    ActionAddScore,
				Player:  self.Player,
				Payload: map[string]any{"amount": 5},
			}
		}
		return nil
	})

	// combo_chain: rewards consecutive turns with combos
	RegisterAction("combo_chain", EventCardPlayed, func(ev Event, gs *GameState, self CardRef) *Action {
		card := gs.getCard(self)
		if card == nil || card.Key != "combo_chain" {
			return nil
		}
		return nil
	})

	// combo_chain ghost: on turn_end, if combo happened this turn, build streak
	RegisterAction("combo_chain", EventTurnEnd, func(ev Event, gs *GameState, self CardRef) *Action {
		boardCount := len(gs.Player[self.Player].Board)
		if boardCount > 0 {
			return &Action{
				Type:    ActionAddScore,
				Player:  self.Player,
				Payload: map[string]any{"amount": boardCount},
			}
		}
		return nil
	})

	// ─── Default Color Combos ───────────────────────────────────────────────
	// These fire when a player plays 3+ cards of the same color in one hand.

	// combo_3_red: +3 score for playing 3+ red cards
	RegisterCombo("combo_3_red", func(gs *GameState, player int, playedCards []CardInstance) *Action {
		return &Action{
			Type:    ActionAddScore,
			Player:  player,
			Payload: map[string]any{"amount": 3},
		}
	})

	// combo_3_blue: draw 1 card for playing 3+ blue cards
	RegisterCombo("combo_3_blue", func(gs *GameState, player int, playedCards []CardInstance) *Action {
		return &Action{
			Type:    ActionDrawCard,
			Player:  player,
			Payload: map[string]any{"amount": 1},
		}
	})

	// combo_3_green: +1 score per green card played for playing 3+ green cards
	RegisterCombo("combo_3_green", func(gs *GameState, player int, playedCards []CardInstance) *Action {
		greenCount := 0
		for _, c := range playedCards {
			if c.Color == "green" {
				greenCount++
			}
		}
		if greenCount < 3 {
			return nil
		}
		return &Action{
			Type:    ActionAddScore,
			Player:  player,
			Payload: map[string]any{"amount": greenCount},
		}
	})

	// combo_3_purple: +2 score for playing 3+ purple cards
	RegisterCombo("combo_3_purple", func(gs *GameState, player int, playedCards []CardInstance) *Action {
		return &Action{
			Type:    ActionAddScore,
			Player:  player,
			Payload: map[string]any{"amount": 2},
		}
	})

	// combo_3_yellow: +2 score for playing 3+ yellow cards (placeholder)
	RegisterCombo("combo_3_yellow", func(gs *GameState, player int, playedCards []CardInstance) *Action {
		return &Action{
			Type:    ActionAddScore,
			Player:  player,
			Payload: map[string]any{"amount": 2},
		}
	})
}
