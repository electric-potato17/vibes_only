// Package game contains the pure game engine.
// It has no dependencies on databases, HTTP, or UI.
// The engine processes events from the log: (state, event) → (newState, animEvents).
// Cards respond to events via GetAction(event, gameState) → Action.
// Core game mechanics (playing cards, ending turns) are handled directly in processEvent.
package game

import (
	"errors"
	"fmt"
	"math/rand/v2"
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
	EventTurnStart GameEvent = "turn_start"
	EventTurnEnd   GameEvent = "turn_end"

	// Card play sequence - NEW: batch hand play
	EventPlayHand           GameEvent = "play_hand"
	EventCardPlayed         GameEvent = "card_played"          // emitted per card during batch play
	EventOpponentCardPlayed GameEvent = "opponent_card_played" // emitted for opponent's cards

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
	ActionAddScore        ActionType = "add_score"
	ActionDrawCard        ActionType = "draw_card"
	ActionAddScoreBoard   ActionType = "add_score_board"
	ActionDiscardHand     ActionType = "discard_hand"
	ActionRemoveFromBoard ActionType = "remove_from_board"
	ActionMoveToHand      ActionType = "move_to_hand"
	ActionSearchDeck      ActionType = "search_deck"
	ActionStealScore      ActionType = "steal_score"
	ActionTriggerLeft     ActionType = "trigger_left"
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

		// Expose the in-flight play order for positional effects (right_trigger).
		gs.CurrentHandPlay = cardsToPlay
		// Snapshot board count BEFORE any cards are played (for ActionAddScoreBoard)
		gs.BoardCountAtHandPlayStart = len(gs.Player[ev.Player].Board)

		// Play each card sequentially (left to right)
		for playIdx := 0; playIdx < len(cardsToPlay); playIdx++ {
			card := &cardsToPlay[playIdx] // use pointer to same object in slice
			// Put card on board temporarily
			gs.Player[ev.Player].Board = append(gs.Player[ev.Player].Board, *card)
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
				Payload: map[string]any{"play_index": playIdx, "hand_play_len": len(cardsToPlay)},
			}
			anims = append(anims, cardPlayedEv)
			// Board cards react to the play (triggers)
			anims = append(anims, letCardsRespond(gs, cardPlayedEv, collectBoardCards(gs), 0, seenTypes)...)

			// Emit opponent_card_played for opponent's cards to react
			oppPlayer := 1 - ev.Player
			oppPlayedEv := Event{
				Type:    EventOpponentCardPlayed,
				Player:  oppPlayer,               // event "belongs" to opponent
				CardID:  card.ID,
				Detail:  card.Name(),
				Payload: map[string]any{"color": card.Color, "key": card.Key, "play_index": playIdx, "hand_play_len": len(cardsToPlay)},
			}
			anims = append(anims, oppPlayedEv)
			anims = append(anims, letCardsRespond(gs, oppPlayedEv, collectPlayerCards(gs, oppPlayer), 0, seenTypes)...)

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
						RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventOpponentCardPlayed)
						RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventTurnStart)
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
			RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventOpponentCardPlayed)
			RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventTurnStart)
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

		// Emit turn_start for new current player (before draw)
		turnStartEv := Event{Type: EventTurnStart, Player: gs.CurrentTurn, Payload: map[string]any{"turn": gs.Turn}}
		anims = append(anims, processEvent(gs, turnStartEv)...)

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

	case EventTurnStart:
		// Only current player's cards respond to their turn start
		anims = append(anims, letCardsRespond(gs, ev, collectPlayerCards(gs, ev.Player), 0, seenTypes)...)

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
	case ActionAddScoreBoard:
		// Add score equal to number of cards on player's board at start of hand play.
		// If no hand play in progress, fall back to current board.
		boardCount := gs.BoardCountAtHandPlayStart
		if boardCount == 0 && gs.CurrentHandPlay == nil {
			boardCount = len(gs.Player[a.Player].Board)
		}
		if boardCount > 0 {
			gs.AddScore(a.Player, boardCount)
			anims = append(anims, Event{
				Type:   "score_update",
				Player: a.Player,
				Detail: strconv.Itoa(gs.Player[a.Player].Score),
			})
			emitted = append(emitted, Event{
				Type:   EventScoreGained,
				Player: a.Player,
				Payload: map[string]any{
					"amount": boardCount,
				},
			})
		}

	case ActionDiscardHand:
		// Discard a specific card from hand by index
		handIdx := PayloadInt(a.Payload, "hand_index", -1)
		if handIdx >= 0 && handIdx < len(gs.Player[a.Player].Hand) {
			card := gs.DiscardHandCard(a.Player, handIdx)
			anims = append(anims, Event{
				Type:   "card_discarded",
				CardID: card.ID,
				Player: a.Player,
				Detail: card.Name(),
			})
			// Register ghost if card had duration > 0
			if card.Duration > 0 {
				RegisterGhost(gs, card.Key, a.Player, card.Duration, EventCardPlayed)
				RegisterGhost(gs, card.Key, a.Player, card.Duration, EventTurnEnd)
				RegisterGhost(gs, card.Key, a.Player, card.Duration, EventBeforeDiscard)
				RegisterGhost(gs, card.Key, a.Player, card.Duration, EventOpponentCardPlayed)
				RegisterGhost(gs, card.Key, a.Player, card.Duration, EventTurnStart)
			}
			// All cards can react to a discard
			anims = append(anims, letCardsRespond(gs, Event{Type: EventBeforeDiscard, Player: a.Player}, collectAllCards(gs), 0, make(map[GameEvent]bool))...)
		}

	case ActionRemoveFromBoard:
		// Remove a card from board by index
		boardIdx := PayloadInt(a.Payload, "board_index", -1)
		if boardIdx >= 0 && boardIdx < len(gs.Player[a.Player].Board) {
			card := gs.RemoveFromBoard(a.Player, boardIdx)
			anims = append(anims, Event{
				Type:   "card_removed",
				CardID: card.ID,
				Player: a.Player,
				Detail: card.Name(),
			})
		}

	case ActionMoveToHand:
		// Move a card from discard to hand (random or specific)
		mode := PayloadString(a.Payload, "mode")
		if mode == "" {
			mode = "random"
		}
		key := PayloadString(a.Payload, "key")
		if mode == "random" && len(gs.Discard) > 0 {
			// Pick random from discard
			idx := rand.IntN(len(gs.Discard))
			cardKey := gs.Discard[idx]
			gs.Discard = append(gs.Discard[:idx], gs.Discard[idx+1:]...)
			tmpl := GetTemplate(cardKey)
			dur := 0
			col := ""
			if tmpl != nil {
				dur = tmpl.Duration
				col = tmpl.Color
			}
			card := CardInstance{
				ID:       gs.nextCardID(a.Player),
				Key:      cardKey,
				Duration: dur,
				Color:    col,
			}
			gs.Player[a.Player].Hand = append(gs.Player[a.Player].Hand, card)
			anims = append(anims, Event{
				Type:   "card_moved_to_hand",
				CardID: card.ID,
				Player: a.Player,
				Detail: card.Name(),
			})
		} else if mode == "specific" && key != "" {
			// Find and remove from discard
			for i, k := range gs.Discard {
				if k == key {
					gs.Discard = append(gs.Discard[:i], gs.Discard[i+1:]...)
					tmpl := GetTemplate(key)
					dur := 0
					col := ""
					if tmpl != nil {
						dur = tmpl.Duration
						col = tmpl.Color
					}
					card := CardInstance{
						ID:       gs.nextCardID(a.Player),
						Key:      key,
						Duration: dur,
						Color:    col,
					}
					gs.Player[a.Player].Hand = append(gs.Player[a.Player].Hand, card)
					anims = append(anims, Event{
						Type:   "card_moved_to_hand",
						CardID: card.ID,
						Player: a.Player,
						Detail: card.Name(),
					})
					break
				}
			}
		}

	case ActionSearchDeck:
		// Search deck for a card matching criteria, put in hand
		// Payload: {"color": "red", "count": 1} or {"key": "farmer", "count": 1}
		color := PayloadString(a.Payload, "color")
		key := PayloadString(a.Payload, "key")
		count := PayloadInt(a.Payload, "count", 1)
		found := 0
		for i := len(gs.Deck.remaining) - 1; i >= 0 && found < count; i-- {
			k := gs.Deck.remaining[i]
			tmpl := GetTemplate(k)
			if tmpl == nil {
				continue
			}
			match := false
			if color != "" && tmpl.Color == color {
				match = true
			}
			if key != "" && tmpl.Key == key {
				match = true
			}
			if match {
				gs.Deck.remaining = append(gs.Deck.remaining[:i], gs.Deck.remaining[i+1:]...)
				dur := tmpl.Duration
				col := tmpl.Color
				card := CardInstance{
					ID:       gs.nextCardID(a.Player),
					Key:      k,
					Duration: dur,
					Color:    col,
				}
				gs.Player[a.Player].Hand = append(gs.Player[a.Player].Hand, card)
				anims = append(anims, Event{
					Type:   "card_drawn",
					CardID: card.ID,
					Player: a.Player,
					Detail: card.Name(),
				})
				found++
			}
		}
		if found > 0 {
			emitted = append(emitted, Event{
				Type:   EventDrawGained,
				Player: a.Player,
				Payload: map[string]any{"amount": found},
			})
		}

	case ActionStealScore:
		// Transfer score from opponent to self
		amt := PayloadInt(a.Payload, "amount", 0)
		opp := 1 - a.Player
		if gs.Player[opp].Score >= amt {
			gs.Player[opp].Score -= amt
			gs.AddScore(a.Player, amt)
			anims = append(anims, Event{
				Type:   "score_update",
				Player: opp,
				Detail: strconv.Itoa(gs.Player[opp].Score),
			})
			anims = append(anims, Event{
				Type:   "score_update",
				Player: a.Player,
				Detail: strconv.Itoa(gs.Player[a.Player].Score),
			})
			emitted = append(emitted, Event{
				Type:   EventScoreGained,
				Player: a.Player,
				Payload: map[string]any{"amount": amt},
			})
		}

	case ActionTriggerLeft:
		// Re-trigger the card to the left in current hand play
		// Only works during EventCardPlayed when there's a CurrentHandPlay
		playIdx := PayloadInt(a.Payload, "play_index", -1)
		if playIdx > 0 && gs.CurrentHandPlay != nil && playIdx-1 < len(gs.CurrentHandPlay) {
			// Find the left card's action for EventCardPlayed and execute it
			// This is a re-trigger, so we create a synthetic EventCardPlayed for the left card
			leftEv := Event{
				Type:   EventCardPlayed,
				Player: a.Player,
				Payload: map[string]any{
					"play_index":     playIdx - 1,
					"hand_play_len":  len(gs.CurrentHandPlay),
					"retrigger":      true,
				},
			}
			// Create a CardRef for the left card (it's at board position playIdx-1 temporarily)
			leftRef := CardRef{Player: a.Player, Index: playIdx - 1, InHand: false}
			newAnims := letCardsRespond(gs, leftEv, []CardRef{leftRef}, 0, make(map[GameEvent]bool))
			anims = append(anims, newAnims...)
		}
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

// collectPlayerCards returns all CardRefs for a specific player (board + hand).
func collectPlayerCards(gs *GameState, player int) []CardRef {
	var refs []CardRef
	for i := range gs.Player[player].Board {
		refs = append(refs, CardRef{Player: player, Index: i, InHand: false})
	}
	for i := range gs.Player[player].Hand {
		refs = append(refs, CardRef{Player: player, Index: i, InHand: true})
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
