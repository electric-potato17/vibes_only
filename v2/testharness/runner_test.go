package testharness

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/phil/cardgame/v2/game"
)

// TestCheckGameOver_TableDriven covers the pure checkGameOver helper. It was
// extracted into its own function specifically so it could be unit-tested
// without an HTTP server — every test case here is a StateView-shaped input
// plus a freshly allocated *GameResult, no I/O.
func TestCheckGameOver_TableDriven(t *testing.T) {
	tests := []struct {
		name      string
		view      StateView
		wantDone  bool
		wantTurns int
		wantWin   int
		wantP0    int
		wantP1    int
	}{
		{
			name:     "planning phase is not game over",
			view:     StateView{Phase: "planning", Turn: 5, Winner: -1},
			wantDone: false,
		},
		{
			name:     "executing phase is not game over",
			view:     StateView{Phase: "executing", Turn: 5, Winner: -1},
			wantDone: false,
		},
		{
			name: "player 0 wins at threshold",
			view: StateView{
				Phase:    "game_over",
				Turn:     12,
				Winner:   0,
				You:      SideView{Score: 22},
				Opponent: SideView{Score: 14},
			},
			wantDone:  true,
			wantTurns: 12,
			wantWin:   0,
			wantP0:    22,
			wantP1:    14,
		},
		{
			name: "player 1 wins by deck exhaustion",
			view: StateView{
				Phase:    "game_over",
				Turn:     47,
				Winner:   1,
				You:      SideView{Score: 9},
				Opponent: SideView{Score: 18},
			},
			wantDone:  true,
			wantTurns: 47,
			wantWin:   1,
			wantP0:    9,
			wantP1:    18,
		},
		{
			name: "no winner yet (winner = -1) but phase game_over still counts",
			view: StateView{
				Phase:    "game_over",
				Turn:     3,
				Winner:   -1,
				You:      SideView{Score: 0},
				Opponent: SideView{Score: 0},
			},
			wantDone:  true,
			wantTurns: 3,
			wantWin:   -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &GameResult{}
			done := checkGameOver(result, tt.view, nil)

			if done != tt.wantDone {
				t.Errorf("checkGameOver done = %v, want %v", done, tt.wantDone)
			}
			if !tt.wantDone {
				// When not done, result should be untouched.
				if result.Winner != 0 || result.Turns != 0 {
					t.Errorf("result mutated when not done: %+v", result)
				}
				return
			}
			if result.Winner != tt.wantWin {
				t.Errorf("Winner = %d, want %d", result.Winner, tt.wantWin)
			}
			if result.Turns != tt.wantTurns {
				t.Errorf("Turns = %d, want %d", result.Turns, tt.wantTurns)
			}
			if result.FinalScores[0] != tt.wantP0 || result.FinalScores[1] != tt.wantP1 {
				t.Errorf("FinalScores = %v, want [%d,%d]", result.FinalScores, tt.wantP0, tt.wantP1)
			}
			if result.FinalState.Phase != "game_over" {
				t.Errorf("FinalState.Phase = %q, want %q", result.FinalState.Phase, "game_over")
			}
		})
	}
}

// TestCheckGameOver_LogsGameOver verifies the optional log writer is called
// when the game ends. The runner has no other observable side-effect from
// game-over detection — the loop just exits — so the log line is the only
// way a caller can see the termination happened if they don't inspect result.
func TestCheckGameOver_LogsGameOver(t *testing.T) {
	result := &GameResult{}
	view := StateView{Phase: "game_over", Turn: 7, Winner: 0}

	var buf bytes.Buffer
	done := checkGameOver(result, view, &buf)
	if !done {
		t.Fatal("checkGameOver should have returned true")
	}
	if buf.Len() == 0 {
		t.Fatal("expected log output, got none")
	}

	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("log line is not JSON: %v: %q", err, buf.String())
	}
	if entry["event"] != "game_over" {
		t.Errorf(`log event = %v, want "game_over"`, entry["event"])
	}
	// JSON numbers decode to float64.
	if int(entry["turn"].(float64)) != 7 {
		t.Errorf("log turn = %v, want 7", entry["turn"])
	}
	if int(entry["winner"].(float64)) != 0 {
		t.Errorf("log winner = %v, want 0", entry["winner"])
	}
}

// fakeServer is a minimal stand-in for the real API: it tracks how many
// times /action was hit, so the runner test can prove it stops sending
// actions once the game is reported as over.
type fakeServer struct {
	actions int64
	state   game.GameState
	phase   string
}

func (f *fakeServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/games/test-game/state", func(w http.ResponseWriter, r *http.Request) {
		// Body shape matches what the real /state endpoint returns.
		resp := map[string]any{
			"state": map[string]any{
				"phase":          f.phase,
				"turn":           f.state.Turn,
				"current_turn":   f.state.CurrentTurn,
				"deck_remaining": 10,
				"winner":         f.state.Winner,
				"player": []map[string]any{
					{"hand": []map[string]any{}, "board": []map[string]any{}, "score": 0, "plays_used": 0, "max_plays": 3},
					{"hand": []map[string]any{}, "board": []map[string]any{}, "score": 0, "plays_used": 0, "max_plays": 3},
				},
			},
			"events": []game.Event{},
			"seq":    0,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/api/games/test-game/action", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&f.actions, 1)
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"state":{},"events":[],"seq":0}`))
	})
	return mux
}

// TestRunner_TerminatesOnGameOver proves the runner's game-over fix end-to-end:
// when the fake server reports phase=game_over on the SECOND state fetch
// (after player 1's last turn), the runner must NOT post a follow-up action.
// Before the checkGameOver refactor, this loop sent a fourth action that the
// real server rejected with 500 ("game is over").
func TestRunner_TerminatesOnGameOver(t *testing.T) {
	// Two state fetches: first reports player 0's turn (so the runner will
	// then fetch again for player 1), second reports game_over.
	var fetches int64
	mux := http.NewServeMux()
	mux.HandleFunc("/api/games/test-game/state", func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt64(&fetches, 1)
		phase := "planning"
		cur := 0
		if n >= 2 {
			phase = "game_over"
		}
		resp := map[string]any{
			"state": map[string]any{
				"phase":          phase,
				"turn":           5,
				"current_turn":   cur,
				"deck_remaining": 0,
				"winner":         0,
				"player": []map[string]any{
					{"hand": []map[string]any{}, "board": []map[string]any{}, "score": 21, "plays_used": 0, "max_plays": 3},
					{"hand": []map[string]any{}, "board": []map[string]any{}, "score": 10, "plays_used": 0, "max_plays": 3},
				},
			},
			"events": []game.Event{},
			"seq":    0,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	var actions int64
	mux.HandleFunc("/api/games/test-game/action", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&actions, 1)
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"state":{},"events":[],"seq":0}`))
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()

	runner := NewGameRunner(ts.URL)
	prov0 := NewStubProvider(1)
	prov1 := NewStubProvider(2)

	result, err := runner.Run(context.Background(), "test-game", prov0, prov1, nil)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if result.Winner != 0 {
		t.Errorf("Winner = %d, want 0", result.Winner)
	}
	if result.FinalScores[0] != 21 || result.FinalScores[1] != 10 {
		t.Errorf("FinalScores = %v, want [21,10]", result.FinalScores)
	}
	// Critical assertion: the game-over fix means no action was sent
	// after the runner saw phase=game_over.
	if got := atomic.LoadInt64(&actions); got > 1 {
		t.Errorf("runner posted %d actions after game was over; want ≤1", got)
	}
}

// TestRunner_GameOverOnFirstFetch is the simpler case: game ends immediately,
// before either player acts. Runner should stop after the first state fetch.
func TestRunner_GameOverOnFirstFetch(t *testing.T) {
	var actions int64
	mux := http.NewServeMux()
	mux.HandleFunc("/api/games/test-game/state", func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"state": map[string]any{
				"phase":          "game_over",
				"turn":           1,
				"current_turn":   0,
				"deck_remaining": 0,
				"winner":         1,
				"player": []map[string]any{
					{"hand": []map[string]any{}, "board": []map[string]any{}, "score": 0, "plays_used": 0, "max_plays": 3},
					{"hand": []map[string]any{}, "board": []map[string]any{}, "score": 20, "plays_used": 0, "max_plays": 3},
				},
			},
			"events": []game.Event{},
			"seq":    0,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/api/games/test-game/action", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&actions, 1)
		w.WriteHeader(http.StatusOK)
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()

	runner := NewGameRunner(ts.URL)
	result, err := runner.Run(context.Background(), "test-game", NewStubProvider(1), NewStubProvider(2), nil)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if result.Winner != 1 {
		t.Errorf("Winner = %d, want 1", result.Winner)
	}
	if got := atomic.LoadInt64(&actions); got != 0 {
		t.Errorf("posted %d actions when game was over from turn 0; want 0", got)
	}
}
