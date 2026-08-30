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
	tuiapi "github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/app"
	"github.com/phil/cardgame/v2/tui/harness"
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

	// Wait for the preset menu, then start a game vs AI.
	if ok, s := d.Wait("▶", 8*time.Second); !ok {
		t.Fatalf("no menu preset within 8s; screen:\n%s", s)
	}
	d.Keys("enter", "enter")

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

// TestPlayLoopOpponentVisibleSelectionSurvives is the end-to-end proof for the
// play-loop bugs: opponent moves must actually float in the animation strip
// (side-tagged 🤖), turns must keep flowing, and after several turns the hand
// must still accept selections (the stale-selection lockout that silently
// refused picks by turn 3).
func TestPlayLoopOpponentVisibleSelectionSurvives(t *testing.T) {
	ts := httptest.NewServer(api.NewServer(store.NewMemoryStore()))
	defer ts.Close()

	client := tuiapi.NewClient(ts.URL)
	a := app.NewApp(client, 0)
	d := harness.NewDriver(a, 100, 30)
	defer d.Kill()

	// Start a game: New Deck → pick AI opponent.
	if ok, s := d.Wait("▶", 8*time.Second); !ok {
		t.Fatalf("no menu preset within 8s; screen:\n%s", s)
	}
	d.Keys("enter", "enter")
	if ok, s := d.Wait("YOUR TURN", 8*time.Second); !ok {
		t.Fatalf("no YOUR TURN; screen:\n%s", s)
	}

	// Navigate to the hand leaf (board → log → hand), then PASS to end turn 1.
	d.Keys("down", "down", "enter")
	if ok, s := d.Wait("BOT'S TURN", 8*time.Second); !ok {
		t.Fatalf("turn 1 pass did not flip to bot; screen:\n%s", s)
	}

	// Opponent plays must float with their side tag — the visible-animations fix.
	if ok, s := d.Wait("🤖", 10*time.Second); !ok {
		t.Fatalf("no opponent (🤖) float within 10s; screen:\n%s", s)
	}
	if !strings.Contains(d.Screen(), "FLOATING TEXT") {
		t.Errorf("FLOATING TEXT panel missing: %s", d.Screen())
	}

	// Back on our turn: pass again (turn 2) so the lockout turn (3) is reached
	// on a fresh hand, then verify selection still works there.
	if ok, s := d.Wait("YOUR TURN", 10*time.Second); !ok {
		t.Fatalf("bot never finished its turn; screen:\n%s", s)
	}
	d.Keys("enter") // pass turn 2
	if ok, s := d.Wait("BOT'S TURN", 8*time.Second); !ok {
		t.Fatalf("turn 2 pass did not flip; screen:\n%s", s)
	}
	if ok, s := d.Wait("YOUR TURN", 10*time.Second); !ok {
		t.Fatalf("no turn 3; screen:\n%s", s)
	}

	// Turn 3 (header turn 5): actually select two cards and play them. Before
	// the fix the stale-selection cap silently refused every pick, so enter
	// would just pass — no card_played for P0 on the server. Digits select
	// directly (no focus mode needed).
	d.Keys("1", "2", "enter")

	// The play → bot reply happens inside ~250ms (botPace), so the P0 float
	// and log line flash by and a screen-wait can miss them. Instead assert
	// server-side: poll the event log until BOTH players have card_played —
	// P0's proves selection survived into turn 5 (no lockout), P1's proves
	// opponent moves really registered (visible-floats source).
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.State(a.GameID)
		if err == nil && resp != nil && resp.State != nil {
			var p0Played, p1Played bool
			for _, ev := range resp.Events {
				if ev.Type == "card_played" || ev.Type == "played" {
					if ev.Player == 0 {
						p0Played = true
					}
					if ev.Player == 1 {
						p1Played = true
					}
				}
			}
			if p0Played && p1Played {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	resp, err := client.State(a.GameID)
	if err != nil {
		t.Fatalf("final state fetch failed: %v", err)
	}
	var p0Played, p1Played bool
	for _, ev := range resp.Events {
		if ev.Type == "card_played" || ev.Type == "played" {
			if ev.Player == 0 {
				p0Played = true
			}
			if ev.Player == 1 {
				p1Played = true
			}
		}
	}
	if !p0Played {
		t.Fatalf("no P0 card_played in server log — selection lockout? events:\n%v\nscreen:\n%s", resp.Events, d.Screen())
	}
	if !p1Played {
		t.Errorf("no P1 card_played in server log — opponent moves not registered:\n%v", resp.Events)
	}

	// And the game keeps flowing to our next turn.
	if ok, s := d.Wait("YOUR TURN", 12*time.Second); !ok {
		t.Fatalf("no next turn after playing; screen:\n%s", s)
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

	// Wait for the preset menu, then start a game (New Deck → AI).
	if ok, s := d.Wait("▶", 8*time.Second); !ok {
		t.Fatalf("no menu preset within 8s; screen:\n%s", s)
	}
	d.Keys("enter", "enter")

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

	// 1. Menu boots, boards visible.
	if ok, s := d.Wait("▶", 8*time.Second); !ok {
		t.Fatalf("no menu preset within 8s; screen:\n%s", s)
	}

	// New Deck → pick AI opponent. BothSides spectates the whole game.
	d.Keys("enter", "enter")

	// 2. Game mode: YOUR TURN visible.
	if ok, s := d.Wait("YOUR TURN", 5*time.Second); !ok {
		t.Fatalf("no YOUR TURN within 5s; screen:\n%s", s)
	}

	// 3-4. Both sides grind to game_over; App auto-transitions to shop.
	// Random preset → variable match length; generous window for slow decks.
	if ok, s := d.Wait("🏪", 90*time.Second); !ok {
		t.Fatalf("no shop within 90s; screen:\n%s", s)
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
