// Package game contains the pure game engine.
// It has no dependencies on databases, HTTP, or UI.
// The engine processes events from the log: (state, event) → (newState, animEvents).
// Cards respond to events via GetAction(event, gameState) → Action.
// Core game mechanics (playing cards, ending turns) are handled directly in processEvent.
package game

import (
	"errors"
	"fmt"
	"strconv"
)

// ─── Game Events ──────────────────────────────────────────────────────────────────
// These are the events that can appear in the event log.

type GameEvent string

const (
	// Game lifecycle
	EventGameStart GameEvent = "game_start"
	EventGameOver  GameEvent = "game_over"

	// Turn lifecycle
	EventTurnEnd GameEvent = "turn_end"

	// Card play sequence
	EventBeforeCardPlayed GameEvent = "before_card_played"
	EventAfterCardPlayed  GameEvent = "after_card_played"

	// Card lifecycle - discard flow
	EventBeforeDiscard GameEvent = "before_discard"
	EventCardDiscarded GameEvent = "card_discarded"
	EventCardDrawn     GameEvent = "card_drawn"
	EventCardExpired   GameEvent = "card_expired"

	// Modifier application
	EventModifierApplied GameEvent = "modifier_applied"

	// Stat changes - these enable chain triggers
	EventScoreGained GameEvent = "score_gained"
	EventDrawGained  GameEvent = "draw_gained"
)

// Event is a single entry in the event log.
// This is the source of truth - the engine replays events to build state.
type Event struct {
	Seq     int         `json:"seq"`
	Type    GameEvent   `json:"type"`
	Player  int         `json:"player"`
	CardID  string      `json:"card_id,omitempty"`
	Detail  string      `json:"detail,omitempty"`
	Payload interface{} `json:"payload,omitempty"` // for custom data
}

// ─── Card Actions ─────────────────────────────────────────────────────────────────
// Cards emit Actions in response to events. Actions are simple effects that
// mutate game state via GameState CRUD methods.

type ActionType string

const (
	ActionAddScore      ActionType = "add_score"
	ActionDrawCard      ActionType = "draw_card"
	ActionApplyModifier ActionType = "apply_modifier" // apply a modifier to a card in deck
	ActionModifyDeck    ActionType = "modify_deck"    // directly modify deck (add/remove/transform cards)
)

// Action is what a card returns in response to an event.
type Action struct {
	Type    ActionType     `json:"type"`
	Player  int            `json:"player"`
	Payload map[string]any `json:"payload"`
}

// CardActionFunc is the function signature for card responses to events.
// Returns an Action to execute, or nil if no response.
type CardActionFunc func(ev Event, gs *GameState, self CardRef) *Action

var cardActions = make(map[string]map[GameEvent]CardActionFunc)

// RegisterAction registers a card's response to an event.
func RegisterAction(cardKey string, event GameEvent, fn CardActionFunc) {
	if cardActions[cardKey] == nil {
		cardActions[cardKey] = make(map[GameEvent]CardActionFunc)
	}
	cardActions[cardKey][event] = fn
}

// ─── Event Processing (The Core Engine) ───────────────────────────────────────────

// maxChainDepth caps how deep chain triggers can recurse. Prevents infinite
// loops if a card's effect feeds back into itself.
const maxChainDepth = 8

// ProcessAll processes all unprocessed events from the log.
// Returns all animation events produced. The replay cursor lives on gs.
func ProcessAll(gs *GameState, events []Event) []Event {
	var allAnims []Event
	for _, ev := range events {
		if ev.Seq <= gs.processed {
			continue // already processed
		}
		anims := processEvent(gs, ev)
		allAnims = append(allAnims, anims...)
		gs.processed = ev.Seq
	}
	return allAnims
}

// processEvent handles a single event:
// 1. Core game mechanics (play card, end turn) are handled directly.
// 2. Cards respond via GetAction → Action, which is applied to state.
func processEvent(gs *GameState, ev Event) []Event {
	var anims []Event
	seenTypes := map[GameEvent]bool{ev.Type: true}

	switch ev.Type {

	case EventBeforeCardPlayed:
		// Handle hand reorder if provided in payload (for sequencing triggers)
		if orderRaw, ok := ev.Payload.(map[string]any)["hand_order"]; ok {
			if orderSlice, ok := orderRaw.([]interface{}); ok {
				hand := gs.Player[ev.Player].Hand
				newHand := make([]CardInstance, len(orderSlice))
				for i, idRaw := range orderSlice {
					idStr, ok := idRaw.(string)
					if !ok {
						continue
					}
					for _, c := range hand {
						if c.ID == idStr {
							newHand[i] = c
							break
						}
					}
				}
				gs.Player[ev.Player].Hand = newHand
				anims = append(anims, Event{
					Type:   "hand_reordered",
					Player: ev.Player,
					Detail: "hand reordered before play",
				})
				// Allow cards to react to hand reorder (sequencing triggers)
				anims = append(anims, letCardsRespond(gs, ev, collectAllCards(gs), 0, seenTypes)...)
			}
		}

		// Core mechanic: move card from hand to board
		handIdx := payloadInt(ev.Payload, "hand_index")
		if handIdx < 0 || handIdx >= len(gs.Player[ev.Player].Hand) {
			return anims // invalid, ignore
		}
		card := gs.MoveHandToBoard(ev.Player, handIdx)
		gs.UsePlay(ev.Player)
		anims = append(anims, Event{
			Type:   "card_played",
			CardID: card.ID,
			Player: ev.Player,
			Detail: card.Name(),
		})
		// Board-only: cards in hand can't react to a play (they're inert).
		// e.g. red_ally on the board triggers when any card is played.
		anims = append(anims, letCardsRespond(gs, ev, collectBoardCards(gs), 0, seenTypes)...)

	case EventBeforeDiscard:
		// Core mechanic: move card from hand to discard pile
		handIdx := payloadInt(ev.Payload, "hand_index")
		if handIdx < 0 || handIdx >= len(gs.Player[ev.Player].Hand) {
			return anims // invalid, ignore
		}
		card := gs.DiscardHandCard(ev.Player, handIdx)
		anims = append(anims, Event{
			Type:   "card_discarded",
			CardID: card.ID,
			Player: ev.Player,
			Detail: card.Name(),
		})
		// All cards can react to a discard (salvager in hand draws; board
		// cards can trigger score gain, etc.). Uses collectAllCards.
		anims = append(anims, letCardsRespond(gs, ev, collectAllCards(gs), 0, seenTypes)...)

	case EventTurnEnd:
		// First: cards on board respond to TurnEnd (e.g. farmer adds score)
		anims = append(anims, letCardsRespond(gs, ev, collectBoardCards(gs), 0, seenTypes)...)

		// Then: check win condition
		for p := 0; p < 2; p++ {
			if gs.Player[p].Score >= scoreThreshold {
				gs.SetPhase(PhaseGameOver)
				gs.SetWinner(p)
				anims = append(anims, Event{Type: "game_over", Player: p, Detail: "score threshold reached"})
				return anims
			}
		}

		// Then: check deck exhaustion
		if gs.Deck.Remaining() == 0 && len(gs.Discard) == 0 {
			winner := determineWinner(gs)
			gs.SetPhase(PhaseGameOver)
			gs.SetWinner(winner)
			anims = append(anims, Event{Type: "deck_exhausted"})
			anims = append(anims, Event{Type: "game_over", Player: winner, Detail: "deck exhausted"})
			return anims
		}

		// Core mechanic: expire duration-based cards
		// A card with duration N expires after N turn ends (decrement first, then check)
		for p := 0; p < 2; p++ {
			for i := len(gs.Player[p].Board) - 1; i >= 0; i-- {
				gs.Player[p].Board[i].Duration--
				if gs.Player[p].Board[i].Duration <= 0 {
					card := gs.RemoveFromBoard(p, i)
					gs.DiscardCard(card.Key)
					anims = append(anims, Event{
						Type:   "card_expired",
						CardID: card.ID,
						Player: p,
						Detail: card.Name(),
					})
				}
			}
			gs.Player[p].PlaysUsed = 0
		}

		// Flip turn, increment turn
		gs.FlipTurn()
		gs.IncrementTurn()

		// Draw cards for new current player
		drawn := gs.DrawCards(gs.CurrentTurn, drawPerTurn)
		for i := 0; i < drawn; i++ {
			card := gs.Player[gs.CurrentTurn].Hand[len(gs.Player[gs.CurrentTurn].Hand)-drawn+i]
			anims = append(anims, Event{
				Type:   "card_drawn",
				CardID: card.ID,
				Player: gs.CurrentTurn,
				Detail: card.Name(),
			})
		}

		// Rebuild deck if exhausted
		if gs.Deck.Remaining() == 0 && len(gs.Discard) > 0 {
			gs.RebuildDeckFromDiscard()
			anims = append(anims, Event{Type: "deck_exhausted", Detail: "deck reshuffled from discard"})
		}

	default:
		// For all other events, let cards respond
		anims = append(anims, letCardsRespond(gs, ev, collectAllCards(gs), 0, seenTypes)...)
	}

	return anims
}

// applyAction executes a simple card action. Returns:
//   - anims: animation events the engine produced (e.g. "score_update")
//   - emitted: events the action itself fired that other cards might respond to
//     (e.g. ActionAddScore emits EventScoreGained for chain triggers)
//
// Note: ActionAddScore always emits EventScoreGained, so a card that listens
// to it (and itself adds score) creates a self-feeding loop. maxChainDepth in
// letCardsRespond prevents infinite recursion.
func applyAction(gs *GameState, a *Action) (anims []Event, emitted []Event) {
	switch a.Type {
	case ActionAddScore:
		amt := payloadInt(a.Payload, "amount")
		gs.AddScore(a.Player, amt)
		anims = append(anims, Event{
			Type:   "score_update",
			Player: a.Player,
			Detail: strconv.Itoa(gs.Player[a.Player].Score),
		})
		// Emit EventScoreGained so other cards can chain off this score gain.
		// This is the seed event for chain triggers.
		emitted = append(emitted, Event{
			Type:   EventScoreGained,
			Player: a.Player,
			Payload: map[string]any{
				"amount": amt,
			},
		})
	case ActionDrawCard:
		// Draw a card for the action's player. If the deck is empty, try to
		// reshuffle from discard; if still nothing, the draw is silently
		// dropped (animation event still fires so the UI shows the attempt).
		amt := payloadInt(a.Payload, "amount")
		if amt <= 0 {
			amt = 1
		}
		drawn := 0
		for i := 0; i < amt; i++ {
			if gs.Deck.Remaining() == 0 && len(gs.Discard) > 0 {
				gs.RebuildDeckFromDiscard()
				anims = append(anims, Event{
					Type:   "deck_exhausted",
					Detail: "deck reshuffled from discard",
				})
			}
			if gs.DrawCards(a.Player, 1) > 0 {
				drawn++
			}
		}
		for i := 0; i < drawn; i++ {
			idx := len(gs.Player[a.Player].Hand) - drawn + i
			card := gs.Player[a.Player].Hand[idx]
			anims = append(anims, Event{
				Type:   "card_drawn",
				CardID: card.ID,
				Player: a.Player,
				Detail: card.Name(),
			})
		}
		// Emit EventDrawGained so other cards can chain off this draw.
		emitted = append(emitted, Event{
			Type:   EventDrawGained,
			Player: a.Player,
			Payload: map[string]any{
				"amount": drawn,
			},
		})
	case ActionApplyModifier:
		// Apply a modifier to a card in the player's deck (collection).
		// Payload: { "modifier_key": "mod_plus1", "target_card_key": "farmer" }
		// This is a shop-time action, not a combat action.
		// The actual deck modification happens in the shop layer, but we emit
		// an event here for logging/animation purposes.
		modifierKey := ""
		targetKey := ""
		if m, ok := a.Payload["modifier_key"].(string); ok {
			modifierKey = m
		}
		if t, ok := a.Payload["target_card_key"].(string); ok {
			targetKey = t
		}
		anims = append(anims, Event{
			Type:   "modifier_applied",
			Player: a.Player,
			Detail: fmt.Sprintf("applied %s to %s", modifierKey, targetKey),
			Payload: map[string]any{
				"modifier_key":  modifierKey,
				"target_card_key": targetKey,
			},
		})
		emitted = append(emitted, Event{
			Type:   EventModifierApplied,
			Player: a.Player,
			Payload: map[string]any{
				"modifier_key":    modifierKey,
				"target_card_key": targetKey,
			},
		})
	case ActionModifyDeck:
		// Direct deck modification: add, remove, or transform cards.
		// Payload: { "operation": "add|remove|transform", "card_key": "...", "new_card_key": "..." }
		// This is handled by the shop layer; engine just logs it.
		op := ""
		cardKey := ""
		newCardKey := ""
		if o, ok := a.Payload["operation"].(string); ok {
			op = o
		}
		if c, ok := a.Payload["card_key"].(string); ok {
			cardKey = c
		}
		if n, ok := a.Payload["new_card_key"].(string); ok {
			newCardKey = n
		}
		anims = append(anims, Event{
			Type:   "deck_modified",
			Player: a.Player,
			Detail: fmt.Sprintf("deck %s: %s -> %s", op, cardKey, newCardKey),
			Payload: map[string]any{
				"operation":      op,
				"card_key":       cardKey,
				"new_card_key":   newCardKey,
			},
		})
	}

	return anims, emitted
}

// letCardsRespond runs each card's response to ev and returns the resulting animation events.
// Only iterates the given cards (callers pass board-only or all-cards as appropriate).
// Chain state is explicit and recursive calls receive copies of the parent's set.
func letCardsRespond(gs *GameState, ev Event, refs []CardRef, chainDepth int, seenTypes map[GameEvent]bool) []Event {
	var anims []Event
	var chainTriggers []Event
	for _, ref := range refs {
		card := gs.getCard(ref)
		if card == nil {
			continue
		}
		action := getCardAction(card.Key, ev, gs, ref)
		if action != nil {
			newAnims, emitted := applyAction(gs, action)
			anims = append(anims, newAnims...)
			// Emitted events themselves go into anims (for the UI) and into
			// chainTriggers (to drive further recursion).
			anims = append(anims, emitted...)
			chainTriggers = append(chainTriggers, emitted...)
		}
	}

	// Chain: each emitted event might itself trigger more card responses.
	// Skip if (a) depth cap reached, or (b) this event type already fired in
	// this chain (real cycle — card listening to its own emission).
	if chainDepth >= maxChainDepth {
		return anims
	}
	for _, chainedEv := range chainTriggers {
		if seenTypes[chainedEv.Type] {
			continue // type-set cycle guard
		}
		childSeen := make(map[GameEvent]bool, len(seenTypes)+1)
		for typ, seen := range seenTypes {
			childSeen[typ] = seen
		}
		childSeen[chainedEv.Type] = true
		anims = append(anims, letCardsRespond(gs, chainedEv, collectAllCards(gs), chainDepth+1, childSeen)...)
	}

	return anims
}

// collectAllCards returns all CardRefs in deterministic order.
func collectAllCards(gs *GameState) []CardRef {
	var refs []CardRef
	for p := 0; p < 2; p++ {
		for i := range gs.Player[p].Board {
			refs = append(refs, CardRef{Player: p, Index: i, InHand: false})
		}
	}
	for p := 0; p < 2; p++ {
		for i := range gs.Player[p].Hand {
			refs = append(refs, CardRef{Player: p, Index: i, InHand: true})
		}
	}
	return refs
}

// collectBoardCards returns board CardRefs only.
func collectBoardCards(gs *GameState) []CardRef {
	var refs []CardRef
	for p := 0; p < 2; p++ {
		for i := range gs.Player[p].Board {
			refs = append(refs, CardRef{Player: p, Index: i, InHand: false})
		}
	}
	return refs
}

// getCard retrieves a card by CardRef.
func (gs *GameState) getCard(ref CardRef) *CardInstance {
	if ref.InHand {
		if ref.Player < 0 || ref.Player > 1 || ref.Index < 0 || ref.Index >= len(gs.Player[ref.Player].Hand) {
			return nil
		}
		return &gs.Player[ref.Player].Hand[ref.Index]
	}
	if ref.Player < 0 || ref.Player > 1 || ref.Index < 0 || ref.Index >= len(gs.Player[ref.Player].Board) {
		return nil
	}
	return &gs.Player[ref.Player].Board[ref.Index]
}

func getCardAction(cardKey string, ev Event, gs *GameState, self CardRef) *Action {
	if m, ok := cardActions[cardKey]; ok {
		if fn, ok := m[ev.Type]; ok {
			return fn(ev, gs, self)
		}
	}
	return nil
}

func determineWinner(gs *GameState) int {
	if gs.Player[1].Score > gs.Player[0].Score {
		return 1
	}
	if gs.Player[0].Score > gs.Player[1].Score {
		return 0
	}
	if len(gs.Player[1].Board) > len(gs.Player[0].Board) {
		return 1
	}
	return 1 // player 1 wins ties
}

func payloadInt(p any, key string) int {
	m, ok := p.(map[string]any)
	if !ok {
		return 0
	}
	switch n := m[key].(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

// ─── User Action Validation ──────────────────────────────────────────────────────

type UserActionType string

const (
	UserActionPlayCard        UserActionType = "play_card"
	UserActionEndTurn         UserActionType = "end_turn"
	UserActionDiscardHandCard UserActionType = "discard_hand_card"
	UserActionApplyModifier   UserActionType = "apply_modifier"
	UserActionModifyDeck      UserActionType = "modify_deck"
)

type UserAction struct {
	Player  int                    `json:"player"`
	Type    UserActionType         `json:"type"`
	Payload map[string]interface{} `json:"payload"`
}

var (
	ErrInvalidHandIndex = errors.New("invalid hand index")
	ErrNoPlaysLeft      = errors.New("no plays left this turn")
	ErrBoardFull        = errors.New("board is full")
	ErrNotYourTurn      = errors.New("not your turn")
	ErrGameOver         = errors.New("game is over")
	ErrHandEmpty        = errors.New("hand is empty")
)

func ValidateAction(state *GameState, action UserAction) error {
	if state.Phase == PhaseGameOver {
		return ErrGameOver
	}
	if action.Player < 0 || action.Player > 1 {
		return fmt.Errorf("invalid player index: %d", action.Player)
	}

	switch action.Type {
	case UserActionPlayCard:
		return validatePlayCard(state, action)
	case UserActionEndTurn:
		if action.Player != state.CurrentTurn {
			return ErrNotYourTurn
		}
		return nil
	case UserActionDiscardHandCard:
		return validateDiscardHandCard(state, action)
	case UserActionApplyModifier:
		return validateApplyModifier(state, action)
	case UserActionModifyDeck:
		return validateModifyDeck(state, action)
	default:
		return fmt.Errorf("unknown action type: %s", action.Type)
	}
}

func validatePlayCard(s *GameState, a UserAction) error {
	side := &s.Player[a.Player]

	cardIndex := payloadInt(a.Payload, "hand_index")
	if cardIndex < 0 || cardIndex >= len(side.Hand) {
		return ErrInvalidHandIndex
	}
	if side.PlaysUsed >= side.MaxPlays {
		return ErrNoPlaysLeft
	}
	if len(side.Board) >= maxBoardSize {
		return ErrBoardFull
	}

	return nil
}

func validateDiscardHandCard(s *GameState, a UserAction) error {
	if a.Player != s.CurrentTurn {
		return ErrNotYourTurn
	}
	if len(s.Player[a.Player].Hand) == 0 {
		return ErrHandEmpty
	}
	idx := payloadInt(a.Payload, "hand_index")
	if idx < 0 || idx >= len(s.Player[a.Player].Hand) {
		return ErrInvalidHandIndex
	}
	return nil
}

func validateApplyModifier(s *GameState, a UserAction) error {
	// Shop-time action: allow anytime (not turn-gated)
	modifierKey := a.Payload["modifier_key"]
	targetKey := a.Payload["target_card_key"]
	if modifierKey == "" || targetKey == "" {
		return errors.New("modifier_key and target_card_key required")
	}
	return nil
}

func validateModifyDeck(s *GameState, a UserAction) error {
	// Shop-time action: allow anytime
	op := a.Payload["operation"]
	cardKey := a.Payload["card_key"]
	if op == "" || cardKey == "" {
		return errors.New("operation and card_key required")
	}
	return nil
}
