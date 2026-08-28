package ui

import "strings"

// Scroller returns the visible window of lines at offset off (0 = top) with
// a viewport of h lines. off is clamped into [0, max(0, len(lines)-h)]; the
// window is padded with empty strings to exactly h lines so callers can rely
// on a stable height. h <= 0 yields nothing.
func Scroller(lines []string, off, h int) []string {
	if h <= 0 {
		return nil
	}
	off = min(max(off, 0), max(0, len(lines)-h))
	end := min(off+h, len(lines))
	win := append([]string(nil), lines[off:end]...)
	for len(win) < h {
		win = append(win, "")
	}
	return win
}

// Desc is the raw fields of a card description box. CardDesc shapes it; the
// caller decides where it lands.
type Desc struct {
	Icon string
	Name string
	Meta string // one dim summary line, pre-formatted (e.g. "score 2  ⌛ 3")
	Body string // long text, wrapped by CardDesc
}

// CardDesc renders a Desc as the info-window content: an icon+name title
// line, a dim meta line, then the body wrapped to w-4 cells and scrolled to
// offset off (0 = top), vertically padded to exactly h lines total. off
// beyond the wrapped body shows an empty tail. h <= 0 means auto height: the
// whole body, unpadded.
func CardDesc(d Desc, w, h, off int) string {
	title := Title.Render(strings.TrimSpace(d.Icon + " " + d.Name))
	meta := Dim.Render(d.Meta)
	wrapped := Wrap(d.Body, w-4)

	var bodyH int
	if h <= 0 {
		bodyH = len(wrapped)
	} else {
		bodyH = max(0, h-2) // title + meta consume two lines
	}

	lines := []string{title, meta}
	lines = append(lines, Scroller(wrapped, off, bodyH)...)
	return strings.Join(lines, "\n")
}

// Chrome wraps content in the plain rounded panel: optional title line inside
// the border (its own line plus one blank spacing line — the legacy
// regionHead + "\n\n" look), focused swaps both the title and the border to
// the focus color. w is the box's content width including its 1-cell side
// padding (text occupies w-2); h <= 0 means auto height.
func Chrome(title string, focused bool, content string, w, h int) string {
	st := Box
	head := Head
	if focused {
		st = st.BorderForeground(FocusColor)
		head = FocusHead
	}
	if title != "" {
		content = head.Render(title) + "\n\n" + content
	}
	st = st.Width(w)
	if h > 0 {
		st = st.Height(h)
	}
	return st.Render(content)
}
