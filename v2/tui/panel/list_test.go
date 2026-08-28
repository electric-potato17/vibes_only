package panel

import (
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

// backItem is a ListItem with expandable content AND a BackKey.OnExit.
type backItem struct {
	header  string
	content string
}

func (b backItem) Header() string  { return b.header }
func (b backItem) Content() string { return b.content }
func (b backItem) OnSelect() *api.Action {
	return &api.Action{Type: "select", Payload: map[string]any{}}
}
func (b backItem) OnExit() *api.Action {
	return &api.Action{Type: "exit", Payload: map[string]any{}}
}

// plainItem is a ListItem without BackKey (e.g. a menu preset).
type plainItem struct{ header string }

func (p plainItem) Header() string { return p.header }
func (p plainItem) Content() string {
	return "" // not expandable
}
func (p plainItem) OnSelect() *api.Action { return nil }

func TestListEscCollapsesOpenItem(t *testing.T) {
	l := NewList([]ListItem{
		backItem{header: "svc", content: "detail"},
		plainItem{header: "other"},
	})

	l.HandleKey("right")
	if rows := l.visibleRows(); rows != 3 {
		t.Fatalf("after right rows = %d, want 3 (2 items + 1 content)", rows)
	}

	// esc collapses instead of exiting.
	if a := l.HandleKey("esc"); a != nil {
		t.Errorf("esc on open item: got action %+v, want nil", a)
	}
	if rows := l.visibleRows(); rows != 2 {
		t.Errorf("after esc rows = %d, want 2", rows)
	}
}

func TestListEscAtRootFiresBackKey(t *testing.T) {
	l := NewList([]ListItem{
		backItem{header: "svc", content: "detail"},
	})

	a := l.HandleKey("esc")
	if a == nil || a.Type != "exit" {
		t.Errorf("esc at root: got %+v, want exit action", a)
	}
}

func TestListEscCollapseBeforeExit(t *testing.T) {
	l := NewList([]ListItem{
		backItem{header: "svc", content: "detail"},
	})

	l.HandleKey("right")
	l.HandleKey("esc") // collapse
	if a := l.HandleKey("esc"); a == nil || a.Type != "exit" {
		t.Errorf("second esc at root: got %+v, want exit action", a)
	}
}

func TestListEscAtRootNoBackKey(t *testing.T) {
	l := NewList([]ListItem{
		plainItem{header: "preset"},
	})

	if a := l.HandleKey("esc"); a != nil {
		t.Errorf("esc on non-back item: got %+v, want nil", a)
	}
}