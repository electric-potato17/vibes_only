// Package ui holds the v2 TUI's dumb shapes: stateless render controls and
// pure text helpers. Per CONTRACT (Part 2, Controls) nothing in this package
// knows about GameState, cards, keys, or state — every input is passed in,
// every output is returned.
package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// width reports s's display width in terminal cells: ANSI escapes are
// ignored, emoji and other wide characters count as 2. Package-internal:
// D01 pins the public API to Pad/Wrap/Truncate; the D02/D03 controls in
// this package call it for layout math. Never use len() for layout —
// always go through cell width.
func width(s string) int {
	return lipgloss.Width(s)
}

// Pad pads s with spaces to exactly w cells, or hard-truncates it (no
// ellipsis) when it already fills w. w <= 0 pads to nothing: the result is
// empty.
//
// Ported from legacy tui/view.go pad.
func Pad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	sw := width(s)
	if sw >= w {
		return ansi.Truncate(s, w, "")
	}
	return s + strings.Repeat(" ", w-sw)
}

// Wrap breaks s into lines of at most w cells, greedily filling on
// whitespace (strings.Fields semantics: runs collapse to single spaces).
// A word longer than w sits on its own line — words are never split.
// Empty input yields one empty line.
//
// w <= 0 returns the input as a single line, unmodified (legacy behavior).
//
// Ported from legacy tui/view.go wrapText.
func Wrap(s string, w int) []string {
	if w <= 0 {
		return []string{s}
	}
	words := strings.Fields(s)
	var lines []string
	cur := ""
	for _, word := range words {
		if cur == "" {
			cur = word
		} else if width(cur)+1+width(word) <= w {
			cur += " " + word
		} else {
			lines = append(lines, cur)
			cur = word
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

// Truncate cuts s to at most w cells, appending tail only when a cut
// actually happened (a string that fits — exactly or under — is returned
// untouched). The tail counts against w, so the result is always <= w; if
// the tail alone exceeds w the result is empty. w <= 0 yields "".
//
// Backed by charmbracelet/x/ansi: ANSI codes are never broken and wide
// characters are measured in cells.
func Truncate(s string, w int, tail string) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, tail)
}
