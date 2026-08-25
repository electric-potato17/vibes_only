// Package game contains the pure game engine.
// This file provides a shared deterministic RNG implementation.
package game

// XorShift64 is a fast, deterministic pseudo-random number generator.
// Not cryptographically secure, but suitable for game mechanics.
type XorShift64 struct {
	state uint64
}

// NewXorShift64 creates a new XorShift64 with the given seed.
// Seed 0 is normalized to 1.
func NewXorShift64(seed uint64) *XorShift64 {
	if seed == 0 {
		seed = 1
	}
	return &XorShift64{state: seed}
}

// Next returns the next random uint64.
func (x *XorShift64) Next() uint64 {
	x.state ^= x.state << 13
	x.state ^= x.state >> 7
	x.state ^= x.state << 17
	if x.state == 0 {
		x.state = 1
	}
	return x.state
}

// IntN returns a random int in [0, n).
func (x *XorShift64) IntN(n int) int {
	if n <= 0 {
		return 0
	}
	return int(x.Next() % uint64(n))
}

// Shuffle performs a Fisher-Yates shuffle using the RNG.
func (x *XorShift64) Shuffle(n int, swap func(i, j int)) {
	for i := n - 1; i > 0; i-- {
		j := x.IntN(i + 1)
		swap(i, j)
	}
}

// SimpleHash provides a deterministic hash from string inputs.
// Uses FNV-1a 64-bit. Not cryptographically secure, but deterministic.
// Used for pack opening, merchant visit seeds, etc.
func SimpleHash(inputs ...string) uint64 {
	h := uint64(1469598103934665603) // FNV offset basis
	for _, s := range inputs {
		for i := 0; i < len(s); i++ {
			h ^= uint64(s[i])
			h *= 1099511628211 // FNV prime
		}
	}
	return h
}