package game

import "math/rand/v2"

// Deck is a draw pile. Stores card keys, not full card data.
// Replay determinism: the deck order is set at game creation time
// and stored in the action log. Shuffle uses a seed derived from
// the game ID so replay always produces the same order.
type Deck struct {
	remaining []string
	drawn     []string
}

// NewDeck creates a deck from a list of card keys.
// Does NOT shuffle — call Shuffle(seed) for randomness.
func NewDeck(keys []string) *Deck {
	d := &Deck{
		remaining: make([]string, len(keys)),
		drawn:     make([]string, 0),
	}
	copy(d.remaining, keys)
	return d
}

// Draw removes and returns the top card. Returns false if empty.
func (d *Deck) Draw() (string, bool) {
	if len(d.remaining) == 0 {
		return "", false
	}
	key := d.remaining[0]
	d.remaining = d.remaining[1:]
	d.drawn = append(d.drawn, key)
	return key, true
}

// CanDraw returns true if cards remain.
func (d *Deck) CanDraw() bool {
	return len(d.remaining) > 0
}

// Remaining returns the count of cards left.
func (d *Deck) Remaining() int {
	return len(d.remaining)
}

// Total returns the total cards in the deck (remaining + drawn).
func (d *Deck) Total() int {
	return len(d.remaining) + len(d.drawn)
}

// Shuffle randomizes the remaining cards using a deterministic seed.
// Same seed → same order. Use the game ID as the seed.
func (d *Deck) Shuffle(seed int64) {
	rng := rand.New(rand.NewPCG(uint64(seed), 0))
	rng.Shuffle(len(d.remaining), func(i, j int) {
		d.remaining[i], d.remaining[j] = d.remaining[j], d.remaining[i]
	})
}

// Clone returns a deep copy.
func (d *Deck) Clone() *Deck {
	c := &Deck{
		remaining: make([]string, len(d.remaining)),
		drawn:     make([]string, len(d.drawn)),
	}
	copy(c.remaining, d.remaining)
	copy(c.drawn, d.drawn)
	return c
}