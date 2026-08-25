package game

import "strings"

// GameConfig holds all tunable game parameters.
// Load once at startup; pass to NewGameWithConfig for custom rules.
type GameConfig struct {
	ScoreThreshold  int // win condition
	MaxBoardSize    int // max cards on board
	StartingHand    int // initial cards drawn
	DrawPerTurn     int // cards drawn at turn end
	MaxPlayPerTurn  int // max cards per play_hand
	MaxChainDepth   int // chain trigger recursion cap
}

// DefaultConfig returns the standard ruleset.
func DefaultConfig() GameConfig {
	return GameConfig{
		ScoreThreshold: 20,
		MaxBoardSize:   10,
		StartingHand:   10,
		DrawPerTurn:    3,
		MaxPlayPerTurn: 5,
		MaxChainDepth:  8,
	}
}

func joinDeckKeys(keys []string) string {
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(k)
	}
	return b.String()
}