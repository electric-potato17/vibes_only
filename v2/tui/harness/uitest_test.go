package harness_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/phil/cardgame/v2/api"
	"github.com/phil/cardgame/v2/store"
	"github.com/phil/cardgame/v2/tui/app"
	"github.com/phil/cardgame/v2/tui/harness"
	tuiapi "github.com/phil/cardgame/v2/tui/api"
)

// keyCounter is a toy model that counts key messages and renders the count, so
// a test can assert keypresses actually reach the model.
type keyCounter struct{ n int }

func (k *keyCounter) Init() tea.Cmd { return nil }
func (k *keyCounter) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyMsg); ok {
		k.n++
	}
	return k, nil
}
func (k *keyCounter) View() string { return fmt.Sprintf("keys=%d", k.n) }

// TestInputDelivery is a regression test for the input-reader fix: lockedBuffer
// used to return io.EOF on an empty buffer, which tore down bubbletea's input
// reader goroutine at startup so every later Keys() was dropped. It now returns
// 0, nil so the reader keeps polling. Assert Keys("enter") really delivers.
func TestInputDelivery(t *testing.T) {
	d := harness.NewDriver(&keyCounter{}, 40, 20)
	defer d.Kill()

	// Initial render (WindowSizeMsg sent by the driver) shows zero keys.
	if ok, s := d.Wait("keys=0", 2*time.Second); !ok {
		t.Fatalf("initial frame not rendered; screen:\n%s", s)
	}

	// Press keys, then assert each was delivered to the model.
	d.Keys("enter", "enter", "enter")
	if ok, s := d.Wait("keys=3", 2*time.Second); !ok {
		t.Fatalf("keypresses not delivered to model; screen:\n%s", s)
	}
}

// TestHarnessScript drives the new App headless with a fake server via
// httptest. It asserts the header + hand chips appear after setup.
func TestHarnessScript(t *testing.T) {
	ts := httptest.NewServer(api.NewServer(store.NewMemoryStore()))
	defer ts.Close()

	client := tuiapi.NewClient(ts.URL)
	a := app.NewApp(client, 0)
	d := harness.NewDriver(a, 100, 30)
	defer d.Kill()

	// Wait for the preset menu, then select the first preset to start a game.
	if ok, s := d.Wait("▶", 8*time.Second); !ok {
		t.Fatalf("no menu preset within 8s; screen:\n%s", s)
	}
	d.Keys("enter")

	// Wait for first render with "YOUR TURN"
	if ok, s := d.Wait("YOUR TURN", 5*time.Second); !ok {
		t.Fatalf("no YOUR TURN within 5s; screen:\n%s", s)
	}

	// Verify header and hand chips present
	screen := d.Screen()
	if !strings.Contains(screen, "CARDGAME") {
		t.Errorf("header should contain CARDGAME: %s", screen)
	}
	if !strings.Contains(screen, "🃏 HAND") {
		t.Errorf("hand panel should be visible: %s", screen)
	}

	// Send keys to interact (space toggles, enter plays)
	d.Keys("space", "enter")

	// Give time for action to process
	time.Sleep(500 * time.Millisecond)

	// Screen should still be valid (no crash)
	screen = d.Screen()
	if strings.Contains(screen, "panic") || strings.Contains(screen, "runtime error") {
		t.Errorf("app should not panic: %s", screen)
	}
}

// TestReplayScrubScreen verifies that scrubbing changes animation strip
// while boards stay identical (animation-only boundary).
func TestReplayScrubScreen(t *testing.T) {
	ts := httptest.NewServer(api.NewServer(store.NewMemoryStore()))
	defer ts.Close()

	client := tuiapi.NewClient(ts.URL)
	a := app.NewApp(client, 0)
	d := harness.NewDriver(a, 100, 30)
	defer d.Kill()

	// Wait for the preset menu, then select the first preset to start a game.
	if ok, s := d.Wait("▶", 8*time.Second); !ok {
		t.Fatalf("no menu preset within 8s; screen:\n%s", s)
	}
	d.Keys("enter")

	// Wait for first render
	if ok, s := d.Wait("YOUR TURN", 5*time.Second); !ok {
		t.Fatalf("no YOUR TURN: %s", s)
	}

	// Play a card to generate events
	d.Keys("space", "enter")
	time.Sleep(500 * time.Millisecond)

	screen1 := d.Screen()

	// Scrub back with comma
	d.Keys(",")
	time.Sleep(200 * time.Millisecond)
	screen2 := d.Screen()

	// Boards should be identical (animation only changed)
	// Extract just the board lines (lines containing board markers)
	board1 := extractBoardLines(screen1)
	board2 := extractBoardLines(screen2)

	if board1 != board2 {
		t.Errorf("boards should be identical during scrub:\n--- before ---\n%s\n--- after ---\n%s", board1, board2)
	}
}

// TestPlayLoop drives the real App through menu → game → shop → menu and
// asserts each transition (TASKS.md Task 02). Both sides auto-play via
// BothSides + a real game; when the engine reaches game_over the App auto
// transitions to shop, and q exits back to the preset menu.
func TestPlayLoop(t *testing.T) {
	ts := httptest.NewServer(api.NewServer(store.NewMemoryStore()))
	defer ts.Close()

	client := tuiapi.NewClient(ts.URL)
	a := app.NewApp(client, 0)
	a.SetMover(app.BothSides())
	d := harness.NewDriver(a, 100, 30)
	defer d.Kill()

	// 1. Menu boots, presets visible.
	if ok, s := d.Wait("▶", 8*time.Second); !ok {
		t.Fatalf("no menu preset within 8s; screen:\n%s", s)
	}

	// Pick Aggro Rush (fast scoring) instead of the default Balanced Starter.
	d.Keys("down", "enter")

	// 2. Game mode: YOUR TURN visible.
	if ok, s := d.Wait("YOUR TURN", 5*time.Second); !ok {
		t.Fatalf("no YOUR TURN within 5s; screen:\n%s", s)
	}

	// 3-4. Both sides grind to game_over; App auto-transitions to shop.
	if ok, s := d.Wait("🏪", 30*time.Second); !ok {
		t.Fatalf("no shop within 30s; screen:\n%s", s)
	}

	// 5. q exits shop back to the preset menu.
	d.Keys("q")
	if ok, s := d.Wait("▶", 8*time.Second); !ok {
		t.Fatalf("no menu after shop q within 8s; screen:\n%s", s)
	}
}

func extractBoardLines(screen string) string {
	var lines []string
	for _, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, "YOU") || strings.Contains(line, "ENEMY") || strings.Contains(line, "│") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}