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

// BodyFn lazily renders one region's body at the size the layout site needs.
// Layout owns ALL geometry; panels never guess their box size (the old
// pre-rendered-strings contract made every dim-respecting panel render "" at
// zero dims — empty boards/log/info everywhere).
type BodyFn func(r Region, w, h int) string

// Place assembles the full frame, asking body for each slot as needed.
// floaters arrives pre-rendered (AnimStrip needs events+cursor, not geometry).
//
// Unzoomed: boards top row edge-anchored (gap ≥2), middle flex row
// LOG | FLOATERS | INFO (floaters boxed ≥124 cols, bare+truncated below;
// side boxes slim to 28 below 100), hand full-width bottom.
//
// Zoomed: the focused region expands; every other region collapses to its
// one-line "▣" strip. Focus styling comes entirely from kb.
func (l *Layout) Place(body BodyFn, floaters string, kb *Keyboard) string {
	focus := kb.Focus()
	if focus < 0 || focus > 3 {
		focus = 0
	}
	if kb.Zoomed() {
		return l.zoomed(body, floaters, focus)
	}
	return strings.Join([]string{
		l.topRow(body, focus),
		l.middleRow(body, floaters, focus),
		l.handRow(body(Hand, max(60, termW()-6), 0), focus == 3),
	}, "\n")
}

// strip is the collapsed one-line stand-in for a region: "▣" plus the first
// non-empty line of that region's body, dimmed.
func strip(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = ansi.Strip(line)
		if s := strings.TrimSpace(line); s != "" {
			return ui.Dim.Render("▣ " + s)
		}
	}
	return ui.Dim.Render("▣ ·")
}

// zoomed renders zoom-in mode: focused region wide, others as strips.
func (l *Layout) zoomed(body BodyFn, floaters string, focus int) string {
	w := termW()
	switch focus {
	case 0: // boards expand
		you := firstLine(body(YouBoard, boardBoxWidth, 6))
		enemy := firstLine(body(EnemyBoard, boardBoxWidth, 6))
		inner := strings.Join([]string{
			ui.FocusHead.Render("🧑 YOU") + "   " + you,
			"",
			ui.Dim.Render("👾 ENEMY") + "   " + enemy,
		}, "\n")
		return strings.Join([]string{
			strip(body(Hand, 40, 2)),
			strip(body(Log, 40, 2) + "\n" + body(Info, 40, 2)),
			chromeBox("🏰 BOARDS", true, inner, max(60, w-4)-2, 0),
		}, "\n")
	case 3: // hand expands, live info beside it
		infoW := boardBoxWidth
		handW := max(40, w-infoW-8)
		return strings.Join([]string{
			strip(body(YouBoard, boardBoxWidth, 2) + "\n" + body(EnemyBoard, boardBoxWidth, 2)),
			strip(body(Log, 40, 2) + "\n" + body(Info, 40, 2)),
			lipgloss.JoinHorizontal(lipgloss.Left,
				chromeBox("🃏 HAND", true, body(Hand, handW-2, 0), handW-2, 0),
				strings.Repeat(" ", 4),
				chromeBox("🔍 INFO", false, body(Info, infoW, 9), infoW, 11)),
		}, "\n")
	default: // details row expands
		half := max(20, (w-24)/2)
		return strings.Join([]string{
			strip(body(YouBoard, boardBoxWidth, 2) + "\n" + body(EnemyBoard, boardBoxWidth, 2)),
			strip(body(Hand, 40, 2)),
			flexRow(
				chromeBox("📜 LOG", true, body(Log, half-4, 10), half-4, 12),
				bareFloaters(floaters, 12),
				chromeBox("🔍 INFO", true, body(Info, half-4, 13), half-4, 15)),
		}, "\n")
	}
}

func firstLine(s string) string {
	s = strings.TrimSpace(ansi.Strip(s))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// topRow places YOU left-edge, ENEMY right-edge with ≥2 gap.
func (l *Layout) topRow(body BodyFn, focus int) string {
	you := chromeBox("🧑 YOU", focus == 0, body(YouBoard, boardBoxWidth, 6), boardBoxWidth, 8)
	enemy := chromeBox("👾 ENEMY", false, body(EnemyBoard, boardBoxWidth, 6), boardBoxWidth, 8)
	gap := termW() - lipgloss.Width(you) - lipgloss.Width(enemy)
	if gap < 2 {
		gap = 2
	}
	return lipgloss.JoinHorizontal(lipgloss.Left, you, strings.Repeat(" ", gap), enemy)
}

// middleRow lays out LOG | FLOATERS | INFO with tops aligned. A boxed floater
// needs ≥124 cols; below that it goes bare (truncated to the gap), and below
// 100 the side boxes slim down (legacy bottomRowView arithmetic).
func (l *Layout) middleRow(body BodyFn, floaters string, focus int) string {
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

	logBox := chromeBox("📜 LOG", focus == 1, body(Log, sideW, 8), sideW, 10)

	infoBody := body(Info, sideW, 9)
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
		mid = chromeBox("✦ FLOATING TEXT", false, floaters, fw, 6)
	} else {
		mid = bareFloaters(floaters, cap)
	}
	return flexRow(logBox, mid, infoBox)
}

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

// handRow renders the full-width hand panel.
func (l *Layout) handRow(body string, focused bool) string {
	w := max(60, termW()-4)
	return chromeBox("🃏 HAND", focused, body, w-2, 0)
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
