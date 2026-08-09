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

	selChip   = lipgloss.NewStyle().Background(lipgloss.Color("57")).Foreground(lipgloss.Color("15")).Bold(true).Padding(0, 1)
	chip      = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Padding(0, 1)
	cardBoard = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)
	cardBoardSel = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true).
			Background(lipgloss.Color("22"))
	caret = lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Bold(true)

	floaterStyles = []lipgloss.Style{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("226")),  // age 0: bright
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")),  // age 1: mid
		lipgloss.NewStyle().Foreground(lipgloss.Color("243")),             // age 2: fading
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
	board := m.boardView()
	anim := m.animView()
	log := m.logView()
	help := m.helpView()

	return strings.Join([]string{header, board, anim, log, help, m.errMsg}, "\n")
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

func (m *Model) boardView() string {
	enemy := boxStyle.Render(
		headStyle.Render("👾 ENEMY (P1 · bot)") + "\n" +
			dimStyle.Render(scoreBar(m.g.Player[1].Score)) + "\n\n" +
			renderBoard(m.g.Player[1].Board, false),
	)
	you := boxStyle.Render(
		headStyle.Render("🧑 YOU (P0 · phil)") + "\n" +
			dimStyle.Render(scoreBar(m.g.Player[0].Score)) + "\n\n" +
			renderBoard(m.g.Player[0].Board, true),
	)
	hand := boxStyle.Render(
		headStyle.Render("🃏 HAND") + "  " +
			dimStyle.Render(fmt.Sprintf("plays %d/%d", m.g.Player[0].PlaysUsed, m.g.Player[0].MaxPlays)) +
			"\n\n" +
			m.handView(),
	)
	return lipgloss.JoinVertical(lipgloss.Left, enemy, you, hand)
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

// handView renders selectable hand chips with a caret under the selection.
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
		if i == m.sel {
			chips = append(chips, selChip.Render(label))
		} else {
			chips = append(chips, chip.Render(label))
		}
	}
	row := strings.Join(chips, " ")

	// Caret row: a ▲ under the number of the selected chip. Each chip renders
	// chipWidth cells + 1 cell of style padding each side, joined by one space.
	caretPos := m.sel*(chipWidth+3) + 1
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
	return boxStyle.Render(sb.String())
}

// ── Event log ────────────────────────────────────────────────────────────────

func (m *Model) logView() string {
	var sb strings.Builder
	sb.WriteString(headStyle.Render("📜 LOG"))

	start := 0
	if len(m.events) > maxLogLines {
		start = len(m.events) - maxLogLines
	}
	for _, ev := range m.events[start:] {
		if d := describeEvent(ev); d != "" {
			sb.WriteString("\n▸ " + d)
		}
	}
	return boxStyle.Render(sb.String())
}

func describeEvent(ev Event) string {
	switch ev.Type {
	case "card_played":
		return fmt.Sprintf("P%d played %s", ev.Player, ev.Detail)
	case "card_scored":
		return fmt.Sprintf("+%s ⚡", ev.Detail)
	case "card_expired":
		return ev.Detail + " expired 💨"
	case "card_drawn":
		return "drew " + ev.Detail
	case "turn_end":
		return "→ turn " + ev.Detail
	case "game_over":
		return "🏆 " + ev.Detail
	case "deck_exhausted":
		return "🏳 " + ev.Detail
	default:
		return ""
	}
}

// ── Help bar ─────────────────────────────────────────────────────────────────

func (m *Model) helpView() string {
	if m.isTurn(m.me) && m.g.Phase != "game_over" {
		return dimStyle.Render("←→ / 1-9 select   enter play   e end turn   q quit")
	}
	if m.g.Phase == "game_over" {
		return dimStyle.Render("game over — q to quit")
	}
	return dimStyle.Render("🤖 bot thinking…")
}
