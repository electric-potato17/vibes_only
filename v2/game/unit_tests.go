package game

import (
	"errors"
	"testing"
)

// TestValidateEvent_TableDriven tests the ValidateEvent function with various inputs.
func TestValidateEvent_TableDriven(t *testing.T) {
	tests := []struct {
		name    string
		state   *GameState
		ev      Event
		wantErr bool
		errType error
	}{
		{
			name: "valid play_hand",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{{Key: "farmer", Duration: 3}}},
					{Hand: []CardInstance{{Key: "knight", Duration: 1}}},
				},
			},
			ev:      Event{Player: 0, Type: EventPlayHand, Payload: map[string]any{"hand_indices": []int{0}}},
			wantErr: false,
		},
		{
			name: "valid end_turn",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
			},
			ev:      Event{Player: 0, Type: EventTurnEnd, Payload: nil},
			wantErr: false,
		},
		{
			name: "valid discard_hand_card",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{{Key: "farmer", Duration: 3}}},
				},
			},
			ev:      Event{Player: 0, Type: EventDiscard, Payload: map[string]any{"hand_index": 0}},
			wantErr: false,
		},
		{
			name:    "invalid player index",
			state:   &GameState{Phase: PhasePlanning, CurrentTurn: 0},
			ev:      Event{Player: 2, Type: EventTurnEnd},
			wantErr: true,
		},
		{
			name:    "not your turn - play_hand",
			state:   &GameState{Phase: PhasePlanning, CurrentTurn: 1},
			ev:      Event{Player: 0, Type: EventPlayHand, Payload: map[string]any{"hand_indices": []int{0}}},
			wantErr: true,
			errType: ErrNotYourTurn,
		},
		{
			name:    "not your turn - end_turn",
			state:   &GameState{Phase: PhasePlanning, CurrentTurn: 1},
			ev:      Event{Player: 0, Type: EventTurnEnd},
			wantErr: true,
			errType: ErrNotYourTurn,
		},
		{
			name:    "not your turn - discard",
			state:   &GameState{Phase: PhasePlanning, CurrentTurn: 1},
			ev:      Event{Player: 0, Type: EventDiscard, Payload: map[string]any{"hand_index": 0}},
			wantErr: true,
			errType: ErrNotYourTurn,
		},
		{
			name:    "game over - any event",
			state:   &GameState{Phase: PhaseGameOver, CurrentTurn: 0},
			ev:      Event{Player: 0, Type: EventTurnEnd},
			wantErr: true,
			errType: ErrGameOver,
		},
		{
			name: "invalid hand index - play_hand",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{{Key: "farmer"}}},
				},
			},
			ev:      Event{Player: 0, Type: EventPlayHand, Payload: map[string]any{"hand_indices": []int{5}}},
			wantErr: true,
			errType: ErrInvalidHandIndex,
		},
		{
			name: "too many cards - play_hand",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{{Key: "farmer"}, {Key: "knight"}, {Key: "farmer"}, {Key: "knight"}, {Key: "farmer"}, {Key: "knight"}}},
				},
			},
			ev:      Event{Player: 0, Type: EventPlayHand, Payload: map[string]any{"hand_indices": []int{0, 1, 2, 3, 4, 5}}},
			wantErr: true,
			errType: ErrTooManyCards,
		},
		{
			name: "hand empty - discard",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{}},
				},
			},
			ev:      Event{Player: 0, Type: EventDiscard, Payload: map[string]any{"hand_index": 0}},
			wantErr: true,
			errType: ErrHandEmpty,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateEvent(tt.state, tt.ev)
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got nil")
				} else if tt.errType != nil && !errors.Is(err, tt.errType) {
					t.Errorf("expected error %v, got %v", tt.errType, err)
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			}
		})
	}
}
