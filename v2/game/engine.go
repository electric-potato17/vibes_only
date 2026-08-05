// Package game contains the pure game engine.
// It has no dependencies on databases, HTTP, or UI.
// The engine is a function: (state, action) → (newState, events).
// Replay is: start from initial state, apply each action in order.
package game

import (
	"fmt"
	"sort"
)

// ── Entry Points ──────────────────────────────────────────────────────────────

// Replay rebuilds the game state by replaying all actions from the log.
// It starts from the initial state and applies every action in order.
// Returns the final state and all events produced.
func Replay(initial *GameState, actions []Action) (*GameState, []Event) {
	state := initial
	var allEvents []Event

	for _, a := range actions {
		var events []Event
		state, events = ApplyAction(state, a)
		allEvents = append(allEvents, events...)
	}

	return state, allEvents
}

// ReplayFrom replays actions starting from a given sequence number.
// This is used by the UI to "catch up" on animations since last poll.
func ReplayFrom(initial *GameState, actions []Action, fromSeq int) (*GameState, []Event) {
	state := initial
	var allEvents []Event

	for i, a := range actions {
		if i < fromSeq {
			// Apply state changes silently (no events returned)
			state, _ = ApplyAction(state, a)
			continue
		}
		var events []Event
		state, events = ApplyAction(state, a)
		allEvents = append(allEvents, events...)
	}

	return state, allEvents
}

// ApplyAction applies a single action to the game state.
// Returns the new state and any animation events produced.
func ApplyAction(state *GameState, action Action) (*GameState, []Event) {
	// Clone state so the caller's copy is not mutated.
	state = state.Clone()

	switch action.Type {
	case ActionPlayCard:
		return applyPlayCard(state, action)
	case ActionEndTurn:
		return applyEndTurn(state, action)
	default:
		return state, nil
	}
}

// ── Action Types ──────────────────────────────────────────────────────────────

type ActionType string

const (
	ActionPlayCard ActionType = "play_card"
	ActionEndTurn  ActionType = "end_turn"
)

// Action is a single entry from the game_log.
type Action struct {
	Seq     int                    `json:"seq"`
	Player  int                    `json:"player"` // 0 or 1
	Type    ActionType             `json:"type"`
	Payload map[string]interface{} `json:"payload"`
}

// ── Action Implementations ────────────────────────────────────────────────────

func applyPlayCard(s *GameState, a Action) (*GameState, []Event) {
	cardIndex, ok := intFromPayload(a.Payload, "hand_index")
	if !ok {
		return s, nil
	}

	side := &s.Player[a.Player]

	// Validate
	if cardIndex < 0 || cardIndex >= len(side.Hand) {
		return s, nil
	}
	if side.PlaysUsed >= side.MaxPlays {
		return s, nil
	}
	if len(side.Board) >= maxBoardSize {
		return s, nil
	}

	// Move card from hand to board
	card := side.Hand[cardIndex]
	side.Hand = append(side.Hand[:cardIndex], side.Hand[cardIndex+1:]...)
	side.Board = append(side.Board, card)
	side.PlaysUsed++

	return s, []Event{
		{Type: EvtCardPlayed, CardID: card.ID, Player: a.Player, Detail: card.Name()},
	}
}

func applyEndTurn(s *GameState, a Action) (*GameState, []Event) {
	var events []Event

	// 1. Resolve effects for each player's board cards
	for p := 0; p < 2; p++ {
		side := &s.Player[p]
		for i := range side.Board {
			card := side.Board[i]
			ref := CardRef{Player: p, Index: i}
			for _, effectName := range card.CardEffects() {
				evts := ResolveEffect(effectName, s, ref)
				events = append(events, evts...)
			}
		}
	}

	// 2. Check win condition
	if s.Player[0].AttackTotal >= winThreshold || s.Player[1].AttackTotal >= winThreshold {
		s.Phase = PhaseGameOver
		if s.Player[0].AttackTotal >= winThreshold {
			s.Winner = 0
		} else {
			s.Winner = 1
		}
		events = append(events, Event{
			Type:   EvtGameOver,
			Detail: fmt.Sprintf("player %d wins with %d attack", s.Winner, s.Player[s.Winner].AttackTotal),
		})
		return s, events
	}

	// 3. Expire cards (decrement duration, remove if ≤ 0)
	for p := 0; p < 2; p++ {
		side := &s.Player[p]
		kept := make([]CardInstance, 0, len(side.Board))
		for _, card := range side.Board {
			card.Duration--
			if card.Duration <= 0 {
				events = append(events, Event{
					Type: EvtCardExpired, CardID: card.ID, Player: p,
					Detail: card.Name(),
				})
			} else {
				kept = append(kept, card)
			}
		}
		side.Board = kept
	}

	// 4. Draw cards
	drawPerTurn := 2
	for p := 0; p < 2; p++ {
		drawn := s.DrawCards(p, drawPerTurn)
		for _, card := range s.Player[p].Hand[len(s.Player[p].Hand)-drawn:] {
			events = append(events, Event{
				Type: EvtCardDrawn, CardID: card.ID, Player: p,
				Detail: card.Name(),
			})
		}
	}

	// 5. Reset plays for next turn
	s.ResetPlays()
	s.Turn++

	events = append(events, Event{Type: EvtTurnEnd, Detail: itoa(s.Turn)})

	return s, events
}

// ── Helpers ───────────────────────────────────────────────────────────────────

const (
	maxBoardSize  = 10
	winThreshold  = 20
	startingHand  = 6
	drawPerTurnCt = 2
)

func intFromPayload(payload map[string]interface{}, key string) (int, bool) {
	v, ok := payload[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	default:
		return 0, false
	}
}

// SortActions sorts actions by sequence number.
func SortActions(actions []Action) {
	sort.Slice(actions, func(i, j int) bool {
		return actions[i].Seq < actions[j].Seq
	})
}