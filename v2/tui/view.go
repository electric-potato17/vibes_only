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

	selChip      = lipgloss.NewStyle().Background(lipgloss.Color("57")).Foreground(lipgloss.Color("15")).Bold(true).Padding(0, 1)
	chip         = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Padding(0, 1)
	cardBoard    = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)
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

	// focusColor marks whichever panel owns the keyboard; headers light up in
	// it (zoomOut) and the zoomed pane's chrome stays bright (zoomIn).
	focusColor        = lipgloss.Color("119")
	focusHeadStyle    = lipgloss.NewStyle().Bold(true).Foreground(focusColor)
	infoBoxFocusStyle = infoBoxStyle.BorderForeground(focusColor)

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
	help := m.helpView()
	err := ""
	if m.errMsg != "" {
		err = errStyle.Render(m.errMsg)
	}
	var mid string
	switch m.zoom {
	case zoomIn:
		// The zoomed pane gets the room; everything else collapses to a one-line
		// context strip so you keep your bearings.
		switch m.focus {
		case boardFocus:
			mid = strings.Join([]string{m.handStrip(), m.detailsStrip(), m.zoomedBoardView()}, "\n")
		case logFocus, infoFocus:
			mid = strings.Join([]string{m.boardsStrip(), m.handStrip(), m.zoomedDetailsView()}, "\n")
		default: // handFocus
			mid = strings.Join([]string{m.boardsStrip(), m.detailsStrip(), m.zoomedHandView()}, "\n")
		}
	default: // zoomOut
		mid = strings.Join([]string{m.boardsView(), m.bottomRowView(), m.handBoxView()}, "\n")
	}
	return strings.Join([]string{header, mid, help, err}, "\n")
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
		m.regionHead(boardFocus, "🧑 YOU (P0 · phil)") + "\n" +
			dimStyle.Render(scoreBar(m.g.Player[0].Score)) + "\n\n" +
			renderBoard(m.g.Player[0].Board, true),
	)
	enemy := boardBoxStyle.Width(boardBoxWidth).Render(
		m.regionHead(boardFocus, "👾 ENEMY (P1 · bot)") + "\n" +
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
	return m.handBox(max(60, m.termWidth()-4))
}

// handBox renders the selectable hand panel at the given content width.
func (m *Model) handBox(width int) string {
	return boxStyle.Width(width).Render(
		m.regionHead(handFocus, "🃏 HAND") + "  " +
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

// rowViewFlex lays three panels out across the row: left and right anchored
// to the edges, the middle piece centered in whatever gap remains.
func (m *Model) rowViewFlex(left, mid, right string) string {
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

// bottomRowView lays out the lower-middle band as three bubbles whose TOPS sit
// on the same Y axis: LOG (left edge), FLOATING TEXT (centered in the gap), and
// the card INFO box (right edge). The left/right panels are width-anchored;
// the floater is centered between them so the floating event text reads as
// rising up through the middle of the three.
func (m *Model) bottomRowView() string {
	return m.rowViewFlex(m.logView(boardBoxWidth), m.animView(), m.infoView(boardBoxWidth, 11))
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
	sb.WriteString(m.regionHead(detailsFocus, "✦ FLOATING TEXT"))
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

func (m *Model) logView(width int) string {
	var sb strings.Builder
	sb.WriteString(m.paneHead(logFocus, detailsFocus, "📜 LOG"))

	total := len(m.events)
	if total == 0 {
		return boxStyle.Width(width).Render(sb.String())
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
	return boxStyle.Width(width).Render(sb.String())
}

// infoView renders a fixed-size tinted "info window" describing a hand card.
// It pins to the most recent selection while one exists — so shifting or
// re-selecting never makes the preview chase the cursor; a "◂ selected" tag
// marks the pin. With nothing selected it follows the caret as a live hover.
// When the box has focus (entered via `i`), the description text is
// scrollable with ↑/↓ for long entries; otherwise it just shows the top.
// Static metadata comes from card_data.json.
func (m *Model) infoView(width, height int) string {
	boxWidth := width
	boxHeight := height
	boxStyle := infoBoxStyle
	if m.focus == infoFocus {
		boxStyle = infoBoxFocusStyle
	}
	cards := m.hand()

	var content string
	if len(cards) == 0 {
		content = infoDescStyle.Render("no card — highlight a card in your hand to view its details")
	} else {
		if m.caret >= len(cards) {
			m.caret = mod(m.caret, len(cards))
		}
		idx := m.caret
		tag := dimStyle.Render("  ▸ cursor")
		if len(m.sel) > 0 && m.lastSel >= 0 && m.lastSel < len(cards) {
			idx = m.lastSel
			tag = focusHeadStyle.Render("  ▸ selected")
		}
		c := cards[idx]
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

		content = titleStyle.Render(fmt.Sprintf("%s %s", icon, name)) + tag + "\n" +
			dimStyle.Render(meta) + "\n" +
			infoDescStyle.Render(strings.Join(vis, "\n"))
	}

	// Vertically pad content to the fixed box height so the layout doesn't jump
	// as the description scrolls.
	for strings.Count(content, "\n")+1 < boxHeight {
		content += "\n"
	}
	return boxStyle.Width(boxWidth - 2).Height(boxHeight).Render(content)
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

// ── Zoomed views (zoomIn mode) ───────────────────────────────────────────────

// paneHead renders a panel header. sub is the pane's own panel value (e.g.
// logFocus) and region the row it belongs to (e.g. detailsFocus); the header
// lights up whenever the keyboard is on either — the sub-pane in zoomIn, or
// the whole row when a collective region has focus.
func (m *Model) paneHead(sub, region panel, s string) string {
	if m.focus == sub || m.focus == region {
		return focusHeadStyle.Render(s)
	}
	return headStyle.Render(s)
}

// regionHead is the paneHead form for panes with no sub-identity (boards, hand,
// floaters): bright only when the region itself has focus.
func (m *Model) regionHead(region panel, s string) string {
	if m.focus == region {
		return focusHeadStyle.Render(s)
	}
	return headStyle.Render(s)
}

// boardRow renders one side's board as a row of chips. The active side's
// hovered card (boardCard) lights up; the inactive side renders dimmed.
func (m *Model) boardRow(side boardSide, active bool) string {
	cards := m.g.Player[int(side)].Board
	if len(cards) == 0 {
		return dimStyle.Render("(empty)")
	}
	parts := make([]string, len(cards))
	for i, c := range cards {
		label := fmt.Sprintf("%s %s ⭐%d ⌛%d", cardIcon(c.Key), cardName(c.Key), cardScore(c.Key)+c.TmpScore, c.Duration)
		switch {
		case active && i == m.boardCard:
			parts[i] = selChip.Render(label)
		case active:
			parts[i] = cardBoard.Render(label)
		default:
			parts[i] = dimStyle.Render(label)
		}
	}
	return strings.Join(parts, "  ")
}

// zoomedBoardView expands the board row to full width: both boards as chip
// rows — the active side lit, its hovered card selected — with a description
// of the hovered card underneath.
func (m *Model) zoomedBoardView() string {
	w := max(60, m.termWidth()-4)
	var sb strings.Builder
	sb.WriteString(m.regionHead(boardFocus, "🏰 BOARDS") + "\n\n")
	for _, s := range []boardSide{boardSideYou, boardSideEnemy} {
		label := "🧑 YOU"
		if s == boardSideEnemy {
			label = "👾 ENEMY"
		}
		if m.boardSide == s {
			label = focusHeadStyle.Render(label)
		} else {
			label = dimStyle.Render(label)
		}
		sb.WriteString(label + "   " + m.boardRow(s, m.boardSide == s) + "\n\n")
	}
	sb.WriteString(m.boardDescBox(w))
	return boxStyle.Width(w).Render(sb.String())
}

// boardDescBox describes the hovered card on the active board, info-box flavor.
func (m *Model) boardDescBox(width int) string {
	cards := m.g.Player[int(m.boardSide)].Board
	if len(cards) == 0 {
		return dimStyle.Render("no cards on this board")
	}
	if m.boardCard >= len(cards) {
		m.boardCard = mod(m.boardCard, len(cards))
	}
	c := cards[m.boardCard]
	def, ok := cardData[c.Key]
	if !ok {
		def = cardDef{Name: c.Key}
	}
	name := def.Name
	if name == "" {
		name = c.Key
	}
	desc := def.Description
	if desc == "" {
		desc = "(no description available)"
	}
	meta := fmt.Sprintf("score %d  ⌛ %d", cardScore(c.Key), c.Duration)
	if col := cardColor(c.Key); col != "" {
		meta += "  color: " + col
	}
	wrapped := wrapText(desc, width-6)
	if len(wrapped) > 3 {
		wrapped = wrapped[:3]
	}
	return titleStyle.Render(cardIcon(c.Key)+" "+name) + "\n" +
		dimStyle.Render(meta) + "\n" +
		infoDescStyle.Render(strings.Join(wrapped, "\n"))
}

// zoomedDetailsView expands the middle row to full width: LOG on the left,
// the floater strip in the gap, INFO on the right.
func (m *Model) zoomedDetailsView() string {
	half := max(20, (m.termWidth()-10)/2)
	return m.rowViewFlex(m.logView(half), m.animView(), m.infoView(half, 15))
}

// zoomedHandView gives the hand the main room with the live info box alongside,
// so selecting cards shows their details at the same time.
func (m *Model) zoomedHandView() string {
	infoW := boardBoxWidth
	handW := max(40, m.termWidth()-infoW-8)
	return m.rowView(m.handBox(handW), m.infoView(infoW, 11))
}

// ── Context strips (zoomIn: collapsed rows) ──────────────────────────────────

// boardsStrip is the one-line stand-in for the boards row while another pane is
// zoomed: just the score race.
func (m *Model) boardsStrip() string {
	return dimStyle.Render(fmt.Sprintf("▣ boards    ⭐ you %d   ⭐ bot %d", m.g.Player[0].Score, m.g.Player[1].Score))
}

// detailsStrip is the one-line stand-in for the middle row: the latest event.
func (m *Model) detailsStrip() string {
	last := "no events yet"
	if n := len(m.events); n > 0 {
		if d := describeEvent(m.events[n-1]); d != "" {
			last = d
		}
	}
	return dimStyle.Render("▣ " + last)
}

// handStrip is the one-line stand-in for the hand: card/selection counts.
func (m *Model) handStrip() string {
	return dimStyle.Render(fmt.Sprintf("▣ hand    %d cards · %d selected", len(m.hand()), len(m.sel)))
}

// ── Help bar ─────────────────────────────────────────────────────────────────

func (m *Model) helpView() string {
	switch m.zoom {
	case zoomOut:
		return dimStyle.Render("↑↓ panes   ←→ split details   enter zoom in   i details   q quit")
	case zoomIn:
		switch m.focus {
		case boardFocus:
			return dimStyle.Render("←→ card   ↑↓ switch board   tab zoom out   q quit")
		case logFocus, infoFocus:
			return dimStyle.Render("←→ pane   ↑↓ scroll   tab zoom out   q quit")
		case handFocus:
			base := []string{"i details", "tab zoom out", "q quit"}
			if m.g.Phase == "game_over" || !m.isTurn(m.me) {
				return dimStyle.Render("←→ move   " + strings.Join(base, "  "))
			}
			// Your turn — show only relevant keys based on selection count.
			n := len(m.sel)
			var parts []string
			if n == 0 {
				parts = []string{"space select", "1-5 pick", "esc clear"}
			} else {
				parts = []string{"space unselect"}
				if n == 1 {
					parts = append(parts, "h/l shift")
				} else if n == 2 {
					parts = append(parts, "x swap")
				}
				parts = append(parts, "enter play", "esc back")
			}
			if n <= 1 && m.g.Phase != "game_over" {
				parts = append(parts, "e end")
			}
			parts = append(parts, base...)
			return dimStyle.Render(strings.Join(parts, "  "))
		}
	}
	return dimStyle.Render("q quit")
}
