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

	// HandChip is a plain hand-chip label (legacy view.go chip).
	HandChip = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Padding(0, 1)
	// SelChip marks the selected / hovered chip (legacy view.go selChip).
	SelChip = lipgloss.NewStyle().Background(lipgloss.Color("57")).Foreground(lipgloss.Color("15")).Bold(true).Padding(0, 1)
	// BoardChip styles an active board's un-hovered cards (legacy cardBoard).
	BoardChip = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)

	// FocusColor marks whichever panel owns the keyboard.
	FocusColor = lipgloss.Color("119")

	// Semantic colors for cross-panel reuse (affordability, status, merchant types)
	Success = lipgloss.NewStyle().Foreground(lipgloss.Color("46"))   // green
	Error   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))  // red
	Warning = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))  // orange
	Info    = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))   // blue
)
