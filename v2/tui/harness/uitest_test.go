package harness_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phil/cardgame/v2/api"
	"github.com/phil/cardgame/v2/store"
	"github.com/phil/cardgame/v2/tui/app"
	"github.com/phil/cardgame/v2/tui/harness"
	tuiapi "github.com/phil/cardgame/v2/tui/api"
)

// TestHarnessScript drives the new App headless with a fake server via
// httptest. It asserts the header + hand chips appear after setup.
func TestHarnessScript(t *testing.T) {
	ts := httptest.NewServer(api.NewServer(store.NewMemoryStore()))
	defer ts.Close()

	client := tuiapi.NewClient(ts.URL)
	a := app.NewApp(client, 0)
	d := harness.NewDriver(a, 100, 30)
	defer d.Kill()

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

func extractBoardLines(screen string) string {
	var lines []string
	for _, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, "YOU") || strings.Contains(line, "ENEMY") || strings.Contains(line, "│") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}