# Implementation Docs — Build Order

One doc per unit of `../CONTRACT.md`. Give a small LLM: **its doc + CONTRACT.md
+ the port-from files listed in the doc. Nothing else is needed.**

## Conventions (apply to every doc)

- Module path: `github.com/phil/cardgame/v2`. New packages live under `v2/tui/`.
- Docs pin BEHAVIOR and TESTS. Internal helper names are free.
- Tests are table-driven where inputs vary; no wall clock anywhere (deterministic
  frames); every read nil-guards the world.
- Run: `cd v2/tui && go test ./...`
- Legacy code (current `model.go`, `view.go`, `api.go`) stays compiling until
  D16 flips `main.go`. Do not edit legacy files except to READ them for porting.
- After each doc: build + test the touched package AND `go vet ./...`.

## Dependency graph

```
D01 text ──┬── D02 chiplist ──┐
           └── D03 boxctrls ──┤
D04 carddb ────────────────────┤
D05 api ──┬── D06 panel-contract ── D07 evfmt ── D08 anim ──┐
          │                          D09 log ────────────────┤
          │                          D10 info ───────────────┤
          │                          D11 board ──────────────┼── D15 layout+header ── D16 app-pump ── D17 mover+harness
          │                          D12 hand-core ── D13 hand-view ─┤                       │
          │                          D14 keyboard ───────────────────┘───────────────────────┘
```

## Order

| # | Doc | Package | Depends on |
|---|-----|---------|-----------|
| D01 | text helpers | tui/ui | — |
| D02 | chiplist | tui/ui | D01 |
| D03 | box controls (scroller, carddesc, chrome) | tui/ui | D01 |
| D04 | carddb | tui/carddb | — |
| D05 | api transport | tui/api | — |
| D06 | panel contract types | tui/panel | D05 |
| D07 | evfmt | tui/panel | D05 |
| D08 | animation strip + cursor | tui/panel | D07 |
| D09 | log panel | tui/panel | D03, D07, D06 |
| D10 | info panel | tui/panel | D03, D06 |
| D11 | board panel | tui/panel | D02, D03, D04, D06 |
| D12 | hand core (state ops) | tui/panel | D06 |
| D13 | hand view + keymap | tui/panel | D02, D12 |
| D14 | keyboard | tui (root) | D06 |
| D15 | layout + header | tui (root) | D03, D06, D08 |
| D16 | app pump + wiring | tui (root) | everything |
| D17 | mover + uitest harness | tui (root) | D16 |

## Migration

D01–D15 are additive: new packages grow beside legacy code; nothing breaks.
D16 introduces the new `App` behind a flag or direct cutover; once e2e passes,
delete `model.go`, `view.go`, and the parts of `api.go` that moved.
