# TUI Cleanup — Structural Fix

**Date:** 2026-08-24
**Branch:** `tui/play-loop`
**Worktree:** `/Users/phil/cardgame/cardgame-tui-playloop/v2`
**Status:** Design — awaiting user approval
**Rule:** TUI-only. Never touch `v2/game/`, `v2/api/` (engine).

## Context

The TUI's last cleanup pass landed Tasks 01–08 from `docs/TASKS.md`. The
play-loop works (`TestPlayLoop` green), the harness delivers keys, the
Panel/Screen/List split is correct. But a code review surfaced 8 structural
issues that the cleanup did not address.

This spec covers 4 of them — the structural ones. The other 4 are
explicitly out of scope.

## In scope

| # | Issue | Surface |
|---|-------|---------|
| 1 | `api/client.go` mixes gameplay and merchant | 324 lines, 2 surfaces |
| 2 | `panel/shop.go` carries merchant domain (silent lie risk) | 345 lines, 4 jobs |
| 6 | `App` is a 23-field god object with a hand-rolled mode switch | routing, identity, state all mixed |
| 8 | Tests cover implementations, not contracts | interface drift hides behind green tests |

## Out of scope (deferred)

| # | Issue | Why deferred |
|---|-------|--------------|
| 3 | `List.clampSel` mutation in `View` | Cosmetic refactor; tests pass; not currently biting. Future cleanup. |
| 4 | `Hand` tri-state selection | Edge-case bug (empty-hand `MoveCaret`); fix is one-line clamp. Future cleanup. |
| 5 | `Layout` magic numbers | Risk is regression, not correctness; comment-marked "legacy". Future cleanup. |
| 7 | Harness `wait` parser bug | A single regression; covers a script. Future cleanup. |

These four are listed here so a future session can pick them up. The
deliberate exclusion is not an oversight.

---

## Design

### Section 1 — Split `tui/api/client.go` (issue #1)

**Today:** `tui/api/client.go` has 324 lines: gameplay (`Quickstart`,
`QuickstartWithPreset`, `State`, `Do`, `Presets`, `Action`, `GameState`,
`ReplayResp`, `Side`, `Card`, `Event`, `PresetDeck`) and merchant
(`MerchantType`, `MerchantServiceType`, 6 constants, `MerchantVisit`,
`MerchantService`, `ServiceResult`, `MerchantContact`, 6 methods).

**Change:** split into two files in the same package, both using the
existing `*Client` receiver. No package change. No behavior change.

```
tui/api/
  client.go        # Client struct, post/get helpers, gameplay methods
  gameplay.go      # GameState, Action, ReplayResp, PresetDeck + methods
  merchant.go      # merchant types + Get/Execute/Buy methods
```

**Why this shape, not a sub-package:**

- The two surfaces share `Client.hc` and the `post`/`get` helpers. A
  sub-package would force a public `doRequest` method, leaking the
  helper.
- No outside code constructs `*api.MerchantType` or depends on the
  merchant methods directly except `app/app.go` and `panel/shop.go`.
  Both call methods, not types — file-scoped split moves them to the
  same import.
- Constants `MerchantPeddler`, `ServiceBuyPack`, etc. are unused in the
  TUI (verified by grep — only used in `client.go` and engine tests
  in `store/`). They move with the types; no caller breaks.

**Tests:** move the merchant client tests from `client_test.go` to
`merchant_test.go`. Add no new tests; the round-trip tests already
cover both halves.

**Risk:** zero. Pure file move + receiver split. Diff is
rearrangement.

---

### Section 2 — Move merchant domain out of `panel/shop.go` (issue #2)

**Today:** `panel/shop.go` (345 lines) has:
- The `Shop` screen state
- `serviceItem`, `packItem`, `contactItem` (the row types)
- **Merchant domain data:** `contactCatalog` (6 hard-coded contacts with
  costs, descriptions, effects), `contactName`, `checkReq`, `getPackCards`
  (4 hard-coded pack tables), `merchantStyle`

The `contactCatalog` and `getPackCards` are silent-lie risks: the TUI
renders "Fence visits twice as often" and "starter pack: farmer×3,
knight×2" from a hand-rolled mirror of server data. If the server adds
a contact or pack, the TUI continues to render the old set.

**Change:** move the domain data into a sibling file. The screen keeps
its rendering.

```
tui/panel/
  shop.go         # Shop screen + serviceItem/packItem/contactItem (render only)
  shop_data.go    # contactCatalog, contactName, checkReq,
                  # getPackCards, merchantStyle
```

**Bigger structural fix (deferred but worth noting):** the
`contactCatalog` data should ultimately come from the server over the
`/api/contacts/catalog` endpoint. That endpoint does not exist
yet — adding it would be an engine change, which is forbidden.
So for this cleanup we only **relocate** the data; we do not change
where it comes from. A future task can introduce the server endpoint
and have the TUI drop `shop_data.go` entirely.

**What stays in `shop.go`:** the screen struct, the three item types,
the mode toggle, the view composition. None of these change shape —
just file boundaries.

**Tests:** `panel/shop_test.go` already exists and covers all three
item types. No new tests.

**Risk:** zero. Pure relocation.

---

### Section 3 — Introduce a Router (issue #6)

**Today:** `App` (569 lines) has 23 fields and a 7-case `Update`. The
`tea.KeyMsg` case hand-rolls a mode switch:

```go
case tea.KeyMsg:
    k := msg.String()
    switch {
    case k == "ctrl+c":
        return app, tea.Quit
    case k == "q" && (app.mode == "menu" || app.mode == "game"):
        return app, tea.Quit
    default:
        var a *api.Action
        switch app.mode {
        case "menu": a = app.menu.HandleKey(...)
        case "shop": a = app.shop.HandleKey(...)
        default:     a = app.keys.HandleKey(...)
        }
        ...
    }
```

The `q` check duplicates mode knowledge (App knows what `menu` and
`game` are), and adding any new screen requires editing both the
`q` case and the `switch app.mode` case.

**Change:** introduce a `Router` value that owns routing logic. `App`
becomes a state-holder + pump; `Router` decides who gets the key.

```go
// app/router.go

// Router dispatches keys and actions to the current screen. It owns
// the screen list and the active index; quit semantics are declared
// per-screen.
type Router struct {
    screens []Screen            // ordered: menu, game, shop, ...
    active  int
    onQuit  func() tea.Cmd      // global quit handler (ctrl+c always)
}

// SetActive changes the current screen. Caller rebuilds the screen
// pointer if needed (e.g., after server response changes the world).
func (r *Router) SetActive(i int) { r.active = i }

// HandleKey runs the key through the active screen's key handler.
// ctrl+c ALWAYS quits. q is owned by the screen — the router never
// intercepts it. This eliminates the dual mode switch.
func (r *Router) HandleKey(g *api.GameState, k string) *api.Action {
    if k == "ctrl+c" {
        return nil // caller (App) sees no action and quits
    }
    return r.screens[r.active].HandleKey(g, k)
}

// IsQuit is true when ctrl+c was the last key. App's Update
// checks this; nothing else does.
func (r *Router) IsQuit(k string) bool { return k == "ctrl+c" }
```

The Screen interface stays in `panel/panel.go` (it already exists).
The Router is the single place that knows "menu quits, game quits,
shop exits to menu." The screens declare their own behavior via
their existing `HandleKey` return value; the Router just delivers.

**App's `Update` becomes a 4-case pump:**

```go
case tea.KeyMsg:
    if app.router.IsQuit(msg.String()) {
        return app, tea.Quit
    }
    a := app.router.HandleKey(app.world, msg.String())
    if a == nil { return app, nil }
    return app, app.dispatchAction(a)
```

`dispatchAction` is the existing `handleShopAction` /
`startGameWithPreset` / `send` dispatch, but now it owns the
type-switch on `a.Type` once. No `app.mode` checks anywhere in App.

**Where quit semantics move:**

- `q` in menu: `Menu.HandleKey` returns a `MenuQuitAction` (new sentinel
  type) → App sees it, calls `tea.Quit`.
- `q` in game: `Keyboard.HandleKey` returns a new `GameQuitAction`
  → App sees it, calls `tea.Quit`.
- `q` in shop: already returns `exit_shop` action → App routes back
  to menu via the existing dispatch.

Or, simpler: keep the screens returning their existing actions and
have App hold a `quitHandlers map[string]bool` keyed by `a.Type`. The
Router then just delivers keys; App still owns "this action means
quit."

**The simpler version is what we ship:**

```go
// app/router.go
type Router struct {
    active int
}

func (r *Router) Active() int { return r.active }
func (r *Router) SetActive(i int) { r.active = i }

// DeliverKey gives the active screen the key. No quit interception
// here — the screen's HandleKey returns the action; App interprets.
func (r *Router) DeliverKey(g *api.GameState, k string) *api.Action {
    if s := r.screen(); s != nil {
        return s.HandleKey(g, k)
    }
    return nil
}

func (r *Router) screen() Screen { ... } // looks up the active screen
```

The screen list still lives on App (because App owns the concrete
`*Menu`, `*Shop`); Router just indexes into it. Adding a 4th screen
is one line: append to the list, set `active` in the right place.

**The q split moves into the screens, where it already conceptually
lives:** Menu owns "q quits the menu," Keyboard owns "q quits the
game," Shop owns "q exits the shop." App stops being the keeper of
the rule.

**Tests:** Add a `TestRouter` table test (see Section 4). Existing
`app_test.go` (if any) and `harness/uitest_test.go` continue to pass
because the externally-observable behavior is unchanged.

**Risk:** medium. The 7-case `Update` shrinks, but the q-split logic
has to be rewritten. The end-to-end test (`TestPlayLoop`) is the
gate — if menu→game→shop→menu still works, the refactor is correct.

---

### Section 4 — Add a contract test (issue #8)

**Today:** Tests cover implementations. `panel/list_test.go` tests
the specific `List` struct's behavior; `panel/menu_test.go` tests
`Menu`; `app/keyboard_test.go` tests `Keyboard`. There is no test
that says "every `Screen` I implement satisfies the contract the
Router depends on." The compile-time assertion
`var _ Screen = (*Menu)(nil)` is a structural check; the contract
test is a behavioral one.

**Change:** Add one table-driven test file per interface:

```
tui/panel/contract_test.go
```

It walks every `Screen` implementation the package exposes
(collected by `range screens` over a list the test file maintains),
and asserts:

1. **Empty-world contract:** `View(nil, 80, 24)` returns a non-empty
   string (or an explicitly-empty "loading" sentinel — not a crash).
2. **Unknown-key contract:** `HandleKey(nil, "junk")` returns
   `nil` or a documented action; never panics.
3. **Active contract (if `Activatable`):** `Active(nil)` returns
   `false` (nil-safe).

The screen list is enumerated manually in the test file. When a
new screen is added, the developer adds one line; CI catches if
the new screen violates a contract.

```
tui/panel/contract_test.go

var allScreens = []struct {
    name string
    new  func() Screen
}{
    {"Menu", func() Screen { return NewMenu() }},
    {"Shop", func() Screen { return NewShop() }},
}

func TestScreenContract_EmptyWorld(t *testing.T) {
    for _, s := range allScreens {
        t.Run(s.name, func(t *testing.T) {
            view := s.new().View(nil, 80, 24)
            if view == "" {
                t.Errorf("Screen %s: empty-world view is empty", s.name)
            }
        })
    }
}
```

The same pattern for `Panel` (in `panel/contract_test.go` or
`panel/panel_test.go`) covers the four leaves (board, log, info, hand).

**Why a test, not a Go interface method:** A method like
`ContractCheck()` would force every implementation to define it,
which is a compile-time check, not a behavioral one. The test
exercises the *behavior* the contract promises, which is what
regressions actually break.

**Tests:** the new contract test file is the only addition. The
table starts with 2 screens; grows by 1 line per new screen.

**Risk:** zero. Pure addition.

---

## Implementation order

The four changes are mostly independent. Dependencies:

1. **#2 (split shop.go)** — independent, no callers move.
2. **#1 (split client.go)** — independent, no callers move.
3. **#4 (contract test)** — independent, asserts against current API.
4. **#3 (Router)** — depends on understanding the existing q split;
   the contract test gives confidence the screens still behave.

**Order:** 2 → 1 → 4 → 3. Or any order. Each is its own commit.

**Commits:**

1. `tui: split merchant domain out of panel/shop.go`
2. `tui: split api/client.go into gameplay + merchant files`
3. `tui: add Screen and Panel contract tests`
4. `tui: introduce Router, remove mode switch from App.Update`

---

## Testing strategy (per section)

| Section | Test added | Test moved | Test modified | Gate |
|---------|-----------|-----------|--------------|------|
| 2 | none | none | none | `go test ./panel/`, `go vet` |
| 1 | none | merchant tests to `merchant_test.go` | `client_test.go` shrinks | `go test ./api/`, `go test ./harness/` |
| 4 | `contract_test.go` | none | none | `go test ./panel/` green, table shows 2/4 screens + 4 leaves |
| 3 | `router_test.go` | none | `app_test.go` may need update | `TestPlayLoop` green; contract test green |

The end-to-end gate is `go test ./...` plus
`harness/uitest_test.go::TestPlayLoop` for every change. Behavior
is preserved.

---

## What this spec explicitly does NOT do

- **Does not** introduce a new server endpoint for the merchant contact
  catalog. Engine changes are forbidden.
- **Does not** change behavior of the q split — only relocates the
  rule from `App.Update` to per-screen `HandleKey`.
- **Does not** refactor `List`, `Hand`, `Layout`, or the harness.
  Those are out of scope (see table at top).
- **Does not** add a `ContractCheck()` method to interfaces; the
  contract test is a separate file with a table.
- **Does not** introduce a sub-package. The split is file-scoped.

---

## Verification

After all four changes land:

```
cd /Users/phil/cardgame/cardgame-tui-playloop/v2/tui
go build ./...
go test ./...
go vet ./panel/ ./app/ ./api/ ./harness/
```

All must be green. `TestPlayLoop` must complete in under 1s (no
regression in the play loop). The play loop is the single
behavioral assertion of correctness.

---

## Open questions for the user

1. **Section 3, q split:** do you want the screens to return a
   `MenuQuitAction` / `GameQuitAction` sentinel, or a `quitHandlers`
   map on App? The map is simpler but adds one piece of state;
   the sentinels are cleaner but add two new types.
2. **Section 4, the table:** should the contract test cover `Panel`
   (the 4 leaves) in the same file, or a separate file? Same file
   is fine; the suggestion is a single `contract_test.go` per
   interface.
3. **Out-of-scope items:** confirm the four deferred issues stay
   out. None of them block the structural cleanup.
