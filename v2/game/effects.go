package game

// EffectFunc executes a card effect. It receives the full game state
// and a reference to the source card. It mutates state directly
// and returns animation events for the UI.
type EffectFunc func(s *GameState, ref CardRef) []Event

// effectRegistry maps effect names to implementations.
var effectRegistry = map[string]EffectFunc{
	"score": effectScore,
}

// ResolveEffect looks up and executes an effect by name.
func ResolveEffect(name string, s *GameState, ref CardRef) []Event {
	fn, ok := effectRegistry[name]
	if !ok {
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
		{Type: EvtCardScored, CardID: card.ID, Player: ref.Player, Detail: itoa(atk)},
		{Type: EvtCardShake, CardID: card.ID, Player: ref.Player},
		{Type: EvtAttackUpdate, Player: ref.Player, Detail: itoa(s.Player[ref.Player].AttackTotal)},
	}

	card.TmpAttack = 0 // consumed
	return evts
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}