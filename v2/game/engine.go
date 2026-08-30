// Package game contains the pure game engine.
// It has no dependencies on databases, HTTP, or UI.
// The engine processes events from the log: (state, event) → (newState, animEvents).
// Cards respond to events via GetAction(event, gameState) → Action.
package game

import (
	"errors"
	"fmt"
	"strconv"
)

// ─── Game Events ──────────────────────────────────────────────────────────────────

type GameEvent string

const (
	// Game lifecycle
	EventGameStart GameEvent = "game_start"
	EventGameOver  GameEvent = "game_over"

	// Turn lifecycle
	EventTurnStart GameEvent = "turn_start"
	EventTurnEnd   GameEvent = "turn_end"

	// Card play sequence - batch hand play
	EventPlayHand           GameEvent = "play_hand"
	EventCardPlayed         GameEvent = "card_played"
	EventOpponentCardPlayed GameEvent = "opponent_card_played"

	// Card lifecycle - discard flow
	EventDiscard       GameEvent = "discard"
	EventCardDiscarded GameEvent = "card_discarded"
	EventCardDrawn     GameEvent = "card_drawn"
	EventCardExpired   GameEvent = "card_expired"

	// Modifier application
	EventModifierApplied GameEvent = "modifier_applied"

	// Stat changes - chain triggers
	EventScoreGained GameEvent = "score_gained"
	EventDrawGained  GameEvent = "draw_gained"
)

// Event is a single entry in the event log.
// Source of truth - engine replays events to build state.
type Event struct {
	Seq     int         `json:"seq"`
	Type    GameEvent   `json:"type"`
	Player  int         `json:"player"`
	CardID  string      `json:"card_id,omitempty"`
	Detail  string      `json:"detail,omitempty"`
	Payload interface{} `json:"payload,omitempty"`
}

// ─── Card Actions ─────────────────────────────────────────────────────────────────

type ActionType string

const (
	ActionAddScore        ActionType = "add_score"
	ActionDrawCard        ActionType = "draw_card"
	ActionAddScoreBoard   ActionType = "add_score_board"
	ActionRemoveFromBoard ActionType = "remove_from_board"
	ActionMoveToHand      ActionType = "move_to_hand"
	ActionSearchDeck      ActionType = "search_deck"
	ActionStealScore      ActionType = "steal_score"
	ActionTriggerLeft     ActionType = "trigger_left"
)

type Action struct {
	Type    ActionType     `json:"type"`
	Player  int            `json:"player"`
	Payload map[string]any `json:"payload"`
}

type CardActionFunc func(ev Event, gs *GameState, self CardRef) *Action

var cardActions = make(map[string]map[GameEvent]CardActionFunc)

// ─── Event Handler Dispatch Map ───────────────────────────────────────────────────

// EventHandler processes an event and returns animation events.
type EventHandler func(gs *GameState, ev Event) []Event

var eventHandlers map[GameEvent]EventHandler

// ─── Action Executor Dispatch Map ─────────────────────────────────────────────────

// ActionExecutor executes an action and returns (animation events, emitted game events).
type ActionExecutor func(gs *GameState, a *Action) ([]Event, []Event)

var actionExecutors map[ActionType]ActionExecutor

// RegisterAction registers a card's response to an event.
func RegisterAction(cardKey string, event GameEvent, fn CardActionFunc) {
	if cardActions[cardKey] == nil {
		cardActions[cardKey] = make(map[GameEvent]CardActionFunc)
	}
	cardActions[cardKey][event] = fn
}

// ─── Dispatch Map Initialization ─────────────────────────────────────────────────

func init() {
	eventHandlers = map[GameEvent]EventHandler{
		EventGameStart: handleGameStart,
		EventPlayHand:  handlePlayHand,
		EventDiscard:   handleDiscard,
		EventTurnEnd:   handleTurnEnd,
		EventTurnStart: handleTurnStart,
	}
	actionExecutors = map[ActionType]ActionExecutor{
		ActionAddScore:        executeAddScore,
		ActionDrawCard:        executeDrawCard,
		ActionAddScoreBoard:   executeAddScoreBoard,
		ActionRemoveFromBoard: executeRemoveFromBoard,
		ActionMoveToHand:      executeMoveToHand,
		ActionSearchDeck:      executeSearchDeck,
		ActionStealScore:      executeStealScore,
		ActionTriggerLeft:     executeTriggerLeft,
	}
}

// ─── Event Processing (The Core Engine) ───────────────────────────────────────────

// ProcessAll processes all unprocessed events from the log.
func ProcessAll(gs *GameState, events []Event) []Event {
	var allAnims []Event
	for _, ev := range events {
		if ev.Seq <= gs.processed {
			continue
		}
		anims := processEvent(gs, ev)
		allAnims = append(allAnims, anims...)
		gs.processed = ev.Seq
	}
	// NOTE: no derived-field writeback here. All fields (Phase, Winner,
	// Turn, CurrentTurn, Score, DeckRemaining, Discard) are maintained
	// inline by handlers and action executors as each event is applied —
	// the replay itself IS the derivation. Writing back scan-computed
	// values would clobber genuine working state (e.g. the discard pile
	// built by play/discard handling) and diverge game outcomes.
	return allAnims
}

// processEvent dispatches to handler, then runs card triggers for non-core events.
func processEvent(gs *GameState, ev Event) []Event {
	seenTypes := map[GameEvent]bool{ev.Type: true}

	var anims []Event

	// Dispatch to handler if registered
	if handler, ok := eventHandlers[ev.Type]; ok {
		anims = append(anims, handler(gs, ev)...)
	} else {
		// Default: all cards + ghosts respond (card_played, score_gained, etc.)
		anims = append(anims, runCardTriggers(gs, ev, collectAllCards(gs), 0, seenTypes)...)
	}

	return anims
}

// ─── Core Event Handlers ──────────────────────────────────────────────────────────

// handlePlayHand processes a turn's play input: optional discards, held-card
// reorder, then played cards in order. This is the ONLY user-posted game event
// besides game_start — end_turn is implicit (empty hand_indices = pass) and
// discards ride along in the same event ("Discard → reorder → play").
func handlePlayHand(gs *GameState, ev Event) []Event {
	var anims []Event
	payload, _ := ev.Payload.(map[string]any)

	// Step 1: Discards (optional). Indices are into the CURRENT hand, before
	// any reorder. Each discarded card leaves the hand and enters the discard
	// pile with standard ghost registration + EventDiscard card triggers.
	discards := payloadIntSlice(payload, "discard_indices")
	if len(discards) > 0 {
		for _, idx := range discards {
			if idx < 0 || idx >= len(gs.Player[ev.Player].Hand) {
				continue
			}
			card := gs.DiscardHandCard(ev.Player, idx)
			anims = append(anims, Event{
				Type:   "card_discarded",
				CardID: card.ID,
				Player: ev.Player,
				Detail: card.Name(),
			})
			if card.Duration > 0 {
				RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventCardPlayed)
				RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventTurnEnd)
				RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventDiscard)
				RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventOpponentCardPlayed)
				RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventTurnStart)
			}
		}
		// EventDiscard card triggers (e.g. salvager) fire once after all
		// discards, mirroring the legacy handleDiscard behavior.
		anims = append(anims, runCardTriggers(gs, ev, collectAllCards(gs), 0, map[GameEvent]bool{EventDiscard: true})...)
	}

	// Step 2: Hand reorder (optional). "hand_order" lists the desired full
	// hand order by card ID; any cards not listed keep their relative order
	// and are appended, so partial lists never destroy the hand.
	if orderRaw, ok := payload["hand_order"]; ok {
		if orderSlice, ok := orderRaw.([]interface{}); ok {
			hand := gs.Player[ev.Player].Hand
			newHand := make([]CardInstance, 0, len(hand))
			placed := make(map[string]bool, len(hand))
			for _, idRaw := range orderSlice {
				idStr, _ := idRaw.(string)
				for _, c := range hand {
					if c.ID == idStr && !placed[c.ID] {
						newHand = append(newHand, c)
						placed[c.ID] = true
						break
					}
				}
			}
			for _, c := range hand {
				if !placed[c.ID] {
					newHand = append(newHand, c)
				}
			}
			gs.Player[ev.Player].Hand = newHand
			anims = append(anims, Event{
				Type:   "hand_reordered",
				Player: ev.Player,
				Detail: "hand reordered before play",
			})
		}
	}

	// Step 3: Collect cards to play. Indices are into the POST-discard,
	// POST-reorder hand, in play order.
	indicesRaw, _ := payload["hand_indices"].([]interface{})
	var handIndices []int
	for _, v := range indicesRaw {
		switch n := v.(type) {
		case float64:
			handIndices = append(handIndices, int(n))
		case int:
			handIndices = append(handIndices, n)
		}
	}


	hand := gs.Player[ev.Player].Hand
	var cardsToPlay []CardInstance
	for _, handIdx := range handIndices {
		if handIdx >= 0 && handIdx < len(hand) {
			cardsToPlay = append(cardsToPlay, hand[handIdx])
		}
	}

	// Remove from hand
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

	// Expose in-flight play order for positional effects
	gs.CurrentHandPlay = cardsToPlay
	gs.BoardCountAtHandPlayStart = len(gs.Player[ev.Player].Board)

	// Play each card sequentially
	for playIdx, card := range cardsToPlay {
		// Put on board temporarily
		gs.Player[ev.Player].Board = append(gs.Player[ev.Player].Board, card)
		anims = append(anims, Event{
			Type:   "card_played",
			CardID: card.ID,
			Player: ev.Player,
			Detail: card.Name(),
		})

		// Emit EventCardPlayed
		cardPlayedEv := Event{
			Type:    EventCardPlayed,
			Player:  ev.Player,
			CardID:  card.ID,
			Detail:  card.Name(),
			Payload: map[string]any{"play_index": playIdx, "hand_play_len": len(cardsToPlay)},
		}
		anims = append(anims, cardPlayedEv)

		// Board cards react
		anims = append(anims, runCardTriggers(gs, cardPlayedEv, collectBoardCards(gs), 0, map[GameEvent]bool{EventCardPlayed: true})...)

		// Emit opponent_card_played
		oppPlayer := 1 - ev.Player
		oppPlayedEv := Event{
			Type:    EventOpponentCardPlayed,
			Player:  oppPlayer,
			CardID:  card.ID,
			Detail:  card.Name(),
			Payload: map[string]any{"color": card.Color, "key": card.Key, "play_index": playIdx, "hand_play_len": len(cardsToPlay)},
		}
		anims = append(anims, oppPlayedEv)
		anims = append(anims, runCardTriggers(gs, oppPlayedEv, collectPlayerCards(gs, oppPlayer), 0, map[GameEvent]bool{EventOpponentCardPlayed: true})...)

		// Move to discard
		if len(gs.Player[ev.Player].Board) > 0 {
			boardIdx := len(gs.Player[ev.Player].Board) - 1
			if gs.Player[ev.Player].Board[boardIdx].ID == card.ID {
				discarded := gs.RemoveFromBoard(ev.Player, boardIdx)
				gs.Discard = append(gs.Discard, discarded.Key)
				anims = append(anims, Event{
					Type:   "card_discarded",
					CardID: discarded.ID,
					Player: ev.Player,
					Detail: discarded.Name(),
				})
				if discarded.Duration > 0 {
					RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventCardPlayed)
					RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventTurnEnd)
					RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventDiscard)
					RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventOpponentCardPlayed)
					RegisterGhost(gs, discarded.Key, ev.Player, discarded.Duration, EventTurnStart)
				}
			}
		}
	}

	// Emit synthetic turn_end
	turnEndEv := Event{Type: EventTurnEnd, Player: ev.Player}
	anims = append(anims, processEvent(gs, turnEndEv)...)

	return anims
}

// handleDiscard processes manual discard.
func handleDiscard(gs *GameState, ev Event) []Event {
	var anims []Event
	handIdx := PayloadInt(ev.Payload, "hand_index", 0)
	if handIdx < 0 || handIdx >= len(gs.Player[ev.Player].Hand) {
		return anims
	}

	card := gs.DiscardHandCard(ev.Player, handIdx)
	anims = append(anims, Event{
		Type:   "card_discarded",
		CardID: card.ID,
		Player: ev.Player,
		Detail: card.Name(),
	})

	if card.Duration > 0 {
		RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventCardPlayed)
		RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventTurnEnd)
		RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventDiscard)
		RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventOpponentCardPlayed)
		RegisterGhost(gs, card.Key, ev.Player, card.Duration, EventTurnStart)
	}

	anims = append(anims, runCardTriggers(gs, ev, collectAllCards(gs), 0, map[GameEvent]bool{EventDiscard: true})...)
	return anims
}

// handleTurnEnd processes turn end: board triggers, win check, expiry, flip, draw.
func handleTurnEnd(gs *GameState, ev Event) []Event {
	var anims []Event

	// Board cards respond to TurnEnd
	anims = append(anims, runCardTriggers(gs, ev, collectBoardCards(gs), 0, map[GameEvent]bool{EventTurnEnd: true})...)

	// Win check
	for p := 0; p < 2; p++ {
		if gs.Player[p].Score >= gs.config.ScoreThreshold {
			gs.Phase = PhaseGameOver
			gs.Winner = p
			anims = append(anims, Event{Type: "game_over", Player: p, Detail: "score threshold reached"})
			return anims
		}
	}

	// Deck exhaustion
	if gs.Deck.Remaining() == 0 && len(gs.Discard) == 0 {
		winner := determineWinner(gs)
		gs.Phase = PhaseGameOver
		gs.Winner = winner
		anims = append(anims, Event{Type: "deck_exhausted"})
		anims = append(anims, Event{Type: "game_over", Player: winner, Detail: "deck exhausted"})
		return anims
	}

	// Expire duration cards
	for p := 0; p < 2; p++ {
		for i := len(gs.Player[p].Board) - 1; i >= 0; i-- {
			gs.Player[p].Board[i].Duration--
			if gs.Player[p].Board[i].Duration <= 0 {
				card := gs.RemoveFromBoard(p, i)
				gs.Discard = append(gs.Discard, card.Key)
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

	// Flip turn
	gs.CurrentTurn = 1 - gs.CurrentTurn
	gs.Turn++

	// Emit turn_start for new current player
	turnStartEv := Event{Type: EventTurnStart, Player: gs.CurrentTurn, Payload: map[string]any{"turn": gs.Turn}}
	anims = append(anims, processEvent(gs, turnStartEv)...)

	// Draw cards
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

	// Rebuild deck
	if gs.Deck.Remaining() == 0 && len(gs.Discard) > 0 {
		gs.RebuildDeckFromDiscard()
		anims = append(anims, Event{Type: "deck_exhausted", Detail: "deck reshuffled from discard"})
	}

	return anims
}

// handleGameStart transitions the game from planning to executing phase.
func handleGameStart(gs *GameState, ev Event) []Event {
	if gs.Phase == PhasePlanning {
		gs.Phase = PhaseExecuting
	}
	return nil
}

// handleTurnStart lets current player's cards respond.
func handleTurnStart(gs *GameState, ev Event) []Event {
	return runCardTriggers(gs, ev, collectPlayerCards(gs, ev.Player), 0, map[GameEvent]bool{EventTurnStart: true})
}

// ─── Action Application ───────────────────────────────────────────────────────────

// applyAction executes a card action via dispatch map.
// Each executor returns (animation events, emitted chain-trigger events).
func applyAction(gs *GameState, a *Action) ([]Event, []Event) {
	if executor, ok := actionExecutors[a.Type]; ok {
		return executor(gs, a)
	}
	return nil, nil
}

// ─── Action Executors ────────────────────────────────────────────────────────────

func executeAddScore(gs *GameState, a *Action) ([]Event, []Event) {
	amt := PayloadInt(a.Payload, "amount", 0)
	gs.Player[a.Player].Score += amt
	anims := []Event{{Type: "score_update", Player: a.Player, Detail: strconv.Itoa(gs.Player[a.Player].Score)}}
	emitted := []Event{{Type: EventScoreGained, Player: a.Player, Payload: map[string]any{"amount": amt}}}
	return anims, emitted
}

func executeDrawCard(gs *GameState, a *Action) ([]Event, []Event) {
	amt := PayloadInt(a.Payload, "amount", 0)
	if amt <= 0 {
		amt = 1
	}
	var anims []Event
	drawn := 0
	for i := 0; i < amt; i++ {
		if gs.Deck.Remaining() == 0 && len(gs.Discard) > 0 {
			gs.RebuildDeckFromDiscard()
			anims = append(anims, Event{Type: "deck_exhausted", Detail: "deck reshuffled from discard"})
		}
		if gs.DrawCards(a.Player, 1) > 0 {
			drawn++
		}
	}
	for i := 0; i < drawn; i++ {
		idx := len(gs.Player[a.Player].Hand) - drawn + i
		card := gs.Player[a.Player].Hand[idx]
		anims = append(anims, Event{Type: "card_drawn", CardID: card.ID, Player: a.Player, Detail: card.Name()})
	}
	emitted := []Event{{Type: EventDrawGained, Player: a.Player, Payload: map[string]any{"amount": drawn}}}
	return anims, emitted
}

func executeAddScoreBoard(gs *GameState, a *Action) ([]Event, []Event) {
	boardCount := gs.BoardCountAtHandPlayStart
	if boardCount == 0 && gs.CurrentHandPlay == nil {
		boardCount = len(gs.Player[a.Player].Board)
	}
	if boardCount == 0 {
		return nil, nil
	}
	gs.Player[a.Player].Score += boardCount
	anims := []Event{{Type: "score_update", Player: a.Player, Detail: strconv.Itoa(gs.Player[a.Player].Score)}}
	emitted := []Event{{Type: EventScoreGained, Player: a.Player, Payload: map[string]any{"amount": boardCount}}}
	return anims, emitted
}

func executeRemoveFromBoard(gs *GameState, a *Action) ([]Event, []Event) {
	boardIdx := PayloadInt(a.Payload, "board_index", -1)
	if boardIdx < 0 || boardIdx >= len(gs.Player[a.Player].Board) {
		return nil, nil
	}
	card := gs.RemoveFromBoard(a.Player, boardIdx)
	anims := []Event{{Type: "card_removed", CardID: card.ID, Player: a.Player, Detail: card.Name()}}
	return anims, nil
}

func executeMoveToHand(gs *GameState, a *Action) ([]Event, []Event) {
	mode := PayloadString(a.Payload, "mode")
	if mode == "" {
		mode = "random"
	}
	key := PayloadString(a.Payload, "key")
	var anims []Event
	if mode == "random" && len(gs.Discard) > 0 {
		idx := gs.rng.IntN(len(gs.Discard))
		cardKey := gs.Discard[idx]
		gs.Discard = append(gs.Discard[:idx], gs.Discard[idx+1:]...)
		tmpl := GetTemplate(cardKey)
		dur, col := 0, ""
		if tmpl != nil {
			dur, col = tmpl.Duration, tmpl.Color
		}
		card := CardInstance{ID: gs.nextCardID(a.Player), Key: cardKey, Duration: dur, Color: col}
		gs.Player[a.Player].Hand = append(gs.Player[a.Player].Hand, card)
		anims = append(anims, Event{Type: "card_moved_to_hand", CardID: card.ID, Player: a.Player, Detail: card.Name()})
	} else if mode == "specific" && key != "" {
		for i, k := range gs.Discard {
			if k == key {
				gs.Discard = append(gs.Discard[:i], gs.Discard[i+1:]...)
				tmpl := GetTemplate(key)
				dur, col := 0, ""
				if tmpl != nil {
					dur, col = tmpl.Duration, tmpl.Color
				}
				card := CardInstance{ID: gs.nextCardID(a.Player), Key: key, Duration: dur, Color: col}
				gs.Player[a.Player].Hand = append(gs.Player[a.Player].Hand, card)
				anims = append(anims, Event{Type: "card_moved_to_hand", CardID: card.ID, Player: a.Player, Detail: card.Name()})
				break
			}
		}
	}
	return anims, nil
}

func executeSearchDeck(gs *GameState, a *Action) ([]Event, []Event) {
	color := PayloadString(a.Payload, "color")
	key := PayloadString(a.Payload, "key")
	count := PayloadInt(a.Payload, "count", 1)
	var anims []Event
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
			dur, col := tmpl.Duration, tmpl.Color
			card := CardInstance{ID: gs.nextCardID(a.Player), Key: k, Duration: dur, Color: col}
			gs.Player[a.Player].Hand = append(gs.Player[a.Player].Hand, card)
			anims = append(anims, Event{Type: "card_drawn", CardID: card.ID, Player: a.Player, Detail: card.Name()})
			found++
		}
	}
	var emitted []Event
	if found > 0 {
		emitted = append(emitted, Event{Type: EventDrawGained, Player: a.Player, Payload: map[string]any{"amount": found}})
	}
	return anims, emitted
}

func executeStealScore(gs *GameState, a *Action) ([]Event, []Event) {
	amt := PayloadInt(a.Payload, "amount", 0)
	opp := 1 - a.Player
	if gs.Player[opp].Score < amt {
		return nil, nil
	}
	gs.Player[opp].Score -= amt
	gs.Player[a.Player].Score += amt
	anims := []Event{
		{Type: "score_update", Player: opp, Detail: strconv.Itoa(gs.Player[opp].Score)},
		{Type: "score_update", Player: a.Player, Detail: strconv.Itoa(gs.Player[a.Player].Score)},
	}
	emitted := []Event{{Type: EventScoreGained, Player: a.Player, Payload: map[string]any{"amount": amt}}}
	return anims, emitted
}

func executeTriggerLeft(gs *GameState, a *Action) ([]Event, []Event) {
	playIdx := PayloadInt(a.Payload, "play_index", -1)
	if playIdx <= 0 || gs.CurrentHandPlay == nil || playIdx-1 >= len(gs.CurrentHandPlay) {
		return nil, nil
	}
	leftEv := Event{
		Type:   EventCardPlayed,
		Player: a.Player,
		Payload: map[string]any{
			"play_index":    playIdx - 1,
			"hand_play_len": len(gs.CurrentHandPlay),
			"retrigger":     true,
		},
	}
	leftRef := CardRef{Player: a.Player, Index: playIdx - 1, InHand: false}
	anims := runCardTriggers(gs, leftEv, []CardRef{leftRef}, 0, map[GameEvent]bool{})
	return anims, nil
}

// runCardTriggers processes event against card refs + ghosts.
// Runs getCardAction → applyAction for each match,
// then recurses on chain-emitted events (depth ≤ MaxChainDepth).
func runCardTriggers(gs *GameState, ev Event, refs []CardRef, chainDepth int, seenTypes map[GameEvent]bool) []Event {
	var anims []Event
	var chainTriggers []Event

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
			anims = append(anims, emitted...)
			chainTriggers = append(chainTriggers, emitted...)
		}
	}

	if chainDepth >= gs.config.MaxChainDepth {
		return anims
	}
	for _, chainedEv := range chainTriggers {
		if seenTypes[chainedEv.Type] {
			continue
		}
		childSeen := make(map[GameEvent]bool, len(seenTypes)+1)
		for typ, seen := range seenTypes {
			childSeen[typ] = seen
		}
		childSeen[chainedEv.Type] = true
		anims = append(anims, runCardTriggers(gs, chainedEv, collectAllCards(gs), chainDepth+1, childSeen)...)
	}

	return anims
}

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

func collectBoardCards(gs *GameState) []CardRef {
	var refs []CardRef
	for p := 0; p < 2; p++ {
		for i := range gs.Player[p].Board {
			refs = append(refs, CardRef{Player: p, Index: i, InHand: false})
		}
	}
	return refs
}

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
	return 1
}

// ─── Event Validation ────────────────────────────────────────────────────────────

var (
	ErrInvalidHandIndex = errors.New("invalid hand index")
	ErrBoardFull        = errors.New("board is full")
	ErrNotYourTurn      = errors.New("not your turn")
	ErrGameOver         = errors.New("game is over")
	ErrHandEmpty        = errors.New("hand is empty")
	ErrTooManyCards     = errors.New("too many cards selected (max 5)")
)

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
	case EventDiscard:
		return validateDiscard(state, ev)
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
	if !ok {
		return ErrInvalidHandIndex
	}
	// Empty play_hand is a valid pass — play_hand alone signals end of turn
	// (2-input model: game_start / play_hand; discards ride in play_hand).
	// No separate user end_turn or discard event.
	if len(indicesRaw) > s.config.MaxPlayPerTurn {
		return ErrTooManyCards
	}
	// Discards are optional; each must be a valid index into the CURRENT hand
	// (indices are resolved before any hand_order reorder).
	if discRaw, ok := payload["discard_indices"].([]interface{}); ok {
		if len(discRaw) > len(side.Hand) {
			return ErrInvalidHandIndex
		}
		for _, v := range discRaw {
			var idx int
			switch n := v.(type) {
			case float64:
				idx = int(n)
			case int:
				idx = n
			default:
				return ErrInvalidHandIndex
			}
			if idx < 0 || idx >= len(side.Hand) {
				return ErrInvalidHandIndex
			}
		}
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

func validateDiscard(s *GameState, ev Event) error {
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
