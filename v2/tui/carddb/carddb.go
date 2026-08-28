// Package carddb serves static card metadata from card_data.json — the same
// file the server uses. Pure lookups over a map loaded once at startup; every
// accessor tolerates ANY key with a documented fallback, so render code never
// nil-checks.
package carddb

import (
	"encoding/json"
	"os"
)

// Def is one card's static metadata.
type Def struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Score       int    `json:"score"`
	Color       string `json:"color"`
}

var defs map[string]Def

// icons maps card keys to a small emoji for readable chips. Unknown keys fall
// back to ❓ (Icon). Ported verbatim from legacy tui/api.go.
var icons = map[string]string{
	"farmer": "🌾", "knight": "⚔️", "wizard": "🧙", "dog": "🐶", "pirate": "🏴‍☠️",
	"scientist": "🔬", "cat": "🐱", "bird": "🐦", "fish": "🐟", "tree": "🌳",
	"flower": "🌸", "rock": "🪨", "crystal": "💎", "dragon": "🐉", "goblin": "👺",
}

// Load reads + parses the json into the package singleton. Call once at
// startup; accessors stay panic-free before that (all return fallbacks).
func Load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	d := map[string]Def{}
	if err := json.Unmarshal(data, &d); err != nil {
		return err
	}
	defs = d
	return nil
}

// Name returns the card's display name; unknown key or blank name → k itself.
func Name(k string) string {
	if d, ok := defs[k]; ok && d.Name != "" {
		return d.Name
	}
	return k
}

// Icon returns the card's emoji; unknown key → "❓".
func Icon(k string) string {
	if ic, ok := icons[k]; ok {
		return ic
	}
	return "❓"
}

// ScoreOf returns the card's base score; unknown key → 0.
func ScoreOf(k string) int {
	if d, ok := defs[k]; ok {
		return d.Score
	}
	return 0
}

// ColorOf returns the card's color/faction label; unknown key → "".
func ColorOf(k string) string {
	if d, ok := defs[k]; ok {
		return d.Color
	}
	return ""
}

// Describe returns the full definition; unknown key → zero Def with Name=k,
// so callers always have something to show.
func Describe(k string) Def {
	if d, ok := defs[k]; ok {
		return d
	}
	return Def{Name: k}
}

// KeyByName reverses Name: display name → card key. Used by log/history
// consumers that only have an event's Detail (the engine emits card.Name()).
// Unknown names → "". First match wins; names are unique in card_data.json.
func KeyByName(name string) string {
	for k, d := range defs {
		if d.Name == name {
			return k
		}
	}
	return ""
}
