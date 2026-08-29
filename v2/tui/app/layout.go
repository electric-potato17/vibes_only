package app

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/ui"
)

// Region names one slot of the screen Place composes. The three collective
// bands (Boards / Details / Hand) each draw from 1–3 slots; the map keys are
// the slots, so callers render bodies and Place owns ALL geometry.
type Region int

const (
	YouBoard  Region = iota // top-left board body
	EnemyBoard              // top-right board body
	Log                     // middle-left log body
	Floaters                // middle-center pre-rendered AnimStrip lines
	Info                    // middle-right info body
	Hand                    // bottom hand chips body
)

// Layout is pure screen geometry: cached terminal size + the placement
// tables. No game state, no keyboard state.
type Layout struct{ W, H int }

// Resize caches a new terminal size.
func (l *Layout) Resize(w, h int) { l.W, l.H = w, h }

// boardBoxWidth is the fixed content width of the two top board boxes and the
// description panel so they line up across the screen (legacy view.go).
const boardBoxWidth = 34

// winThreshold is the score bar's full mark (legacy model.go).
const winThreshold = 20

// layout is the process-wide geometry cache the root keeps resized.
var layout = &Layout{}

func termW() int {
	if layout.W > 0 {
		return layout.W
	}
	return 80
}

// chromeBox wraps a body in ui.Chrome with the region's title; focused adds
// the focus border + bright head. w is the CONTENT width (Chrome adds
// border + padding).
func chromeBox(title string, focused bool, body string, w, h int) string {
	return ui.Chrome(title, focused, body, w, h)
}

// BodyRenderer renders one region's body at the content size its slot needs.
// Width/height are CONTENT sizes (chromeBox adds border + padding); 0 means
// unlimited. The Layout calls it per slot as it composes, so geometry lives
// in one place — App never sizes bodies itself.
type BodyRenderer func(r Region, w, h int) string

// Place assembles the full frame. Visual layout never changes — focus mode
// only affects keyboard routing, not rendering.
func (l *Layout) Place(render BodyRenderer, kb *Keyboard) string {
	focus := kb.Focus()
	if focus < 0 || focus > 3 {
		focus = 0
	}
	return strings.Join([]string{
		l.topRow(render, focus),
		l.middleRow(render, focus),
		l.handRow(render, focus == 3),
	}, "\n")
}

// topRow places YOU left-edge, ENEMY right-edge with ≥2 gap.
func (l *Layout) topRow(render BodyRenderer, focus int) string {
	you := chromeBox("🧑 YOU", focus == 0, render(YouBoard, boardBoxWidth, 8), boardBoxWidth, 8)
	enemy := chromeBox("👾 ENEMY", false, render(EnemyBoard, boardBoxWidth, 8), boardBoxWidth, 8)
	gap := termW() - lipgloss.Width(you) - lipgloss.Width(enemy)
	if gap < 2 {
		gap = 2
	}
	return lipgloss.JoinHorizontal(lipgloss.Left, you, strings.Repeat(" ", gap), enemy)
}

// middleRow lays out LOG | FLOATERS | INFO with tops aligned. A boxed floater
// needs ≥124 cols; below that it goes bare (truncated to the gap), and below
// 100 the side boxes slim down (legacy bottomRowView arithmetic).
func (l *Layout) middleRow(render BodyRenderer, focus int) string {
	w := termW()
	sideW := boardBoxWidth
	boxed := w >= 124
	cap := 0
	if !boxed {
		if w < 100 {
			sideW = 28
		}
		cap = w - 2*(sideW+4) - 4
		if cap < 4 {
			cap = 4
		}
	}

	logBox := chromeBox("📜 LOG", focus == 1, render(Log, sideW, 10), sideW, 10)
	infoBody := render(Info, sideW, 11)
	if infoBody == "" {
		infoBody = ui.Dim.Render("(no card)")
	}
	infoBox := chromeBox("🔍 INFO", focus == 2, infoBody, sideW, 11)

	var mid string
	if boxed {
		gap := w - 2*(boardBoxWidth+4)
		fw := max(36, min(76, gap-12))
		if fw < 20 {
			fw = 20
		}
		mid = chromeBox("✦ FLOATING TEXT", false, render(Floaters, fw, floatRows), fw, floatRows)
	} else {
		mid = bareFloaters(render(Floaters, cap, floatRows), cap)
	}
	return flexRow(logBox, mid, infoBox)
}

// floatRows is the FLOATING TEXT box height — matches panel.floatHeight so
// the float strip fills the box exactly.
const floatRows = 8

// bareFloaters emits the floater head plus rows unboxed, truncated to cap.
func bareFloaters(stripLines string, cap int) string {
	var sb strings.Builder
	sb.WriteString(ui.Head.Render("✦ FLOATING TEXT"))
	for _, line := range strings.Split(stripLines, "\n") {
		if cap > 0 {
			line = ansi.Truncate(line, cap, "")
		}
		sb.WriteString("\n" + line)
	}
	return sb.String()
}

// flexRow anchors left/right pieces to the edges with the middle piece
// centered in whatever remains (legacy rowViewFlex).
func flexRow(left, mid, right string) string {
	lw, mw, rw := lipgloss.Width(left), lipgloss.Width(mid), lipgloss.Width(right)
	gap := termW() - lw - rw
	if gap < mw+4 {
		gap = mw + 4
	}
	padL := (gap - mw) / 2
	padR := gap - mw - padL
	return lipgloss.JoinHorizontal(lipgloss.Top,
		left, strings.Repeat(" ", padL), mid, strings.Repeat(" ", padR), right)
}

// handRow renders the full-width hand panel. The box grows to its body, so
// the body is capped (60 rows) but never boxed at a fixed height.
func (l *Layout) handRow(render BodyRenderer, focused bool) string {
	w := max(60, termW()-4)
	return chromeBox("🃏 HAND", focused, render(Hand, w-2, 60), w-2, 0)
}

// Header renders the title line: brand, turn, whose turn, cards in play,
// phase — including the deck-exhausted win scan over the events tail.
func Header(g *api.GameState, events []api.Event) string {
	if g == nil {
		return ""
	}
	phase := g.Phase
	if phase == "game_over" {
		phase = fmt.Sprintf("🏆 PLAYER %d WINS", g.Winner)
		for i := len(events) - 1; i >= 0; i-- {
			if events[i].Type == "deck_exhausted" {
				phase = fmt.Sprintf("🏳 PLAYER %d WINS (deck exhausted)", g.Winner)
				break
			}
			if events[i].Type == "game_over" {
				break
			}
		}
	}
	who := "🤖 BOT'S TURN"
	if g.CurrentTurn == 0 {
		who = "🧑 YOUR TURN"
	}
	inPlay := len(g.Player[0].Hand) + len(g.Player[0].Board) +
		len(g.Player[1].Hand) + len(g.Player[1].Board)
	return ui.Title.Render("⚔ CARDGAME v2") + "  " +
		ui.Dim.Render(fmt.Sprintf("turn %d", g.Turn)) + "  " +
		whoStyle.Render(who) + "  " +
		ui.Dim.Render(fmt.Sprintf("%d cards in play", inPlay)) + "  " +
		phaseStyle(phase)
}

var whoStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("228"))

func phaseStyle(s string) string {
	if strings.Contains(s, "WINS") {
		return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("220")).Render(s)
	}
	return ui.Dim.Render(s)
}