// Package game contains the pure game engine.
// It has no dependencies on databases, HTTP, or UI.
// The engine is a function: (state, action) → (newState, events).
// Replay is: start from initial state, apply each action in order.
package game

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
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
// Used by the UI to "catch up" on animations since last poll.
// Actions before fromSeq are applied silently (no events returned).
func ReplayFrom(initial *GameState, actions []Action, fromSeq int) (*GameState, []Event) {
	state := initial
	var allEvents []Event

	for i, a := range actions {
		var events []Event
		state, events = ApplyAction(state, a)
		if i >= fromSeq {
			allEvents = append(allEvents, events...)
		}
	}

	return state, allEvents
}

// ApplyAction applies a single action to the game state.
// Returns the new state and any animation events produced.
// Silently rejects actions that are invalid (returns unchanged state, no events).
func ApplyAction(state *GameState, action Action) (*GameState, []Event) {
	// Clone state so the caller's copy is not mutated.
	state = state.Clone()

	// Validate player index
	if action.Player < 0 || action.Player > 1 {
		return state, nil
	}

	// Reject actions after game over
	if state.Phase == PhaseGameOver {
		return state, nil
	}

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

// ── Validation errors ─────────────────────────────────────────────────────────

var (
	ErrInvalidHandIndex = errors.New("invalid hand index")
	ErrNoPlaysLeft      = errors.New("no plays left this turn")
	ErrBoardFull        = errors.New("board is full")
	ErrNotYourTurn      = errors.New("not your turn")
	ErrGameOver         = errors.New("game is over")
)

// ValidateAction checks whether an action is legal against the current state.
// Returns nil if legal, or an error describing why it is not.
func ValidateAction(state *GameState, action Action) error {
	if state.Phase == PhaseGameOver {
		return ErrGameOver
	}

	if action.Player < 0 || action.Player > 1 {
		return fmt.Errorf("invalid player index: %d", action.Player)
	}

	switch action.Type {
	case ActionPlayCard:
		return validatePlayCard(state, action)
	case ActionEndTurn:
		if action.Player != state.CurrentTurn {
			return ErrNotYourTurn
		}
		return nil
	default:
		return fmt.Errorf("unknown action type: %s", action.Type)
	}
}

func validatePlayCard(s *GameState, a Action) error {
	side := &s.Player[a.Player]

	cardIndex, ok := intFromPayload(a.Payload, "hand_index")
	if !ok {
		return fmt.Errorf("hand_index is required")
	}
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

// ── Action Implementations ────────────────────────────────────────────────────

func applyPlayCard(s *GameState, a Action) (*GameState, []Event) {
	if err := validatePlayCard(s, a); err != nil {
		return s, nil
	}

	cardIndex, _ := intFromPayload(a.Payload, "hand_index")
	side := &s.Player[a.Player]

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
			ref := CardRef{Player: p, Index: i}
			for _, effectName := range side.Board[i].CardEffects() {
				evts := ResolveEffect(effectName, s, ref)
				events = append(events, evts...)
			}
		}
	}

	// 2. Check win condition
	// Both players at threshold: higher attack wins. Tie goes to player 1.
	// (Player 0 has first-move advantage, so tie-breaking favors player 1.)
	p0win := s.Player[0].AttackTotal >= winThreshold
	p1win := s.Player[1].AttackTotal >= winThreshold

	if p0win || p1win {
		s.Phase = PhaseGameOver
		switch {
		case p0win && p1win:
			if s.Player[0].AttackTotal > s.Player[1].AttackTotal {
				s.Winner = 0
			} else {
				s.Winner = 1
			}
		case p0win:
			s.Winner = 0
		default:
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
	for p := 0; p < 2; p++ {
		drawn := s.DrawCards(p, drawPerTurnCt)
		for _, card := range s.Player[p].Hand[len(s.Player[p].Hand)-drawn:] {
			events = append(events, Event{
				Type: EvtCardDrawn, CardID: card.ID, Player: p,
				Detail: card.Name(),
			})
		}
	}

	// 5. Reset plays and flip turn
	s.ResetPlays()
	s.Turn++
	s.FlipTurn()

	events = append(events, Event{Type: EvtTurnEnd, Detail: strconv.Itoa(s.Turn)})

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