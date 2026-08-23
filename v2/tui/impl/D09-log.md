# D09 — log panel

Package: `tui/panel` · Builds on: D03, D06, D07 · Port from: `tui/view.go` `logView` (body only — title moves to Chrome)

## API

```go
type Log struct {
    scroll int                    // 0 = pinned to newest
    events func() []api.Event     // injected reader (wiring, not messaging)
}

func NewLog(events func() []api.Event) *Log   // root wires: func() []api.Event { return app.events }
func (l *Log) HandleKey(g *api.GameState, k string) *api.Action  // down/j scroll back +1, up/k return -1 (floor 0), else nil
func (l *Log) View(g *api.GameState, w, h int) string            // body lines via ui.Scroller
```

## Rules

1. Lines = `Format(ev)` col 1 for every event (NOT just visible ones) — the
   Scroller does the windowing. Skip empty logLines.
2. scroll never < 0; effective offset = min(scroll, maxVisible). Rendered
   window shows `h` lines ending `scroll` events back from the newest.
3. Nil g or zero events → single dim line "(no events yet)".
4. Always returns nil actions; always active (`Active` not implemented).
5. Body only: no border, no "📜 LOG" title (layout/Chrome owns it).

## Tests

- `TestScrollPinsNewest`: scroll=0 shows the last h formatted events.
- `TestScrollBack`: scroll=1 drops the newest event out.
- `TestScrollClamp`: scroll=999 == scroll=max.
- `TestNilWorld`: View(nil,…) renders "(no events yet)" without panic.
- `TestKeysOnlyScroll`: every key except up/k/down/j returns nil action and
  still adjusts nothing else.

## Done when

`go test ./panel/ -run Log` green.
