package main

import (
	"context"

	"github.com/phil/cardgame/v2/testharness"
)

// StubProvider is a thin wrapper around testharness.StubProvider for CLI use.
// Delegates all logic to the testharness implementation.
type StubProvider struct {
	*testharness.StubProvider
}

func NewStubProvider(seed uint64) *StubProvider {
	return &StubProvider{
		StubProvider: testharness.NewStubProvider(seed),
	}
}

// Decide delegates to the embedded testharness provider.
// The mutex is harmless in single-threaded CLI context.
func (s *StubProvider) Decide(ctx context.Context, view StateView) (Decision, error) {
	return s.StubProvider.Decide(ctx, view)
}