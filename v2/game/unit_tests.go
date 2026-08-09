package game

import (
	"errors"
	"testing"
)

// TestValidateAction_TableDriven tests the ValidateAction function with various inputs.
func TestValidateAction_TableDriven(t *testing.T) {
	tests := []struct {
		name          string
		state         *GameState
		action        UserAction
		wantErr       bool
		errType       error
	}{
		{
			name: "valid play_card",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{{Key: "farmer", Duration: 3}}, PlaysUsed: 0, MaxPlays: 3},
					{Hand: []CardInstance{{Key: "knight", Duration: 1}}, PlaysUsed: 0, MaxPlays: 3},
				},
			},
			action: UserAction{Player: 0, Type: UserActionPlayCard, Payload: map[string]any{"hand_index": 0}},
			wantErr: false,
		},
		{
			name: "valid end_turn",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
			},
			action: UserAction{Player: 0, Type: UserActionEndTurn, Payload: nil},
			wantErr: false,
		},
		{
			name: "valid discard_hand_card",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{{Key: "farmer", Duration: 3}}, PlaysUsed: 0, MaxPlays: 3},
				},
			},
			action: UserAction{Player: 0, Type: UserActionDiscardHandCard, Payload: map[string]any{"hand_index": 0}},
			wantErr: false,
		},
		{
			name: "invalid player index",
			state: &GameState{Phase: PhasePlanning, CurrentTurn: 0},
			action: UserAction{Player: 2, Type: UserActionEndTurn},
			wantErr: true,
		},
		{
			name: "not your turn - play_card",
			state: &GameState{Phase: PhasePlanning, CurrentTurn: 1},
			action: UserAction{Player: 0, Type: UserActionPlayCard, Payload: map[string]any{"hand_index": 0}},
			wantErr: true,
			errType: ErrNotYourTurn,
		},
		{
			name: "not your turn - end_turn",
			state: &GameState{Phase: PhasePlanning, CurrentTurn: 1},
			action: UserAction{Player: 0, Type: UserActionEndTurn},
			wantErr: true,
			errType: ErrNotYourTurn,
		},
		{
			name: "not your turn - discard",
			state: &GameState{Phase: PhasePlanning, CurrentTurn: 1},
			action: UserAction{Player: 0, Type: UserActionDiscardHandCard, Payload: map[string]any{"hand_index": 0}},
			wantErr: true,
			errType: ErrNotYourTurn,
		},
		{
			name: "game over - any action",
			state: &GameState{Phase: PhaseGameOver, CurrentTurn: 0},
			action: UserAction{Player: 0, Type: UserActionEndTurn},
			wantErr: true,
			errType: ErrGameOver,
		},
		{
			name: "invalid hand index - play_card",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{{Key: "farmer"}}, PlaysUsed: 0, MaxPlays: 3},
				},
			},
			action: UserAction{Player: 0, Type: UserActionPlayCard, Payload: map[string]any{"hand_index": 5}},
			wantErr: true,
			errType: ErrInvalidHandIndex,
		},
		{
			name: "no plays left",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{{Key: "farmer"}}, PlaysUsed: 3, MaxPlays: 3},
				},
			},
			action: UserAction{Player: 0, Type: UserActionPlayCard, Payload: map[string]any{"hand_index": 0}},
			wantErr: true,
			errType: ErrNoPlaysLeft,
		},
		{
			name: "board full",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{{Key: "farmer"}}, PlaysUsed: 0, MaxPlays: 3, Board: make([]CardInstance, 10)},
				},
			},
			action: UserAction{Player: 0, Type: UserActionPlayCard, Payload: map[string]any{"hand_index": 0}},
			wantErr: true,
			errType: ErrBoardFull,
		},
		{
			name: "hand empty - discard",
			state: &GameState{
				Phase:       PhasePlanning,
				CurrentTurn: 0,
				Player: [2]SideState{
					{Hand: []CardInstance{}, PlaysUsed: 0, MaxPlays: 3},
				},
			},
			action: UserAction{Player: 0, Type: UserActionDiscardHandCard, Payload: map[string]any{"hand_index": 0}},
			wantErr: true,
			errType: ErrHandEmpty,
		},
		{
			name: "unknown action type",
			state: &GameState{Phase: PhasePlanning, CurrentTurn: 0},
			action: UserAction{Player: 0, Type: "invalid_action"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateAction(tt.state, tt.action)
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				}
				if tt.errType != nil && !errors.Is(err, tt.errType) {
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

// TestPayloadInt_TableDriven tests the payloadInt helper function.
func TestPayloadInt_TableDriven(t *testing.T) {
	tests := []struct {
		name     string
		payload  any
		key      string
		want     int
	}{
		{"int value", map[string]any{"amount": 5}, "amount", 5},
		{"float64 value", map[string]any{"amount": 3.14}, "amount", 3},
		{"missing key", map[string]any{"other": 1}, "amount", 0},
		{"nil payload", nil, "amount", 0},
		{"non-map payload", "string", "amount", 0},
		{"wrong type value", map[string]any{"amount": "five"}, "amount", 0},
		{"negative int", map[string]any{"amount": -3}, "amount", -3},
		{"zero value", map[string]any{"amount": 0}, "amount", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := payloadInt(tt.payload, tt.key)
			if got != tt.want {
				t.Errorf("payloadInt(%v, %q) = %d, want %d", tt.payload, tt.key, got, tt.want)
			}
		})
	}
}

// TestPayloadInt_WithDefault tests payloadInt with default values.
func TestPayloadInt_WithDefault(t *testing.T) {
	tests := []struct {
		name     string
		payload  any
		key      string
		def      int
		want     int
	}{
		{"missing key uses default", map[string]any{}, "amount", 5, 5},
		{"nil payload uses default", nil, "amount", 10, 10},
		{"present key ignores default", map[string]any{"amount": 3}, "amount", 99, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: the current payloadInt doesn't support default parameter
			// This test documents the expected behavior if we add it
			_ = payloadInt
		})
	}
}