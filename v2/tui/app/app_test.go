package app

import (
	"errors"
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

func errStr(s string) error { return errors.New(s) }

// TestRefreshNilStateNoPanic: the stacktrace fix — a payload without a world
// (transient error / empty body) must never swap app.world to nil and
// deref-panic on the next line.
func TestRefreshNilStateNoPanic(t *testing.T) {
	a := NewApp(nil, 0) // offline: client only used inside cmds
	a.GameID = "g1"
	a.mode = "game"
	a.started = false

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("refresh with nil State panicked: %v", r)
		}
	}()
	a.refresh(&api.ReplayResp{State: nil, Events: nil}, nil)

	if a.world != nil {
		t.Errorf("world = %+v, want nil (payload had no state)", a.world)
	}
	if a.started {
		t.Error("started = true, want false (no world merged)")
	}
}

// TestRefreshMergesState: a real payload replaces world + events and arms the
// anim births.
func TestRefreshMergesState(t *testing.T) {
	a := NewApp(nil, 0)
	a.GameID = "g1"
	a.mode = "game"
	a.started = false

	state := &api.GameState{Phase: "play", CurrentTurn: 0, Turn: 2}
	a.refresh(&api.ReplayResp{State: state, Events: []api.Event{{Type: "card_drawn", Player: 0, Detail: "Knight"}}}, nil)

	if a.world != state {
		t.Errorf("world not replaced, got %+v", a.world)
	}
	if !a.started {
		t.Error("started = false after real merge")
	}
	if len(a.events) != 1 {
		t.Errorf("events = %d, want 1", len(a.events))
	}
}

// TestRefreshSuppressedError: transient server errors (not your turn / game
// over / invalid action) must not toast.
func TestRefreshSuppressedError(t *testing.T) {
	a := NewApp(nil, 0)
	a.refresh(nil, errStr("invalid action: not your turn"))
	if a.toast != "" {
		t.Errorf("toast = %q, want suppressed", a.toast)
	}
	a.refresh(nil, errStr("server exploded"))
	if a.toast == "" {
		t.Error("unsuppressed error should toast")
	}
}