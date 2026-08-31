// Package game contains the pure game engine.
// It has no dependencies on databases, HTTP, or UI.
// The engine processes events from the log: (state, event) → (newState, animEvents).
// Cards respond to events via GetAction(event, gameState) → Action.
package game

import (
	"errors"
	"fmt"
	"sort"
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

	// Card play sequence - batch hand play (legacy)
	EventPlayHand           GameEvent = "play_hand"
	EventCardPlayed         GameEvent = "card_played"
	EventOpponentCardPlayed GameEvent = "opponent_card_played"

	// New: partition-based turn action
	EventTurnAction GameEvent = "turn_action"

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

// ─── Partition Types (New Turn Action System) ───────────────────────────────────

// TurnPartition declares how the turn-start hand is partitioned.
// All indices refer to the turn-start hand (static indices).
// The three slices must be disjoint and their union must equal the hand size.
type TurnPartition struct {
	Discard  []int `json:"discard"`  // indices to discard (in discard order)
	Play     []int `json:"play"`     // indices to play (in play order)
	Reorder  []int `json:"reorder"`  // indices to keep (in final hand order)
}

// TurnExecution configures a complete turn execution.
type TurnExecution struct {
	Partition     TurnPartition `json:"partition"`
	ExecOrder     []string      `json:"exec_order,omitempty"` // permutation of ["discard","reorder","play"]
	NewDrawsAppend bool         `json:"new_draws_append"`     // mid-turn draws append to end (for next turn)
}

// TurnActionPayload is the payload for EventTurnAction.
type TurnActionPayload struct {
	Partition TurnPartition `json:"partition"`
	ExecOrder []string      `json:"exec_order,omitempty"`
}

// DefaultExecOrder is the default execution order: discard -> reorder -> play.
var DefaultExecOrder = []string{"discard", "reorder", "play"}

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
		EventGameStart:  handleGameStart,
		EventPlayHand:   handlePlayHand,
		EventTurnAction: handleTurnAction,
		EventDiscard:    handleDiscard,
		EventTurnEnd:    handleTurnEnd,
		EventTurnStart:  handleTurnStart,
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

// handleTurnAction processes a partition-based turn action.
func handleTurnAction(gs *GameState, ev Event) []Event {
	payload, ok := ev.Payload.(map[string]any)
	if !ok {
		return []Event{{Type: "error", Detail: "invalid turn_action payload"}}
	}

	// Parse partition
	partition := TurnPartition{}
	if partRaw, ok := payload["partition"].(map[string]any); ok {
		if discRaw, ok := partRaw["discard"].([]interface{}); ok {
			for _, v := range discRaw {
				if f, ok := v.(float64); ok {
					partition.Discard = append(partition.Discard, int(f))
				} else if i, ok := v.(int); ok {
					partition.Discard = append(partition.Discard, i)
				}
			}
		}
		if playRaw, ok := partRaw["play"].([]interface{}); ok {
			for _, v := range playRaw {
				if f, ok := v.(float64); ok {
					partition.Play = append(partition.Play, int(f))
				} else if i, ok := v.(int); ok {
					partition.Play = append(partition.Play, i)
				}
			}
		}
		if reorderRaw, ok := partRaw["reorder"].([]interface{}); ok {
			for _, v := range reorderRaw {
				if f, ok := v.(float64); ok {
					partition.Reorder = append(partition.Reorder, int(f))
				} else if i, ok := v.(int); ok {
					partition.Reorder = append(partition.Reorder, i)
				}
			}
		}
	}

	// Parse exec_order
	execOrder := DefaultExecOrder
	if orderRaw, ok := payload["exec_order"].([]interface{}); ok {
		execOrder = nil
		for _, v := range orderRaw {
			if s, ok := v.(string); ok {
				execOrder = append(execOrder, s)
			}
		}
	}

	exec := TurnExecution{
		Partition:      partition,
		ExecOrder:      execOrder,
		NewDrawsAppend: true,
	}

	return ProcessTurn(gs, exec)
}

// ─── Partition-Based Turn Execution ───────────────────────────────────────────

// ProcessTurn executes a complete turn from a partition declaration.
// This is the new entry point for turn actions, replacing handlePlayHand.
func ProcessTurn(gs *GameState, exec TurnExecution) []Event {
		// Handle game_start if still in planning phase
	if gs.Phase == PhasePlanning {
		startEv := Event{Type: EventGameStart, Player: -1, Detail: "game started"}
		processEvent(gs, startEv)
	}

	// Debug
	// fmt.Printf("DEBUG ProcessTurn: hand size=%d, partition discard=%v play=%v reorder=%v\n",
	// 	len(gs.Player[gs.CurrentTurn].Hand), exec.Partition.Discard, exec.Partition.Play, exec.Partition.Reorder)

	// Validate execution order
	execOrder := exec.ExecOrder
	if len(execOrder) == 0 {
		execOrder = DefaultExecOrder
	}
	if err := validateExecOrder(execOrder); err != nil {
		return []Event{{Type: "error", Detail: err.Error()}}
	}

	// Validate partition
	if err := validatePartition(gs, exec.Partition); err != nil {
		return []Event{{Type: "error", Detail: err.Error()}}
	}

	// Resolve partition (single pass, zero index math)
	toDiscard, toPlay, toReorder, playOrder := resolvePartition(gs, exec.Partition)
	fmt.Printf("DEBUG ProcessTurn: toDiscard=%v, toPlay=%v, toReorder=%v\n",
		func() []string { r:=make([]string,len(toDiscard)); for _,c:=range toDiscard {r=append(r,c.Key)}; return r }(),
		func() []string { r:=make([]string,len(toPlay)); for _,c:=range toPlay {r=append(r,c.Key)}; return r }(),
		func() []string { r:=make([]string,len(toReorder)); for _,c:=range toReorder {r=append(r,c.Key)}; return r }())

	// Execute steps in order
	drawnThisTurn := []CardInstance{}
	stepFns := map[string]func() []Event{
		"discard": func() []Event { 
			a := stepDiscard(gs, toDiscard, &drawnThisTurn)
			return a
		},
		"reorder": func() []Event { 
			a := stepReorder(gs, toReorder, toPlay)
			return a
		},
		"play":    func() []Event { 
			a := stepPlay(gs, toPlay, playOrder, &drawnThisTurn)
			fmt.Printf("DEBUG ProcessTurn: after play, gs.Discard=%v\n", gs.Discard)
			return a
		},
	}

	var allAnims []Event
	for _, step := range execOrder {
		fn, ok := stepFns[step]
		if !ok {
			fmt.Printf("DEBUG ProcessTurn: step %s not found in stepFns\n", step)
			continue
		}
		allAnims = append(allAnims, fn()...)
	}

	// Turn end: append drawn cards to hand for next turn
	if exec.NewDrawsAppend && len(drawnThisTurn) > 0 {
		gs.Player[gs.CurrentTurn].Hand = append(gs.Player[gs.CurrentTurn].Hand, drawnThisTurn...)
	}

	// Emit synthetic turn_end (triggers win check, expiry, flip, draw)
	turnEndEv := Event{Type: EventTurnEnd, Player: gs.CurrentTurn}
	allAnims = append(allAnims, processEvent(gs, turnEndEv)...)

	return allAnims
}

// validateExecOrder ensures execOrder is a valid permutation of the three steps.
func validateExecOrder(order []string) error {
	if len(order) != 3 {
		return fmt.Errorf("exec_order must have exactly 3 steps, got %d", len(order))
	}
	seen := make(map[string]bool)
	validSteps := map[string]bool{"discard": true, "reorder": true, "play": true}
	for _, step := range order {
		if !validSteps[step] {
			return fmt.Errorf("invalid step in exec_order: %s", step)
		}
		if seen[step] {
			return fmt.Errorf("duplicate step in exec_order: %s", step)
		}
		seen[step] = true
	}
	return nil
}

// resolvePartition splits the turn-start hand into three buckets in one pass.
// Returns (toDiscard, toPlay, toReorder, playOrder).
// resolvePartition splits the turn-start hand into three buckets.
// The partition arrays define the desired order within each bucket.
// Returns (toDiscard, toPlay, toReorder, playOrder).
func resolvePartition(gs *GameState, p TurnPartition) (
	toDiscard, toPlay, toReorder []CardInstance,
	playOrder []int,
) {
	player := gs.CurrentTurn
	hand := gs.Player[player].Hand

	// Build index-to-card map for O(1) lookup
	idxToCard := make(map[int]CardInstance, len(hand))
	for i, c := range hand {
		idxToCard[i] = c
	}

	// Build buckets in the order specified by partition arrays
	for _, idx := range p.Discard {
		if c, ok := idxToCard[idx]; ok {
			toDiscard = append(toDiscard, c)
		}
	}
	for _, idx := range p.Play {
		if c, ok := idxToCard[idx]; ok {
			toPlay = append(toPlay, c)
		}
	}
	for _, idx := range p.Reorder {
		if c, ok := idxToCard[idx]; ok {
			toReorder = append(toReorder, c)
		}
	}

	// playOrder is just 0,1,2... in the order cards appear in toPlay
	playOrder = make([]int, len(toPlay))
	for i := range playOrder {
		playOrder[i] = i
	}

	return toDiscard, toPlay, toReorder, playOrder
}

// validatePartition checks that the partition is well-formed.
func validatePartition(gs *GameState, p TurnPartition) error {
	player := gs.CurrentTurn
	handLen := len(gs.Player[player].Hand)

	all := append(append(p.Discard, p.Play...), p.Reorder...)

	// Must be exhaustive (every card accounted for)
	if len(all) != handLen {
		return fmt.Errorf("partition incomplete: %d indices for hand of size %d", len(all), handLen)
	}

	// Must be disjoint (no overlap)
	seen := make(map[int]bool, len(all))
	for _, idx := range all {
		if idx < 0 || idx >= handLen {
			return fmt.Errorf("index %d out of range for hand size %d", idx, handLen)
		}
		if seen[idx] {
			return fmt.Errorf("duplicate index %d in partition", idx)
		}
		seen[idx] = true
	}

	return nil
}

// ValidateTurn validates a turn execution against the game state.
// This is called before applying a turn to ensure the partition is valid.
func ValidateTurn(gs *GameState, exec TurnExecution) error {
	if err := validatePartition(gs, exec.Partition); err != nil {
		return err
	}
	if err := ValidateExecOrder(exec.ExecOrder); err != nil {
		return err
	}
	return nil
}

// ValidatePartitionStatic validates a partition without a GameState (only structural checks).
// Exported for use by API layer.
func ValidatePartitionStatic(p TurnPartition) error {
	all := append(append(p.Discard, p.Play...), p.Reorder...)

	if len(all) == 0 {
		return fmt.Errorf("partition must not be empty")
	}

	// Check for duplicates
	seen := make(map[int]bool)
	for _, idx := range all {
		if idx < 0 {
			return fmt.Errorf("index %d out of range (must be >= 0)", idx)
		}
		if seen[idx] {
			return fmt.Errorf("duplicate index %d in partition", idx)
		}
		seen[idx] = true
	}
	return nil
}

// ValidateExecOrder validates an execution order.
// Exported for use by API layer.
func ValidateExecOrder(order []string) error {
	if len(order) != 3 {
		return fmt.Errorf("exec_order must have exactly 3 steps, got %d", len(order))
	}
	seen := make(map[string]bool)
	validSteps := map[string]bool{"discard": true, "reorder": true, "play": true}
	for _, step := range order {
		if !validSteps[step] {
			return fmt.Errorf("invalid step in exec_order: %s", step)
		}
		if seen[step] {
			return fmt.Errorf("duplicate step in exec_order: %s", step)
		}
		seen[step] = true
	}
	return nil
}


// stepDiscard executes the discard step.
func stepDiscard(gs *GameState, cards []CardInstance, drawn *[]CardInstance) []Event {
	var anims []Event
	player := gs.CurrentTurn

	// Debug
	cardKeys := make([]string, len(cards))
	for i, c := range cards { cardKeys[i] = c.Key }
	handKeys := make([]string, len(gs.Player[player].Hand))
	for i, c := range gs.Player[player].Hand { handKeys[i] = c.Key }
	fmt.Printf("DEBUG: entering discard loop, cards=%v\n", func() []string { r:=make([]string,len(cards)); for _,c:=range cards {r=append(r,c.Key)}; return r }())

	for _, c := range cards {
		// Remove from hand (find by ID since hand may have been reordered)
		handIdx := -1
		for i, hc := range gs.Player[player].Hand {
			if hc.ID == c.ID {
				handIdx = i
				break
			}
		}
		if handIdx == -1 {
			continue // already removed (shouldn't happen with correct partition)
		}
		discarded := gs.DiscardHandCard(player, handIdx)
		anims = append(anims, Event{
			Type:   "card_discarded",
			CardID: discarded.ID,
			Player: player,
			Detail: discarded.Name(),
		})

		if discarded.Duration > 0 {
			RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventCardPlayed)
			RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventTurnEnd)
			RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventDiscard)
			RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventOpponentCardPlayed)
			RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventTurnStart)
		}
	}

	// Fire EventDiscard triggers with PROPER event type (fixes salvager bug!)
	discardEv := Event{Type: EventDiscard, Player: player}
	anims = append(anims, runCardTriggers(gs, discardEv, collectAllCards(gs), 0, map[GameEvent]bool{EventDiscard: true})...)
	

	// Collect mid-turn draws from triggers into buffer
	// (executeDrawCard appends to drawnThisTurn instead of gs.Hand)
	// The drawn cards are tracked by executeDrawCard which we don't call directly here
	// but card triggers can emit EventDrawGained which we capture
	return anims
}

// stepReorder executes the reorder step.
func stepReorder(gs *GameState, reorderCards, playCards []CardInstance) []Event {
	player := gs.CurrentTurn
	
	// Identify which cards are being reordered (by ID)
	reorderIDs := make(map[string]bool, len(reorderCards))
	for _, c := range reorderCards {
		reorderIDs[c.ID] = true
	}
	
	// Separate hand into reorder cards (to be reordered) and other cards (kept in place)
	var reorderList, otherCards []CardInstance
	for _, c := range gs.Player[player].Hand {
		if reorderIDs[c.ID] {
			reorderList = append(reorderList, c)
		} else {
			otherCards = append(otherCards, c)
		}
	}
	
	// Sort reorderList to match the order in reorderCards (by ID)
	idToReorderIdx := make(map[string]int, len(reorderCards))
	for i, c := range reorderCards {
		idToReorderIdx[c.ID] = i
	}
	sort.Slice(reorderList, func(i, j int) bool {
		return idToReorderIdx[reorderList[i].ID] < idToReorderIdx[reorderList[j].ID]
	})
	
	// New hand: reordered cards first, then other cards (discard + play) in their current relative order
	newHand := make([]CardInstance, 0, len(gs.Player[player].Hand))
	newHand = append(newHand, reorderList...)
	newHand = append(newHand, otherCards...)
	gs.Player[player].Hand = newHand
	
	return []Event{{Type: "hand_reordered", Player: player, Detail: "hand reordered"}}
}



// stepPlay executes the play step.
func stepPlay(gs *GameState, cards []CardInstance, playOrder []int, drawn *[]CardInstance) []Event {
	var anims []Event
	player := gs.CurrentTurn

	// Expose in-flight play order for positional effects
	gs.CurrentHandPlay = cards
	gs.BoardCountAtHandPlayStart = 0 // board was empty before play

	// Play each card sequentially
	for playIdx, card := range cards {
		

		// Put card on board
		gs.Player[player].Board = append(gs.Player[player].Board, card)
		anims = append(anims, Event{
			Type:   "card_played",
			CardID: card.ID,
			Player: player,
			Detail: card.Name(),
		})

		// Emit EventCardPlayed
		cardPlayedEv := Event{
			Type:    EventCardPlayed,
			Player:  player,
			CardID:  card.ID,
			Detail:  card.Name(),
			Payload: map[string]any{"play_index": playIdx, "hand_play_len": len(cards)},
		}
		anims = append(anims, cardPlayedEv)

		// Only the played card reacts to EventCardPlayed (fixes double scoring)
		playedRef := CardRef{Player: player, Index: len(gs.Player[player].Board) - 1, InHand: false}
		anims = append(anims, runCardTriggers(gs, cardPlayedEv, []CardRef{playedRef}, 0, map[GameEvent]bool{EventCardPlayed: true})...)

		// Emit opponent_card_played (all opponent cards can react)
		oppPlayer := 1 - player
		oppPlayedEv := Event{
			Type:    EventOpponentCardPlayed,
			Player:  oppPlayer,
			CardID:  card.ID,
			Detail:  card.Name(),
			Payload: map[string]any{"color": card.Color, "key": card.Key, "play_index": playIdx, "hand_play_len": len(cards)},
		}
		anims = append(anims, oppPlayedEv)
		anims = append(anims, runCardTriggers(gs, oppPlayedEv, collectPlayerCards(gs, oppPlayer), 0, map[GameEvent]bool{EventOpponentCardPlayed: true})...)

		// Move to discard
		if len(gs.Player[player].Board) > 0 {
			boardIdx := len(gs.Player[player].Board) - 1
			if gs.Player[player].Board[boardIdx].ID == card.ID {
				discarded := gs.RemoveFromBoard(player, boardIdx)
				gs.Discard = append(gs.Discard, discarded.Key)
				anims = append(anims, Event{
					Type:   "card_discarded",
					CardID: discarded.ID,
					Player: player,
					Detail: discarded.Name(),
				})
				if discarded.Duration > 0 {
					RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventCardPlayed)
					RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventTurnEnd)
					RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventDiscard)
					RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventOpponentCardPlayed)
					RegisterGhost(gs, discarded.Key, player, discarded.Duration, EventTurnStart)
				}
			}
		}
	}

	gs.CurrentHandPlay = nil

	// Remove played cards from hand (they were moved to board then discard)
	playedIDs := make(map[string]bool, len(cards))
	for _, c := range cards {
		playedIDs[c.ID] = true
	}
	fmt.Printf("DEBUG stepPlay: hand before removal=%v\n", func() []string { r:=make([]string,len(gs.Player[player].Hand)); for _,c:=range gs.Player[player].Hand {r=append(r,c.Key)}; return r }())
	newHand := make([]CardInstance, 0, len(gs.Player[player].Hand))
	for _, c := range gs.Player[player].Hand {
		if !playedIDs[c.ID] {
			newHand = append(newHand, c)
		} else {
			fmt.Printf("DEBUG stepPlay: removing card ID=%s (%s)\n", c.ID, c.Key)
		}
	}
	fmt.Printf("DEBUG stepPlay: hand after removal=%v\n", func() []string { r:=make([]string,len(newHand)); for _,c:=range newHand {r=append(r,c.Key)}; return r }())
	gs.Player[player].Hand = newHand

	return anims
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
