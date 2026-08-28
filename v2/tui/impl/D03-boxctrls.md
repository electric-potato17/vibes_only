# D03 — box controls: scroller, carddesc, chrome

Package: `tui/ui` · Builds on: D01 · Port from: `tui/view.go` (`logView` window slice, `infoView` body, `boxStyle`, `infoBoxStyle`, focus-border swap)

Three stateless shapes. No game types.

## API

```go
// Scroller: visible window of lines at offset off (0 = top), viewport h.
func Scroller(lines []string, off, h int) []string

type Desc struct {
    Icon, Name, Meta, Body string
}

// CardDesc: icon+name line, meta line, wrapped body scrolled to off,
// vertically padded to exactly h lines. This is the info-window content.
func CardDesc(d Desc, w, h, off int) string

// Chrome: rounded border + optional title line + padding. focused swaps the
// border to the focus color. w = inner width; h <= 0 means auto height.
func Chrome(title string, focused bool, content string, w, h int) string
```

Legacy style facts to preserve: `chipWidth=14`; info box padding `(1,2)`;
plain boxes padding `(0,1)`; border rounded; focus color `119`; title uses
the bold title style; dim meta.

## Rules

1. `Scroller`: clamp `off` into `[0, max(0,len(lines)-h)]`, return `lines[off:off+h]`,
   pad with empty strings to exactly h.
2. `CardDesc`: wrap body with `Wrap(body, w-4)`; slice by `off`; pad to h
   lines total (title+meta consume 2). Off beyond length → empty tail.
3. `Chrome` renders title INSIDE the top border area as its own first line
   followed by blank spacing line — match legacy `regionHead + "\n\n"` look.
   Focused → `BorderForeground(focusColor)`.
4. None of these hold state or take offsets from anywhere but args.

## Tests

- `TestScrollerClamp`: off=-5, off=999 both render sane windows.
- `TestScrollerPad`: 3 lines h=6 → 6 lines out.
- `TestCardDescScroll`: body wraps to 10 lines, h=5 → off 0 and off 5 show
  disjoint windows; off 99 shows blanks.
- `TestCardDescHeightStable`: different bodies, same h → same rendered line count.
- `TestChromeFocusColor`: focused vs not differ only in border color codes.

## Done when

`go test ./ui/` green; imports lipgloss only.
