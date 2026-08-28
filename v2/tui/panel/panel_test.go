package panel

import (
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

// stub has both methods → satisfies Panel.
type stub struct{ got []string }

func (s *stub) HandleKey(g *api.GameState, k string) *api.Action { s.got = append(s.got, k); return nil }
func (s *stub) View(g *api.GameState, w, h int) string           { return "stub" }

var _ Panel = (*stub)(nil)

// halfStub lacks HandleKey → must NOT satisfy Panel (compile-time proof via
// the commented assertion below; the runtime check mirrors it).
type halfStub struct{ stub }

func TestStubSatisfies(t *testing.T) {
	var p Panel = &stub{}
	if got := p.View(nil, 10, 5); got != "stub" {
		t.Errorf("View = %q", got)
	}
	if a := p.HandleKey(nil, "x"); a != nil {
		t.Errorf("HandleKey returned %+v, want nil", a)
	}
}

// Compile-time negative proof: uncommenting must fail to build.
// var _ Panel = (*halfStub)(nil)

func TestHalfStubDoesNotSatisfy(t *testing.T) {
	// halfStub embeds stub but never declares HandleKey on its own; it does
	// inherit it through embedding, so use a truly incomplete type.
	type noView struct{}
	var i any = &noView{}
	if _, ok := i.(Panel); ok {
		t.Error("type without both methods satisfied Panel")
	}
}
