package game

import "strconv"

// EffectFunc executes a card effect. It receives the full game state
// and a reference to the source card. It mutates state directly
// and returns animation events for the UI.
type EffectFunc func(s *GameState, ref CardRef) []Event

// effectRegistry maps effect names to implementations.
var effectRegistry = map[string]EffectFunc{
	"score": effectScore,
}

// ResolveEffect looks up and executes an effect by name.
// Returns nil if the effect is unknown or the ref is out of bounds.
func ResolveEffect(name string, s *GameState, ref CardRef) []Event {
	fn, ok := effectRegistry[name]
	if !ok {
		return nil
	}
	// Bounds check: the board may have changed since the ref was created
	if ref.Player < 0 || ref.Player > 1 ||
		ref.Index < 0 || ref.Index >= len(s.Player[ref.Player].Board) {
		return nil
	}
	return fn(s, ref)
}

// ── Effect Implementations ────────────────────────────────────────────────────

// effectScore adds the card's attack to the owner's attack total.
// The temp bonus is consumed after scoring.
func effectScore(s *GameState, ref CardRef) []Event {
	card := &s.Player[ref.Player].Board[ref.Index]
	atk := card.Attack()
	s.Player[ref.Player].AttackTotal += atk

	evts := []Event{
		{Type: EvtCardScored, CardID: card.ID, Player: ref.Player, Detail: strconv.Itoa(atk)},
		{Type: EvtCardShake, CardID: card.ID, Player: ref.Player},
		{Type: EvtAttackUpdate, Player: ref.Player, Detail: strconv.Itoa(s.Player[ref.Player].AttackTotal)},
	}

	card.TmpAttack = 0 // consumed
	return evts
}