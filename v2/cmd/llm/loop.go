package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// pollInterval is how long we wait between polls when it's not our turn.
// Tight polling would hammer the server; 50ms is short enough to feel
// responsive but light enough to leave CPU for the other player's loop.
const pollInterval = 50 * time.Millisecond

// Play runs one game to completion. It polls state, asks the provider for a
// decision, posts the action, and repeats. Every decision is written to the
// log writer as a JSON line so the trace can be replayed or analyzed.
//
// playerIdx is which player this loop controls (0 or 1). The loop only acts
// when view.CurrentTurn == playerIdx; otherwise it polls until it is.
//
// maxTurns is a safety net — counts the number of polls, not just actions.
// A real game ends in ~10-30 turns, so 200-500 polls is a generous cap that
// still catches infinite loops quickly.
//
// When two Play() loops run concurrently (one per player), they can race:
// both see it's their turn, both decide, both post. The losing action gets
// a NotYourTurn error (HTTP 409) from the server. We treat that as "wait and
// retry" rather than fatal — the next poll will see the correct turn.
func Play(ctx context.Context, c *Client, gameID string, playerIdx int, p DecisionProvider, log io.Writer, maxTurns int) error {
	for turn := 0; turn < maxTurns; turn++ {
		view, _, err := c.State(gameID, playerIdx)
		if err != nil {
			return fmt.Errorf("turn %d: state: %w", turn, err)
		}

		if view.Phase == "game_over" {
			fmt.Fprintf(log, `{"event":"game_over","turn":%d,"winner":%d}`+"\n", view.Turn, view.Winner)
			return nil
		}

		// Only act on your own turn. Poll until it's our turn, with a
		// small delay so we don't spin at 100% CPU when idle.
		if view.CurrentTurn != playerIdx {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pollInterval):
			}
			continue
		}

		decision, err := p.Decide(ctx, view)
		if err != nil {
			return fmt.Errorf("turn %d: decide: %w", turn, err)
		}

		// Log the decision before acting. If the action fails server-side,
		// the next state poll will reflect that — easier to debug than
		// logging after success.
		if err := logDecision(log, view, decision); err != nil {
			return fmt.Errorf("turn %d: log: %w", turn, err)
		}

		if _, err := c.Action(gameID, decision); err != nil {
			// Tolerable race: another player's loop acted first. The
			// server returns a typed error (HTTP 409) so we can detect
			// it without scanning the error message.
			if errors.Is(err, ErrNotYourTurn) {
				continue
			}
			return fmt.Errorf("turn %d: action: %w", turn, err)
		}
	}
	return fmt.Errorf("game did not terminate in %d polls", maxTurns)
}

// logDecision writes one JSONL line summarizing the state and the decision.
// Downstream tooling (replay, training) reads this format.
func logDecision(w io.Writer, view StateView, d Decision) error {
	entry := struct {
		Event    string    `json:"event"`
		State    StateView `json:"state"`
		Decision Decision  `json:"decision"`
	}{
		Event:    "decision",
		State:    view,
		Decision: d,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}