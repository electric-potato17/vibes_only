# TUI — Work Queue

Scoped fix/feature tasks. One task per file. Each self-contained, testable, lands alone.

Branch: `tui/play-loop`. Worktree: `/Users/phil/cardgame/cardgame-tui-playloop/v2`.

Task list below. Priorities: P0 (breaks play), P1 (should fix), P2 (nice).

---

## Task 01 — Fix global `q` exit in shop mode

**Priority:** P0 · **Where:** `app/app.go:220-221`

`App.Update` catches `k == "q"`/`ctrl+c` globally, before any mode routing. So in shop mode `q` quits the whole app instead of emitting `ShopActionType exit_shop` → back to menu. Shop's "q exit" help is therefore a lie; the menu→game→shop→menu loop cannot complete.

**Fix:** only quit on `ctrl+c` globally. Scope `q` to game mode. Shop already handles `q` in `panel/shop.go HandleKey` (emits `exit_shop`). Menu has no quit binding — it needs one (`q` → quit, or leave menu without quit).

**Verify:**
- Standalone `go build ./...`
- `go test ./tui/...`
- Harness: drive into shop, press `q`, assert return to menu (see Task 05 for harness pattern)

---

## Task 02 — End-to-end harness test: menu → game → shop → menu

**Priority:** P0 · **Files:** `harness/uitest_test.go` (new test fn)

The play loop regression tests don't exist yet. Need one test that drives the real App through the whole loop and asserts each transition:

1. Menu boots, shows `▶ Balanced Starter`.
2. `enter` → game mode, `YOUR TURN` visible.
3. Play enough to reach `game_over`. Hard to reach by playing out a full match in a timed test — **call the mover in a loop** or make the bot deck win fast. Simplest: drive `app.mover` directly in the test to end the game, or expose a test hook.
4. On `game_over`, App auto-transitions to shop (`mode == "shop"`, `SetVisit` called). Assert merchant name shows.
5. Press `q` (after Task 01) → menu. Assert presets show again.

**Why now:** proves the whole loop; without it Tasks 01/06/07 regress silently.

---

## Task 03 — Rename `Menu`/`Shop` to first-class `Screen`s

**Priority:** P1 · **Files:** `app/app.go`, `panel/menu.go`, `panel/shop.go`, `panel/panel.go`

`Menu` and `Shop` satisfy `Panel` but bypass the keyboard topology entirely — App routes them via a `mode` switch. That's a second, implicit navigation system.

**Fix:** introduce `Screen` contract — same methods as `Panel`, different role — and have `Menu`/`Shop` implement it. Keep `Panel` for the 4 keyboard leaves (board/log/info/hand). Naming makes the two roles explicit, documents why Menu/Shop don't go through Keyboard.

```go
// panel/panel.go
// Screen = a full-screen scene like Panel, but NOT a keyboard leaf.
type Screen interface {
    HandleKey(g *api.GameState, k string) *api.Action
    View(g *api.GameState, w, h int) string
}
```

Menu/Shop change their receiver types + constructor return types; App's `mode` switch fields become `Screen`s. No behavior change.

**Verify:** build, panel tests. No new logic.

---

## Task 04 — Slice `ListItem` further / remove dead fields

**Priority:** P2 · **Files:** `panel/list.go`, `panel/shop.go`, `panel/menu.go`

**Current** `ListItem` = `Header / Content / OnSelect`. All items implement `Content` even when they can't expand (serviceItem, contactItem return `""`). And the `Content()` builder is redundant for menu — `presetItem.Content` builds card list.

**Optional:** split into `HeaderOnSelect` base + optional `Expandable` interface (`{ Content() string }`).

```go
type ListItem interface {
    Header() string
    OnSelect() *api.Action
}
type Expandable interface { Content() string }
```

List checks `if x, ok := item.(Expandable); ok`. Below is a reusable pattern, not a bug. Do **only if** it reads cleaner than the current `Content() string` no-op everywhere.

**Verify:** `go test ./panel/`.

---

## Task 05 — `q`/`esc` handling in `List` vs consumer

**Priority:** P1 · **Files:** `panel/list.go`, `panel/shop.go`, `panel/menu.go`

`List.HandleKey` doesn't know about `q`/`esc`. Consumers bolt on their own (Shop: `q` → exit, `c` toggles, esc in contacts). Menu has **no** `esc`/`q` handling. So the "Escape collapses section" isn't consistent: `esc` does nothing in menu, semi-works in shop.

**Define** a small optional contract on `ListItem` so the List can emit app-directed actions:

```go
type BackKey interface {
    OnExit() *api.Action // q or esc pressed on root
}
```

Or keep it simple: let consumers keep their `q`/`c`/`esc` pre- and post-processing as they already do, and just document the split. The real bug is Task 2 — **scoping quit to game** — which makes `q` reach the consumer's handler for shop/menu.

**Verify:** harness menu→game→shop→menu after Task 5.

---

## Task 06 — Patch stale `README` / `CONTRACT.md` docs

**Priority:** P2 · **Files:** `README.md`, `tui/CONTRACT.md`

Both describe the old bubble semantics & `RandomBot()` (auto-play everywhere). Post-refactor reality:
- `HumanMover(3)` — human P0 plays manually, bot P1 auto-plays every 3 polls.
- `MenuItem`/`ListItem` (list component) description.
- Menu/Shop are Screens (after Task 3).` While testing is green; contract is stale — the doc now actively misleads the next dev.

**Verify:** N/A (doc lint + `go test`).

---

## Task 07 — `shop_test.go` and `menu_test.go` bit-rot

**Priority:** P0 (blocked to later) · **Files:** `panel/menu_test.go`, `panel/shop_test.go`

These were already rewritten for the List API this session, but are **thin**: assert selection only, no expand/collapse vs `right`/`left`, no `Enter`-on-open behavior, no `OnSelect` flows for owned vs available contacts, no `Content`/expand rendering. They were the last failing tests. Good coverage exists for `List` in a new `list_test.go` next.

**Verify:** `go test ./panel/`, `go vet ./panel/`.

---

## Task 08 — Optionally add tests for `HarnessWithKey` fix

**Priority:** P2 · **File:** `harness/uitest_test.go`

Regression test for the input-reader fix (was: `io.EOF` on empty buffer tore down the reader goroutine at startup, so later `Keys()` dropped). Assert `d.Keys("enter")` actually delivers a `tea.KeyMsg` to the model — the toy-model pattern in the debug test proved it. A small `TestInputDelivery` closes the gap.

---

## Summary / ordering

1. Task 02 (hang harness end-to-end) — proves loop, catches 01/06 regressions.
2. Task 01 (fix global `q` quit) — unblocks real loop exit.
3. Task 05 (q/esc through List) — finish the keyboard contract.
4. Task 03 (Screen rename) — architecture clarity, no behavior change.
5. Task 08 (input-delivery test) — guard harness.
6. Task 07 (panel tests) — coverage depth.
7. Task 06 (docs) — stale contract.

**Do not touch** the game engine (`v2/game/`, `v2/api/`) — rule. TUI-only.