# D07 — evfmt

Package: `tui/panel` · Builds on: D05, D06 · Port from: `tui/view.go` `describeEvent`, `tui/model.go` `addFloaters` text map + `dedupEvents`

ONE table for event presentation. Two consumers: Log (col 1) and animation
strip (col 2).

## API

```go
// Format maps an event to its two presentations. Silent events return
// ("", "").
func Format(ev api.Event) (logLine, animText string)

// Dedupe collapses consecutive duplicate animation emits (the engine's
// double card_played). Compare type|player|cardID|detail.
func Dedupe(events []api.Event) []api.Event

// AnimText computes the strip text for a score event by diffing the running
// total (ev.Detail) against prevTotal, returning text + the new total.
// Non-score events pass through Format's animText with prevTotal unchanged.
func AnimText(ev api.Event, prevTotal int) (text string, nextTotal int)
```

## Pinned strings (port verbatim from legacy)

| Type | logLine | animText |
|---|---|---|
| card_played | `P%d played %s ▶` | `%s ▶` |
| score_update | `P%d score ⚡%s` | via AnimText: `+%d ⚡` (skip if delta 0 → "") |
| card_expired | `%s expired 💨` | `%s 💨` |
| card_drawn | `P%d drew %s 📥` | `📥 %s` |
| card_discarded | `P%d discarded %s 🗑` | `%s 🗑` |
| turn_end | `→ turn %s` | "" |
| deck_exhausted | `🔄 %s` | `🔄 %s` |
| game_over | `🏆 %s` | `🏆 %s` |
| hand_reordered / score_gained / unknown | "" | "" |

Note: legacy `turn_end` had NO animText and legacy floater map had no
`turn_end` entry — preserved here.

## Rules

1. Pure functions only. No state between calls except AnimText's explicit
   total threading.
2. Delta limitation is DOCUMENTED: totals before the visible window are
   unknown to the strip; it folds from wherever its window starts.

## Tests

- Table test over every row above (both columns).
- `TestDedupe`: consecutive twin card_played collapses; non-adjacent twins
  survive; distinct details survive.
- `TestAnimTextDelta`: prev=10 detail="13" → "+3 ⚡", 13. Detail="10" → "",
  10.

## Done when

`go test ./panel/ -run TestFormat -run TestDedupe...` green.
