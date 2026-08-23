package ui

import "github.com/charmbracelet/lipgloss"

// Shared palette for the v2 TUI's dumb shapes. Values are ported verbatim
// from legacy tui/view.go so goldens stay byte-stable across the cutover.
var (
	// Title is the bright card-name / brand style.
	Title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	// Head is a panel title when its region does NOT have focus.
	Head = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("63"))
	// FocusHead is a panel title when its region HAS focus (focus color 119).
	FocusHead = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("119"))
	// Dim is secondary text: meta lines, empty-state notes, help bar.
	Dim = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	// Body is plain descriptive text inside info boxes.
	Body = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))

	// Box is the plain rounded panel: border + 1-cell side padding.
	Box = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(0, 1)

	// FocusColor marks whichever panel owns the keyboard.
	FocusColor = lipgloss.Color("119")
)
