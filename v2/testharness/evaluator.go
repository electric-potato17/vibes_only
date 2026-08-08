// Package testharness provides evaluators for checking game outcomes.
package testharness

import (
	"context"
	"fmt"
)

// Evaluator checks game results and reports failures.
type Evaluator interface {
	Evaluate(ctx context.Context, result *GameResult) error
}

// EvaluatorFunc is a simple function-based evaluator.
type EvaluatorFunc func(ctx context.Context, result *GameResult) error

func (f EvaluatorFunc) Evaluate(ctx context.Context, result *GameResult) error {
	return f(ctx, result)
}

// CompositeEvaluator runs multiple evaluators and returns the first error.
type CompositeEvaluator []Evaluator

func (c CompositeEvaluator) Evaluate(ctx context.Context, result *GameResult) error {
	for _, e := range c {
		if err := e.Evaluate(ctx, result); err != nil {
			return err
		}
	}
	return nil
}

// ExpectedOutcome describes what we expect from a game.
type ExpectedOutcome struct {
	Winner      int // -1 = any, 0 or 1 = specific player
	MinScore    int
	MaxTurns    int
	MinTurns    int
	CustomCheck func(*GameResult) error
}

// ExpectOutcome creates an evaluator that checks for specific outcomes.
func ExpectOutcome(exp ExpectedOutcome) Evaluator {
	return EvaluatorFunc(func(ctx context.Context, result *GameResult) error {
		if result.Error != nil {
			return result.Error
		}
		if exp.Winner >= 0 && result.Winner != exp.Winner {
			return &EvalError{
				Msg:  "winner mismatch",
				Want: exp.Winner,
				Got:  result.Winner,
			}
		}
		if exp.MinScore > 0 {
			if result.FinalScores[0] < exp.MinScore && result.FinalScores[1] < exp.MinScore {
				return &EvalError{
					Msg:  "min score not reached",
					Want: exp.MinScore,
					Got:  max(result.FinalScores[0], result.FinalScores[1]),
				}
			}
		}
		if exp.MaxTurns > 0 && result.Turns > exp.MaxTurns {
			return &EvalError{
				Msg:  "too many turns",
				Want: exp.MaxTurns,
				Got:  result.Turns,
			}
		}
		if exp.MinTurns > 0 && result.Turns < exp.MinTurns {
			return &EvalError{
				Msg:  "too few turns",
				Want: exp.MinTurns,
				Got:  result.Turns,
			}
		}
		if exp.CustomCheck != nil {
			return exp.CustomCheck(result)
		}
		return nil
	})
}

// EvalError is a structured evaluation error.
type EvalError struct {
	Msg  string
	Want interface{}
	Got  interface{}
}

func (e *EvalError) Error() string {
	return fmt.Sprintf("eval: %s (want %v, got %v)", e.Msg, e.Want, e.Got)
}

// NoError is an evaluator that just checks the game completed without error.
var NoError = EvaluatorFunc(func(ctx context.Context, result *GameResult) error {
	return result.Error
})

// WinnerIs creates an evaluator that expects a specific winner.
func WinnerIs(player int) Evaluator {
	return ExpectOutcome(ExpectedOutcome{Winner: player})
}

// ScoreAtLeast creates an evaluator that expects at least a certain score.
// Winner is set to -1 ("any") — otherwise the default 0 would silently
// require player 0 to win, which is rarely what callers actually want.
func ScoreAtLeast(minScore int) Evaluator {
	return ExpectOutcome(ExpectedOutcome{Winner: -1, MinScore: minScore})
}

// TurnsInRange creates an evaluator that expects turns in a range. Same
// Winner=-1 rationale as ScoreAtLeast.
func TurnsInRange(min, max int) Evaluator {
	return ExpectOutcome(ExpectedOutcome{Winner: -1, MinTurns: min, MaxTurns: max})
}

// CustomCheck creates an evaluator from a custom function.
func CustomCheck(fn func(*GameResult) error) Evaluator {
	return ExpectOutcome(ExpectedOutcome{CustomCheck: fn})
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}