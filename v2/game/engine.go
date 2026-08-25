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

	// Card play sequence - NEW: batch hand play
	EventPlayHand   GameEvent = "play_hand"
	EventCardPlayed GameEvent = "card_played" // emitted per card during batch play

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
	ActionAddScore ActionType = "add_score"
	ActionDrawCard ActionType = "draw_card"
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

// ─── Combo System ────────────────────────────────────────────────────────────────

type ComboFunc func(gs *GameState, player int, playedCards []CardInstance) *Action

var comboActions = make(map[string]ComboFunc)

func RegisterCombo(comboKey string, fn ComboFunc) {
	comboActions[comboKey] = fn
}

func processCombos(gs *GameState, player int, playedCards []CardInstance) []Event {
	var anims []Event
	colorCounts := make(map[string]int)
	for _, card := range playedCards {
		if card.Color != "" {
			colorCounts[card.Color]++
		}
	}
	for color, count := range colorCounts {
		if count >= 3 {
			comboKey := "combo_3_" + color
			if fn, ok := comboActions[comboKey]; ok {
				action := fn(gs, player, playedCards)
				if action != nil {
					newAnims, emitted := applyAction(gs, action)
					anims = append(anims, newAnims...)
					anims = append(anims, emitted...)
				}
			}
		}
	}
	return anims
}

// RegisterAction registers a card's response to an event.
func RegisterAction(cardKey string, event GameEvent, fn CardActionFunc) {
	if cardActions[cardKey] == nil {
		cardActions[cardKey] = make(map[GameEvent]CardActionFunc)
	}
	cardActions[cardKey][event] = fn
}

// ─── Event Processing (The Core Engine) ───────────────────────────────────────────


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

	// Process ghosts first - they react to events regardless of event type
	anims = append(anims, ProcessGhosts(gs, ev)...)

	switch ev.Type {

	case EventPlayHand:
		// Handle hand reorder if provided in payload
		payload, _ := ev.Payload.(map[string]any)
		if orderRaw, ok := payload["hand_order"]; ok {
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
				anims = append(anims, letCardsRespond(gs, ev, collectAllCards(gs), 0, seenTypes)...)
			}
		}

		// Get hand indices to play
		indicesRaw, ok := payload["hand_indices"].([]interface{})
		if !ok {
			return anims
		}
		var handIndices []int
		for _, v := range indicesRaw {
			switch n := v.(type) {
			case float64:
				handIndices = append(handIndices, int(n))
			case int:
				handIndices = append(handIndices, n)
			}
		}

		// Collect cards to play FIRST (using original hand indices)
		// This avoids index shifting when cards are removed from hand
		hand := gs.Player[ev.Player].Hand
		var cardsToPlay []CardInstance
		for _, handIdx := range handIndices {
			if handIdx < 0 || handIdx >= len(hand) {
				continue
			}
			cardsToPlay = append(cardsToPlay, hand[handIdx])
		}

		// Remove all played cards from hand at once
		removeSet := make(map[int]bool)
		for _, handIdx := range handIndices {
			if handIdx >= 0 && handIdx < len(hand) {
				removeSet[handIdx] = true
			}
		}
		newHand := make([]CardInstance, 0, len(hand)-len(removeSet))
		for i, c := range hand {
			if !removeSet[i] {
				newHand = append(newHand, c)
			}
		}
		gs.Player[ev.Player].Hand = newHand

		// Play each card sequentially (left to right)
		for _, card := range cardsToPlay {
			// Put card on board temporarily
			gs.Player[ev.Player].Board = append(gs.Player[ev.Player].Board, card)
			anims = append(anims, Event{
				Type:   "card_played",
				CardID: card.ID,
				Player: ev.Player,
				Detail: card.Name(),
			})
			// Emit EventCardPlayed so cards like farmer, red_ally can react
			cardPlayedEv := Event{
				Type:    EventCardPlayed,
				Player:  ev.Player,
				CardID:  card.ID,
				Detail:  card.Name(),
			}
			anims = append(anims, cardPlayedEv)
			// Board cards react to the play (triggers)
			anims = append(anims, letCardsRespond(gs, cardPlayedEv, collectBoardCards(gs), 0, seenTypes)...)

			// After triggers resolve, move card to discard
			// (remove from board, add to discard)
			if len(gs.Player[ev.Player].Board) > 0 {
				// Find the card we just played (should be last on board)
				boardIdx := len(gs.Player[ev.Player].Board) - 1
				if gs.Player[ev.Player].Board[boardIdx].ID == card.ID {
					discarded := gs.RemoveFromBoard(ev.Player, boardIdx)
					gs.DiscardCard(discarded.Key)
					anims = append(anims, Event{
						Type:   "card_discarded",
						CardID: discarded.ID,
						Player: ev.Player,
						Detail: discarded.Name(),
					})
					// Register ghost if card had duration > 0
					if discarded.Duration > 0 {
						RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventCardPlayed)
						RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventTurnEnd)
						RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventBeforeDiscard)
					}
				}
			}
		}

		// Turn ends automatically after hand is played
		// Emit a synthetic turn_end event for any turn-end triggers
		turnEndEv := Event{Type: EventTurnEnd, Player: ev.Player}
		anims = append(anims, processEvent(gs, turnEndEv)...)

	case EventBeforeDiscard:
		// Core mechanic: move card from hand to discard pile
		handIdx := PayloadInt(ev.Payload, "hand_index", 0)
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
		// Register ghost if card had duration > 0
		if card.Duration > 0 {
			RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventCardPlayed)
			RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventTurnEnd)
			RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventBeforeDiscard)
		}
		// All cards can react to a discard (salvager in hand draws; board
		// cards can trigger score gain, etc.). Uses collectAllCards.
		anims = append(anims, letCardsRespond(gs, ev, collectAllCards(gs), 0, seenTypes)...)

	case EventTurnEnd:
		// First: cards on board respond to TurnEnd (e.g. farmer adds score)
		anims = append(anims, letCardsRespond(gs, ev, collectBoardCards(gs), 0, seenTypes)...)

		// Then: check win condition
		for p := 0; p < 2; p++ {
			if gs.Player[p].Score >= gs.config.ScoreThreshold {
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
		}

		// Expire ghosts
		anims = append(anims, TickGhosts(gs)...)

		// Flip turn, increment turn
		gs.FlipTurn()
		gs.IncrementTurn()

		// Draw cards for new current player
		drawn := gs.DrawCards(gs.CurrentTurn, gs.config.DrawPerTurn)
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
		amt := PayloadInt(a.Payload, "amount", 0)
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
		amt := PayloadInt(a.Payload, "amount", 0)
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
	}

	return anims, emitted
}

// letCardsRespond runs each card's response to ev and returns the resulting animation events.
// Only iterates the given cards (callers pass board-only or all-cards as appropriate).
// Chain state is explicit and recursive calls receive copies of the parent's set.
func letCardsRespond(gs *GameState, ev Event, refs []CardRef, chainDepth int, seenTypes map[GameEvent]bool) []Event {
	var anims []Event
	var chainTriggers []Event

	// Process ghosts for this event
	anims = append(anims, ProcessGhosts(gs, ev)...)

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
	if chainDepth >= gs.config.MaxChainDepth {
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

// ─── Event Validation ────────────────────────────────────────────────────────

var (
	ErrInvalidHandIndex = errors.New("invalid hand index")
	ErrBoardFull        = errors.New("board is full")
	ErrNotYourTurn      = errors.New("not your turn")
	ErrGameOver         = errors.New("game is over")
	ErrHandEmpty        = errors.New("hand is empty")
	ErrTooManyCards     = errors.New("too many cards selected (max 5)")
)

// ValidateEvent validates a game event against the current state.
func ValidateEvent(state *GameState, ev Event) error {
	if state.Phase == PhaseGameOver {
		return ErrGameOver
	}
	if ev.Player < 0 || ev.Player > 1 {
		return fmt.Errorf("invalid player index: %d", ev.Player)
	}

	switch ev.Type {
	case EventPlayHand:
		return validatePlayHand(state, ev)
	case EventTurnEnd:
		if ev.Player != state.CurrentTurn {
			return ErrNotYourTurn
		}
		return nil
	case EventBeforeDiscard:
		return validateDiscardHandCard(state, ev)
	default:
		return fmt.Errorf("unknown event type: %s", ev.Type)
	}
}

func validatePlayHand(s *GameState, ev Event) error {
	if ev.Player != s.CurrentTurn {
		return ErrNotYourTurn
	}
	side := &s.Player[ev.Player]
	payload, ok := ev.Payload.(map[string]any)
	if !ok {
		return ErrInvalidHandIndex
	}
	indicesRaw, ok := payload["hand_indices"].([]interface{})
	if !ok || len(indicesRaw) == 0 {
		return ErrInvalidHandIndex
	}
	if len(indicesRaw) > s.config.MaxPlayPerTurn {
		return ErrTooManyCards
	}
	var handIndices []int
	for _, v := range indicesRaw {
		if f, ok := v.(float64); ok {
			handIndices = append(handIndices, int(f))
		}
	}
	for _, idx := range handIndices {
		if idx < 0 || idx >= len(side.Hand) {
			return ErrInvalidHandIndex
		}
	}
	return nil
}

func validatePlayCard(s *GameState, ev Event) error {
	side := &s.Player[ev.Player]

	cardIndex := PayloadInt(ev.Payload, "hand_index", 0)
	if cardIndex < 0 || cardIndex >= len(side.Hand) {
		return ErrInvalidHandIndex
	}
	if len(side.Board) >= s.config.MaxBoardSize {
		return ErrBoardFull
	}

	return nil
}

func validateDiscardHandCard(s *GameState, ev Event) error {
	if ev.Player != s.CurrentTurn {
		return ErrNotYourTurn
	}
	if len(s.Player[ev.Player].Hand) == 0 {
		return ErrHandEmpty
	}
	idx := PayloadInt(ev.Payload, "hand_index", 0)
	if idx < 0 || idx >= len(s.Player[ev.Player].Hand) {
		return ErrInvalidHandIndex
	}
	return nil
}
