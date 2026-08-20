package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// ── Styles ───────────────────────────────────────────────────────────────────

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	whoStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("228"))
	headStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("63"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	errStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	boxStyle   = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			Padding(0, 1)

	// Tall panel variant for the top boards — extra vertical padding so YOU /
	// ENEMY sit a little heavier on screen.
	boardBoxStyle = boxStyle.Padding(1, 1)

	selChip   = lipgloss.NewStyle().Background(lipgloss.Color("57")).Foreground(lipgloss.Color("15")).Bold(true).Padding(0, 1)
	chip      = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Padding(0, 1)
	cardBoard = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)
	cardBoardSel = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true).
			Background(lipgloss.Color("22"))
	caret = lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Bold(true)

	// infoBoxStyle: a fixed-size tinted window that previews card metadata.
	// The dark background is the "tint"; card text is rendered over it.
	infoBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("63")).
			Padding(1, 2).
			Background(lipgloss.Color("236"))
	infoDescStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))

	floaterStyles = []lipgloss.Style{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("226")), // age 0: bright
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")), // age 1: mid
		lipgloss.NewStyle().Foreground(lipgloss.Color("243")),            // age 2: fading
		lipgloss.NewStyle().Foreground(lipgloss.Color("238")),            // age 3: nearly gone
	}
)

const chipWidth = 14

func (m *Model) View() string {
	if !m.started {
		if m.startErr != nil {
			return "error: " + m.startErr.Error() + "\n\nis the server running? (cd v2 && go run .)"
		}
		return "connecting…"
	}

	header := m.headerView()
	top := m.boardsView() // YOU (top-left) | ENEMY (top-right), width-aligned
	row := m.bottomRowView() // LOG | FLOATING TEXT | INFO — tops aligned, one row
	hand := m.handBoxView()  // bottom: selectable hand + caret
	help := m.helpView()

	return strings.Join([]string{header, top, row, hand, help, m.errMsg}, "\n")
}

// ── Header ───────────────────────────────────────────────────────────────────

func (m *Model) headerView() string {
	if m.g == nil {
		return ""
	}
	phase := m.g.Phase
	if phase == "game_over" {
		phase = fmt.Sprintf("🏆 PLAYER %d WINS", m.g.Winner)
		// Check if the win was by deck exhaustion
		for i := len(m.events) - 1; i >= 0; i-- {
			if m.events[i].Type == "deck_exhausted" {
				phase = fmt.Sprintf("🏳 PLAYER %d WINS (deck exhausted)", m.g.Winner)
				break
			}
			if m.events[i].Type == "game_over" {
				break
			}
		}
	}
	who := "🤖 BOT'S TURN"
	if m.isTurn(m.me) {
		who = "🧑 YOUR TURN"
	}
	inPlay := len(m.g.Player[0].Hand) + len(m.g.Player[0].Board) +
		len(m.g.Player[1].Hand) + len(m.g.Player[1].Board)
	line := titleStyle.Render("⚔ CARDGAME v2") + "  " +
		dimStyle.Render(fmt.Sprintf("turn %d", m.g.Turn)) + "  " +
		whoStyle.Render(who) + "  " +
		dimStyle.Render(fmt.Sprintf("%d cards in play", inPlay)) + "  " +
		phaseStyle(phase)
	return line
}

func phaseStyle(s string) string {
	if strings.Contains(s, "WINS") {
		return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("220")).Render(s)
	}
	return dimStyle.Render(s)
}

// ── Board ────────────────────────────────────────────────────────────────────

// boardBoxWidth is the fixed content width (inside border+padding) of the two
// top board panels and the description panel, so they line up across the screen.
const boardBoxWidth = 34

// boardsView renders the two board panels as a top row: YOU on the left, ENEMY
// on the right, each the same fixed width (width-aligned).
func (m *Model) boardsView() string {
	you := boardBoxStyle.Width(boardBoxWidth).Render(
		headStyle.Render("🧑 YOU (P0 · phil)") + "\n" +
			dimStyle.Render(scoreBar(m.g.Player[0].Score)) + "\n\n" +
			renderBoard(m.g.Player[0].Board, true),
	)
	enemy := boardBoxStyle.Width(boardBoxWidth).Render(
		headStyle.Render("👾 ENEMY (P1 · bot)") + "\n" +
			dimStyle.Render(scoreBar(m.g.Player[1].Score)) + "\n\n" +
			renderBoard(m.g.Player[1].Board, false),
	)
	// YOU hugs the left edge, ENEMY the right edge; a spacer of spaces fills the
	// gap so they stay width-aligned and edge-anchored regardless of terminal size.
	outer := lipgloss.Width(you) + lipgloss.Width(enemy)
	gap := m.termWidth() - outer
	if gap < 2 {
		gap = 2
	}
	return lipgloss.JoinHorizontal(lipgloss.Left, you, strings.Repeat(" ", gap), enemy)
}

// handBoxView renders the selectable hand as a bottom-of-screen panel, full
// width of the terminal.
func (m *Model) handBoxView() string {
	return boxStyle.Width(max(60, m.termWidth()-4)).Render(
		headStyle.Render("🃏 HAND") + "  " +
			dimStyle.Render(fmt.Sprintf("%d cards", len(m.g.Player[0].Hand))) +
			"\n\n" +
			m.handView(),
	)
}

// rowView lays two panels out left/right with a spacer so the left panel
// kisses the left board edge and the right panel kisses the right edge.
func (m *Model) rowView(left, right string) string {
	gap := m.termWidth() - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		gap = 2
	}
	return lipgloss.JoinHorizontal(lipgloss.Left, left, strings.Repeat(" ", gap), right)
}

// bottomRowView lays out the lower-middle band as three bubbles whose TOPS sit
// on the same Y axis: LOG (left edge), FLOATING TEXT (centered in the gap), and
// the card INFO box (right edge). The left/right panels are width-anchored;
// the floater is centered between them so the floating event text reads as
// rising up through the middle of the three.
func (m *Model) bottomRowView() string {
	left := m.logView()
	mid := m.animView()
	right := m.infoView()

	lw := lipgloss.Width(left)
	mw := lipgloss.Width(mid)
	rw := lipgloss.Width(right)

	gap := m.termWidth() - lw - rw
	if gap < mw+4 {
		gap = mw + 4
	}
	padL := (gap - mw) / 2
	padR := gap - mw - padL

	return lipgloss.JoinHorizontal(lipgloss.Top,
		left,
		strings.Repeat(" ", padL),
		mid,
		strings.Repeat(" ", padR),
		right,
	)
}

func scoreBar(score int) string {
	if score < 0 {
		score = 0
	}
	if score > winThreshold {
		score = winThreshold
	}
	bar := strings.Repeat("█", score) + strings.Repeat("░", winThreshold-score)
	return fmt.Sprintf("⭐ %d/%d %s", score, winThreshold, bar)
}

// renderBoard draws a row of compact card chips. selected=true highlights cards
// of the human's own board when they were the source of the last event — for a
// bare-bones feel we just highlight all of your board.
func renderBoard(cards []Card, selected bool) string {
	if len(cards) == 0 {
		return dimStyle.Render("(empty)")
	}
	parts := make([]string, 0, len(cards))
	for _, c := range cards {
		label := fmt.Sprintf("%s %s ⭐%d ⌛%d", cardIcon(c.Key), cardName(c.Key), cardScore(c.Key)+c.TmpScore, c.Duration)
		s := cardBoard.Render(label)
		if selected {
			s = cardBoardSel.Render(label)
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "  ")
}

// handView renders selectable hand chips with a caret under the current focus.
// All selected cards (m.sel) are highlighted with selChip; the ▲ caret sits
// under m.caret (which tracks the single selected card when only one is chosen).
func (m *Model) handView() string {
	cards := m.hand()
	if len(cards) == 0 {
		return dimStyle.Render("(empty — end turn to draw)")
	}

	// Row of chips.
	var chips []string
	for i, c := range cards {
		label := fmt.Sprintf("%d %s %s", i+1, cardIcon(c.Key), cardName(c.Key))
		label = pad(label, chipWidth)
		if containsInt(m.sel, i) {
			chips = append(chips, selChip.Render(label))
		} else {
			chips = append(chips, chip.Render(label))
		}
	}
	row := strings.Join(chips, " ")

	// Caret row: a ▲ under the focused chip.
	caretPos := m.caret*(chipWidth+3) + 1
	caretRow := strings.Repeat(" ", caretPos) + caret.Render("▲")

	return row + "\n" + caretRow
}

// pad pads s to w terminal cells (emoji count as 2) or truncates to fit.
func pad(s string, w int) string {
	if lipgloss.Width(s) >= w {
		return ansi.Truncate(s, w, "")
	}
	return s + strings.Repeat(" ", w-lipgloss.Width(s))
}

// ── Animation strip ──────────────────────────────────────────────────────────

// animView renders the ONE animation: recent event text floats up 3 rows and
// fades. Age 0 sits on the bottom row, age 2 on the top row, then it's pruned.
func (m *Model) animView() string {
	var rows [floaterMaxAge]string
	for _, f := range m.floaters {
		r := floaterMaxAge - 1 - f.Age // age0→row2, age1→row1, age2→row0
		if r < 0 {
			continue
		}
		if rows[r] != "" {
			rows[r] += "   "
		}
		rows[r] += floaterStyles[f.Age].Render(f.Text)
	}
	var sb strings.Builder
	sb.WriteString(headStyle.Render("✦ FLOATING TEXT"))
	for r := 0; r < floaterMaxAge; r++ {
		line := rows[r]
		if line == "" {
			line = dimStyle.Render("·")
		}
		sb.WriteString("\n" + line)
	}
	// Floater panel floats in the bottom row between LOG (left) and INFO
	// (right); bottomRowView centers it, so we just emit a left-justified box
	// of a gap-aware width. Capped width keeps it as floating text, not a full-
	// width banner; rise cadence is 50% slower (see ageFloaters).
	box := boxStyle.Width(m.floaterWidth()).Render(sb.String())
	return box
}

// floaterWidth sizes the floating-text panel to sit in the gap between the two
// boardWidth side panels (LOG on the left, INFO on the right) without crowding
// them. On a wide terminal it reads up to 80 cells; on a narrow one it shrinks.
func (m *Model) floaterWidth() int {
	gap := m.termWidth() - 2*boardBoxWidth
	fw := max(40, min(80, gap-8))
	if fw < 30 {
		fw = 30
	}
	return fw
}

// ── Event log ────────────────────────────────────────────────────────────────

func (m *Model) logView() string {
	var sb strings.Builder
	sb.WriteString(headStyle.Render("📜 LOG"))

	total := len(m.events)
	if total == 0 {
		return boxStyle.Width(boardBoxWidth).Render(sb.String())
	}
	// logScroll==0 pins the newest maxLogLines at the bottom; each +1 peels
	// back one event so older history scrolls into view at the top.
	off := m.logScroll
	if off > total {
		off = total
	}
	hi := total - off
	lo := hi - maxLogLines
	if lo < 0 {
		lo = 0
	}
	for _, ev := range m.events[lo:hi] {
		if d := describeEvent(ev); d != "" {
			sb.WriteString("\n▸ " + d)
		}
	}
	return boxStyle.Width(boardBoxWidth).Render(sb.String())
}

// infoView renders a fixed-size tinted "info window" describing the currently
// hovered card (the hand card under the caret). It pulls static metadata from
// card_data.json. When the box has focus (entered via `i`), the description
// text is scrollable with ↑/↓ for long entries; otherwise it just shows the
// top of the description. Navigating the hand while unfocused swaps the card
// live — that's the "hover" behavior.
func (m *Model) infoView() string {
	const boxHeight = 11 // taller tinted preview window
	boxWidth := boardBoxWidth
	cards := m.hand()

	var content string
	if len(cards) == 0 {
		content = infoDescStyle.Render("no card — highlight a card in your hand to view its details")
	} else {
		if m.caret >= len(cards) {
			m.caret = mod(m.caret, len(cards))
		}
		c := cards[m.caret]
		def, ok := cardData[c.Key]
		if !ok {
			def = cardDef{Name: c.Key}
		}
		icon := cardIcon(c.Key)
		name := def.Name
		if name == "" {
			name = c.Key
		}
		desc := def.Description
		if desc == "" {
			desc = "(no description available)"
		}
		// Metadata summary line.
		meta := fmt.Sprintf("score %d  ⌛ %d", cardScore(c.Key), c.Duration)
		if col := cardColor(c.Key); col != "" {
			meta += "  color: " + col
		}

		// Wrap the description to the inner width and slice a scroll window.
		wrapped := wrapText(desc, boxWidth-2)
		winH := boxHeight - 2 // 1 header line, 1 meta line, minus a blank
		start := m.infoScroll
		if start > len(wrapped) {
			start = len(wrapped)
		}
		end := start + winH
		if end > len(wrapped) {
			end = len(wrapped)
		}
		var vis []string
		for _, l := range wrapped[start:end] {
			vis = append(vis, l)
		}
		for len(vis) < winH {
			vis = append(vis, "")
		}

		content = titleStyle.Render(fmt.Sprintf("%s %s", icon, name)) + "\n" +
			dimStyle.Render(meta) + "\n" +
			infoDescStyle.Render(strings.Join(vis, "\n"))
	}

	// Vertically pad content to the fixed box height so the layout doesn't jump
	// as the description scrolls.
	for strings.Count(content, "\n")+1 < boxHeight {
		content += "\n"
	}
	return infoBoxStyle.Width(boxWidth-2).Height(boxHeight).Render(content)
}

// wrapText breaks s into lines no wider (in terminal cells) than width.
func wrapText(s string, width int) []string {
	if width <= 0 {
		return []string{s}
	}
	words := strings.Fields(s)
	var lines []string
	cur := ""
	for _, w := range words {
		if cur == "" {
			cur = w
		} else if lipgloss.Width(cur)+1+lipgloss.Width(w) <= width {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

func describeEvent(ev Event) string {
	switch ev.Type {
	case "card_played":
		return fmt.Sprintf("P%d played %s ▶", ev.Player, ev.Detail)
	case "score_update":
		return fmt.Sprintf("P%d score ⚡%s", ev.Player, ev.Detail)
	case "card_expired":
		return ev.Detail + " expired 💨"
	case "card_drawn":
		return fmt.Sprintf("P%d drew %s 📥", ev.Player, ev.Detail)
	case "card_discarded":
		return fmt.Sprintf("P%d discarded %s 🗑", ev.Player, ev.Detail)
	case "turn_end":
		return "→ turn " + ev.Detail
	case "deck_exhausted":
		return "🔄 " + ev.Detail
	case "game_over":
		return "🏆 " + ev.Detail
	default:
		return ""
	}
}

// ── Help bar ─────────────────────────────────────────────────────────────────

func (m *Model) helpView() string {
	switch m.focus {
	case handFocus:
		if m.g.Phase == "game_over" {
			return dimStyle.Render("←→ move   tab browse   q quit")
		}
		if !m.isTurn(m.me) {
			return dimStyle.Render("←→ move   s select   i details   tab browse   q quit")
		}
		// Your turn — show only relevant keys based on selection state.
		n := len(m.sel)
		var parts []string
		if n == 0 {
			parts = []string{"space select", "1-5 pick", "i details", "tab browse", "q quit"}
		} else {
			parts = []string{"space unselect"}
			if n == 1 {
				parts = append(parts, "h/l shift")
			}
			if n == 2 {
				parts = append(parts, "x swap")
			}
			parts = append(parts, "enter play", "esc clear")
			if n <= 1 && m.g.Phase != "game_over" {
				parts = append(parts, "e end")
			}
			parts = append(parts, "i details", "tab browse", "q quit")
		}
		if n <= 1 && m.g.Phase != "game_over" {
			parts = append(parts, "e end")
		}
		parts = append(parts, "i details", "tab browse", "q quit")
		return dimStyle.Render(strings.Join(parts, "  "))
	case logFocus:
		return dimStyle.Render("↑↓ scroll   ← back   tab cycle   q quit")
	case infoFocus:
		return dimStyle.Render("↑↓ scroll   ← back   tab cycle   q quit")
	}
	return dimStyle.Render("q quit")
}
