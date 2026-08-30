# TUI Contract

Boundaries for every unit in the v2 TUI, in three parts:

1. **Core** — the interfaces and mechanisms everything else is built on
2. **Features** — implementations that sit on the core without touching it
3. **Composition** — how the pieces wire up, and the litmus test

Rule of the house: if an implementation needs something the core doesn't
offer, the CORE changes first — features never reach around a contract.

---

# Part 1 — Core

## The whole design on one screen

```
behavioral units:           Client · Panels · Screens(Menu/Shop) · App(pump)
core contracts:             Panel{HandleKey, View} + optional Activatable
                            Screen{HandleKey, View} — full scene, not a keyboard leaf
mechanism (App-internal):   Keyboard, pump, send-door
data (not behavior):        steps/jumps tables, leaf-meta table, layout tables
pure functions:             controls, evfmt, animStrip, place(), mover fn, carddb
state (exhaustive below):   world, events, cursor, keys{focus,zoomed}, sent[2],
                            mode, width, started, toast
```

The Keyboard is App machinery, not a fourth unit: it holds two ints plus
tables, routes keys, and knows nothing else. Everything it decides could be
re-typed as data.

## Principles

1. **The pump.** One loop drives everything: poll, merge, decide, act.
   Human keys already acted fire-and-forget; the mover decides when fresh
   truth lands; results arrive on the next poll. There are no other data paths.
2. **Server is truth.** Polls return full state + events. The TUI renders,
   never computes game facts.
3. **One networker.** Only root's `send` creates network calls.
4. **State lives where behavior lives.** A panel's caret and scroll offsets
   live in that panel. The world lives in the App. Never cross.
5. **Render, don't remember.** Everything derivable per frame is computed in
   `View` from `(world, ownState)` — both handed in as arguments. No unit
   stores the world.
6. **Chrome is composition.** Borders, focus colors, geometry come from the
   layout tables at render time. Panels draw content into a given box size.
7. **Controls know nothing.** A control is a shape-rendering function: no
   game knowledge, no keymap, no state.

## Data-flow guarantees (why drift is impossible)

Not conventions — mechanisms. Each is enforced by shape, not discipline:

1. **One goroutine.** Bubble Tea serializes Update and View. Two writers
   never race; every state transition happens between messages.
2. **The world is immutable in practice.** Each poll builds a fresh struct;
   `merge` swaps the pointer atomically. Nothing ever mutates a snapshot in
   place, so readers can never see a half-updated game.
3. **Single-writer per piece of state.** `world`/`events`/`cursor`: merge
   only. Keyboard ints: keyboard only. Panel locals: that panel's own
   `HandleKey` only. No code path writes anyone else's state.
4. **Selection references immutable IDs, not positions.** Hand positions
   shift on every draw/play; card IDs never do. A selection that outlives
   the cards it names filters itself out at read time — it cannot point at
   the wrong card.
5. **Locals are shape-validated at read.** Any panel-local index or
   permutation is checked against the current world when used and reset when
   it no longer fits. Stale state is detected, not trusted.

## Principles of time

- The server log is **append-only and prefix-stable**. The client assumes
  `poll[n]` events extend `poll[n-1]` events without rewriting them. Fresh
  events = `resp.Events[len(seen):]`.
- **Merge order is fixed** (it is the only multi-write site):
  dedupe → swap world → append events → advance cursor → unzoom check.
- Before the first merge, `world` is nil. Every panel read nil-guards
  (empty render, `Active=false`, no action).
- The first merge replays the tail of history through the animation strip
  once. Intended context, not a bug.
- Scrubbing replays **animations over the current world**. Turning the board
  itself back in time is a different, future feature (the engine's
  `Replay(from)` could serve it); the two must not be conflated.

## `Panel` — the behavioral core

Two methods. A panel IS something that acts and renders; nothing more is
required to be one.

```go
type Panel interface {
    // Act on a key. Called only when this panel holds the keyboard
    // (focused AND zoomed). Mutates only the panel's OWN interaction
    // state. Returns an action for the App to send, or nil.
    HandleKey(g *api.GameState, k string) *api.Action

    // Render content into w×h. Pure function of (world, own state, size).
    // No border, no title, no position — chrome is added by layout.
    View(g *api.GameState, w, h int) string
}
```

Rules:

| Rule |
|---|
| The world is a PARAMETER, never a field. Panels hold zero snapshot references |
| Constructed with immutable config (`NewHand(me int)`, `NewInfo(lens)`) — behavior and injected pure readers only. Titles and help strings live in the leaf-meta table (composition side); the interface carries neither |
| Owns its interaction state and NOTHING else about the app |
| Never imports root, other panels, or `Client` |
| Reads any slice of `g` it was built to read; mutates none of it |
| Emits `*api.Action` upward — the ONLY thing leaving a panel. No callbacks outward, no channels. (Inbound constructor-injected pure readers like Info's lens are the exception: root-wired, read-only, no game knowledge) |

Because `g` is passed through, there is no sync lifecycle: staleness is
impossible by construction. Clamping and validation happen at read time.

### `Screen` — a full scene, not a keyboard leaf

`Menu` and `Shop` share Panel's two-method contract but are NOT keyboard
leaves. They render the whole frame and own the input for entire modes
(`menu`, `shop`); App routes to them via the `mode` switch, never through the
Keyboard/focus/zoom topology.

```go
type Screen interface {
    HandleKey(g *api.GameState, k string) *api.Action
    View(g *api.GameState, w, h int) string
}
```

Same shape as `Panel`, different role — the split is why Menu/Shop don't take a
leaf + steps row, and why a keyboard leaf must satisfy `Panel`, not `Screen`.
Constructors still return concrete `*Menu`/`*Shop` so App (and tests) can reach
their `SetPresets`/`SetVisit`/`SetToast` loaders, which are NOT on the
interface.

### `Activatable` — optional capability

```go
type Activatable interface {
    Active(g *api.GameState) bool   // false = nothing to interact with
}
```

Keyboard type-asserts; absent means always true. Concrete rule today:
hand ≥1 card, board ≥1 card on either side, log/info always true. Nil
world → false.

### `Action` as intent

Panels emit `*api.Action` (the api package's own type). It already carries
everything (`Player`, `Type`, `Payload`). Panels leave identity unset — the
send-door stamps it. A parallel `Intent` type would be a 1:1 translation
layer; skipped.

## `Keyboard` — who holds the keys

Root package, one small file, no game knowledge beyond the Panel contract,
testable standalone.

```go
type Keyboard struct {
    leaves []Panel                                  // [board, log, info, hand]
    meta   []LeafMeta                               // {Title, Help} per leaf
    focus  int                                      // which leaf holds the keyboard
    zoomed bool                                      // false: browsing; true: inside one
    active func(p Panel, g *api.GameState) bool     // Activatable probe; nil = always true
}
```

Dispatch, complete:

```go
func (kb *Keyboard) HandleKey(g *api.GameState, k string) *api.Action {
    switch {
    case kb.zoomed && isExit(k):             // esc/tab — leave the panel
        kb.zoomed = false
    case !kb.zoomed && isEnter(k):           // enter/tab — enter the panel
        if kb.active(kb.focused(), g) { kb.zoomed = true }
    case !kb.zoomed:                         // arrows browse via table
        kb.focus = steps[kb.focus][k]
    default:                                 // zoomed: the leaf decides
        return kb.focused().HandleKey(g, k)
    }
    return nil
}

// Shortcut keys; the root tries Jump BEFORE HandleKey:
func (kb *Keyboard) Jump(k string, g *api.GameState) bool {
    j, ok := jumps[k]
    if !ok { return false }
    kb.focus, kb.zoomed = j.leaf, true       // explicit shortcut: no active check
    return true
}
```

- `steps` — literal `map[focus]map[key]focus`. The nav topology AS DATA.
  Adding a leaf = one row here.
- `jumps` — literal `map[key]{leaf}`. Shortcuts like `i` (jump to info,
  zoomed) from anywhere. Same data style as `steps`. Jumps bypass the
  active check — a shortcut is an explicit user command.
- Key consumption order is fixed: quit → transport → jump → delegate.
  Root globals are quit (`q`/`ctrl+c`) and transport (`,`/`.`) — both act on
  App-owned state and never reach the keyboard. Overview mode eats
  arrows/enter/tab/esc; zoomed mode eats only exit keys.
- Sub-pane rule: the keyboard routes BETWEEN panels, never within one.
  Log↔info = keyboard (separate panels). You↔enemy = board panel (one panel,
  two rows). Test: separate `Panel` implementations → keyboard's edge;
  otherwise their parent's.

## `App` — the pump

Owns: `Client`, `world`, `events`, `cursor`, `Keyboard`, mover function,
layout tables, toast, lifecycle flags. Forbidden: panel internals, input
routing, rendering panel content.

Every game-action and poll word lands in ONE message type — `serverDone` for
poll payloads and send acknowledgments. The screens add their own load types
(`menuLoadedMsg`, `shopLoadedMsg`, `shopActionResultMsg`).

```go
type serverDone struct {
    resp *api.ReplayResp   // non-nil: a poll result
    err  error             // non-nil: a send was rejected (or poll failed)
}
```

The door is per-player, so a bot request in flight never swallows a human
keypress (or vice versa):

```go
func (app *App) send(who int, a *api.Action) tea.Cmd {
    if a == nil || app.sent[who] { return nil }  // that player's door is closed
    app.sent[who] = true
    a.Player = who                               // identity stamped HERE, nowhere else
    return app.dispatch(func() tea.Msg {         // ONLY birthplace of network
        _, err := app.client.Do(app.GameID, *a)
        return serverDone{err: err}
    })
}
```

`send` RETURNS the dispatch cmd and callers must return it into the tea loop —
a discarded cmd means the action never reaches the server (the dead-send bug
this contract fixed). Both call sites (mover branch in `serverDone`, KeyMsg
default) return it.

Doors reopen when any `serverDone` lands (first line of that handler). While
closed, that player's further sends drop silently — the next decide retries,
and the server rejects stale actions anyway. Human dispatch and the mover are
symmetric: same door, same stamps, truth arrives via the next poll.

The mover is an injected function, not a unit — swap it later (LLM opponent)
without touching anything. It names the player it acts for, which is what
makes spectate (auto-play both sides) a configuration, not a code path:

```go
type Mover func(g *api.GameState) (player int, a *api.Action)
```

Pacing (not acting on every tick) is policy inside the mover — it may count
polls if it wants a delay. The core stays clock-free. Concrete movers today:

- `HumanMover(every)` — human (P0) plays manually; bot (P1) acts every Nth
  poll.
- `BothSides()` — acts for `g.CurrentTurn` on every poll (spectate).
- `RandomBot(every)` — paces like HumanMover, acts every Nth poll.

They all route through `playListAction`, which plays up to `maxPlayPerTurn`
(5) hand cards per turn and emits `end_turn` when the hand is empty.

## State budget (exhaustive)

Two tiers. Shared state lives at the composition level and flows DOWN as
arguments. Panel-local state lives inside each panel's private struct,
never crosses out (only `*api.Action` returns leave), and appears below
ONLY so the total stays auditable — this is a ceiling, not a shared pool.

```
shared    world       latest snapshot                App (passed into every call)
shared    events      append-only event list         App
shared    cursor      animation head (see Part 2)    App
shared    keys        focus int + zoomed bool        Keyboard
shared    sent        [2]bool, one door per player   App (via send)
shared    width/height, started, startErr            App/layout

local     sel []string (card IDs), caret,            Hand — invisible outside
          lastSelID string, perm []int
local     logScroll       int                        Log — invisible outside
local     infoScroll      int                        Info — invisible outside
local     side, hovered idx                          Board — invisible outside
```

Anything not listed must be derivable per frame. Adding a line here is a
contract change.

---

# Part 2 — Features

Each feature below consumes ONLY Part 1. None may reach into another
feature's internals; shared knowledge goes through pure functions both call.

## `api` — transport

`Client` + types (`GameState`, `Player`, `Card`, `Event`, `Action`,
`ReplayResp`) + JSON. Transport only: no UI concepts, no retry policy (the
pump decides when to call). One of the three behavioral units, but its
contract is boring on purpose.

**Main game loop = TWO posted events** (decided with engine):

- `game_start` — via `POST /api/quickstart` (new deck / resume).
- `play_hand` — via `POST /api/games/{id}/action` with
  `payload: { hand_indices, hand_order?, discard_indices? }`:
  1. `discard_indices` (optional): indices into the CURRENT hand, discarded
     before any reorder.
  2. `hand_order` (optional): desired full-hand order by card ID; unlisted
     cards keep relative order and are appended (partial lists never destroy
     the hand).
  3. `hand_indices`: cards to play, indexed into the post-discard,
     post-reorder hand, in play order. Empty = pass — there is NO separate
     `end_turn` or `discard` event type.

Legacy `end_turn` / `discard_hand_card` provider decisions are translated to
`play_hand` by the testharness runner; the API itself rejects them.
`play_hand` also carries the legacy `EventDiscard`/`EventTurnEnd` triggers
internally (ghosts etc.) — the engine derives them, clients never post them.

## `carddb` — static metadata

Loads `card_data.json`; exposes `Name / Icon / Score / Color / Description /
Def` as pure lookups. Any unit may import it. The one shared service —
legitimate because it is static data, not volatile state.

## Controls (`ui` package) — dumb shapes

Stateless functions; every input passed in, every output returned.

| Control | Inputs | Output |
|---|---|---|
| `ChipList` | items (label, style), caret index, selection set, stride/width | rendered rows + caret-row math |
| `CardDesc` | card def, box width/height, scroll offset | rendered description content |
| `Scroller` | lines, offset, viewport height | visible window |
| `Chrome` | title, focused flag, content, width (+optional height) | boxed panel, border/focus color applied |
| text helpers | strings + widths | padded/wrapped/truncated strings |

Forbidden: `GameState`, `Card`, focus, keymaps, state, importing `api`.
Today's duplicated renderers (3 chip-row variants, 2 card-desc variants)
collapse into these.

## `evfmt` — one event-format table

```go
// panel package; consumed by Log (column 1) and animation strip (column 2)
func Format(ev api.Event) (logLine, animText string)
```

One table instead of two drifting switches. Pure.

## Animation + the replay cursor

Two strips, one cursor, one job per mode:

```
cursor == len(events)   → playing (live): time-based FLOAT
cursor <  len(events)   → scrubbing: deterministic LADDER
```

The cursor is one int: merge keeps it at the tail while live; the player
holds it behind the tail while scrubbing. Transport keys `,` (back) / `.`
(forward) are ROOT globals — they call `app.scrub(±1)` before any routing,
because the cursor is App-owned state; the keyboard never touches it.

### Live float (`panel.Anim`)

Live play is a real float, not a row swap: each fresh event gets a birth time
(`Anim.Tail` staggers multi-event batches — a `play_hand` ack of play + draw
+ discard enters one event at a time), and `Anim.Strip(events, cursor, w, h,
now)` maps age → row so text is born on the bottom row, rises, fades, and
exits at the top after `FloatLife` (~2.5s). Side tags (`🧑`/`🤖`) in evfmt
mark whose event floats — opponent plays are visibly their own. The float is
the only time-bearing code in the panel layer.

### Scrub ladder (`AnimStrip`)

Scrubbing has no clock: re-watch is deterministic, so the uitest harness can
snapshot-test it exactly. Event age = distance behind the cursor (the newest
pre-cursor event is age 0 on the bottom row, fading upward); `Anim.Strip`
falls back to this ladder whenever `cursor < len(events)`, padded with dots
to the box height. Same `(events, cursor)` → identical bytes, no `time.Now`
in this path.

Boundary note: scrubbing re-plays event ANIMATIONS over the current world.
It does not rewind the board. World time-travel (watch the board as of 10
events ago) is a separate future feature the engine's `Replay(from)` already
supports; if built, it gets its own contract section.

## The four panels

Thin wrappers over controls plus one or two ints each — except Hand, which
rightly carries the game's real interaction semantics.

### `Hand` — `NewHand(me int)`

| | |
|---|---|
| Owns | `sel map[string]bool` (card IDs), caret index, local `cards` copy with DisplayOrder |
| Emits | `play_hand` (indices + full `hand_order` derived from current world at emit time); empty indices = pass, play_hand alone ends the turn |
| Exposes | `FocusedCard(g) *api.Card` — the first selected card, else nil (root wires this as Info's lens) |

Selection is per-turn intent: `sync` clears `sel` whenever the hand changes
(played / drawn out / opponent effects), so stale IDs can't silently eat the
5-slot cap across turns.
| Notes | h/l shifts a single selected card WITHOUT chasing the caret; x swaps two. There is no `reordered` flag: every play carries the full order. |

Why selection is card IDs: hand positions shift on every draw and play; IDs
never change. A selection that outlives its cards filters itself out at read
time (`sel` keeps only IDs still present) — it cannot silently come to mean
the wrong cards. The same property keeps `lastSelID` pinned across draws.

Turn safety is emit-time, not state: `HandleKey` returns a play/end action
only when `g.CurrentTurn == me`. A stale selection lingering into the
opponent's turn is harmless — the server would reject the action anyway, and
the selection is still valid for the player's next turn.

`perm` is a display-order permutation over the CURRENT hand. At read time it
must match the hand's length exactly; any mismatch (cards came or went)
resets it to identity. Shape-validated, never trusted.

### `Board` — `NewBoard()`

| | |
|---|---|
| Owns | active side (you/enemy), hovered card index |
| Emits | nothing today (inspection only) |
| Notes | You↔enemy switching happens HERE (sub-pane rule). Hover clamps at read time. |

### `Log` — `NewLog()`

| | |
|---|---|
| Owns | scrollback offset (0 = pinned newest) |
| Renders | evfmt column 1 through Scroller |

### `Info` — `NewInfo(lens func(g) *api.Card)`

| | |
|---|---|
| Owns | description scroll offset |
| Receives | nothing at runtime — the lens is injected once at construction |
| Renders | CardDesc control over `lens(g)` |

The lens is the ONE sibling bridge, and it is wiring, not messaging: the
root constructs Info with `hand.FocusedCard` as a pure reader. Info never
knows Hand exists; the card can never go stale because it is computed at
render time; `merge` has one less line. This inbound-reader exception is why
the "no callbacks" rule is scoped to the EMIT path.

## Layout — tables, not code

A table mapping regions to geometry (which box, what size, where) plus one
pure function:

```go
place(contents map[Region]string, keys *Keyboard) string
```

Applies Chrome (borders, focus color from `keys.focus`/`keys.zoomed`),
positions boxes, produces collapsed strips when zoomed (mode visible in one
glance). Zoomed-strip contents = a second table. Adding a region = adding a
row; no logic changes.

---

# Part 3 — Composition

## Wiring

```go
func NewApp(client *api.Client, me int) *App {
    hand  := panel.NewHand(me)
    board := panel.NewBoard()
    log   := panel.NewLog(...)
    info  := panel.NewInfo(panel.Lens(hand.FocusedCard))   // the one bridge
    menu  := panel.NewMenu()
    shop  := panel.NewShop()

    // Titles and help are composition data — one row per leaf, same order.
    meta := []LeafMeta{
        {"🏰 BOARD", boardHelp}, {"📜 LOG", logHelp},
        {"💡 INFO", infoHelp},   {"🃏 HAND", handHelp},
    }
    app := &App{
        client: client,
        world:  nil,
        events: nil,
        cursor: 0,
        mover:  HumanMover(3),                   // injected; LLM bot swaps here
        menu:   menu, shop: shop,                // Screens, routed via mode switch
        layout: DefaultLayout,                   // tables
        mode:   "menu",
    }
    app.keys = NewKeyboard([]Panel{board, log, info, hand}, meta, isActive)
    return app
}
```

`menu`/`shop` are `panel.Screen` fields. App routes input by `mode`: `"menu"`
and `"shop"` reach the Screen directly, `"game"` reaches the Keyboard. `q`
quits in menu/game; in shop it falls through to `panel/shop.go`'s handler
(`exit_shop`), and `esc` there is the List's BackKey exit.

Adding a panel = construct it, add a leaf + steps row + jumps entry (if it
wants a shortcut) + meta row + layout row. Five declarative edits, zero logic
changes. Deleting one compiles with a stub.

## Update — the pump, in seven cases

`serverDone` still carries poll payloads and send acknowledgments, but the two
Screens get their own load messages, so the switch is seven cases (WindowSize,
Tick, serverDone, menuLoadedMsg, shopLoadedMsg, shopActionResultMsg, KeyMsg).
Shape:

```go
func (app *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.WindowSizeMsg:
        app.layout.Resize(msg.Width, msg.Height)

    case TickMsg:
        return app, tea.Batch(nextTick(), app.poll())

    case serverDone:
        app.sent = [2]bool{}                      // all doors reopen FIRST
        if msg.err != nil && !suppressed(msg.err) { app.toast = msg.err.Error() }
        if msg.resp != nil {
            app.merge(msg.resp)
            if app.world.Phase == "game_over" && app.mode == "game" && !app.spectate {
                app.mode = "shop"                 // auto-transition: game → shop
                return app, loadShop(app)
            }
            if p, a := app.mover(app.world); a != nil {
                return app, app.send(p, a)        // mover decides on fresh truth
            }
        }

    case menuLoadedMsg:        // load presets into the Menu Screen
        app.menu.(*panel.Menu).SetPresets(msg.presets, msg.err)
    case shopLoadedMsg:       // load a merchant visit into the Shop Screen
        app.shop.(*panel.Shop).SetVisit(msg.visit, msg.contacts, msg.coins, msg.collection, msg.err)
    case shopActionResultMsg: // a shop buy/exit landed
        app.shop.(*panel.Shop).SetVisit(...)
        if msg.result != nil { app.shop.(*panel.Shop).SetToast(msg.result.Message) }

    case tea.KeyMsg:
        k := msg.String()
        switch {
        case k == "ctrl+c":
            return app, tea.Quit                 // the ONLY global quit
        case k == "q" && (app.mode == "menu" || app.mode == "game"):
            return app, tea.Quit                 // q scoped to menu/game
        case k == "," || k == ".":
            app.scrub(k)                         // transport: App-owned cursor
        case app.keys.Jump(k, app.world):        // `i` etc. — shortcut jumps
        default:
            var a *api.Action
            switch app.mode {                    // route by mode
            case "menu": a = app.menu.HandleKey(app.world, k)
            case "shop": a = app.shop.HandleKey(app.world, k)
            default:    a = app.keys.HandleKey(app.world, k)
            }
            if a != nil {
                case menu selection: return app, app.startGameWithPreset(...)
                case shop action:   return app, app.handleShopAction(a)
                default:            return app, app.send(app.me, a)
            }
        }
    }
    return app, nil
}
```

Details elided for shape. The load-msg cases assert back to concrete
`*panel.Menu`/`*panel.Shop` because the data-injection setters are NOT on the
Screen interface. `send` and `merge` per Part 1. `q` reaches the Shop's exit
handler in shop mode (no global quit there). Moving the mode on game-over is
the one place App changes `mode` other than explicit actions.

Read-through now:

- What mutates state? `merge` (shared) and each panel's own `HandleKey`
  (local). Nothing else — no render-path writes anywhere.
- Who talks HTTP? `send` plus the screen-load cmds (`startGameWithPreset`,
  `handleShopAction`, merchant/contact fetchers).
- Who routes input? `mode` (menu/shop) then `keys` (game). Geometry? tables.
- Human and mover are symmetric doors. Truth arrives via the next poll.
- `q` quits only in menu/game; in shop it reaches the Shop's exit handler.
- A frame is a pure function of `(world, events, cursor, keys, panel/screen
  locals)`. Same inputs, same pixels — testable by snapshot.

- What mutates state? `merge` (shared) and each panel's own `HandleKey`
  (local). Nothing else — no render-path writes anywhere.
- Who talks HTTP? `send`. Who routes input? `keys` (after root's
  quit/transport/jump). Who knows geometry? layout tables. Siblings? One
  constructor line.
- Human and mover are symmetric doors. Truth arrives via the next poll.
- Adding a keybinding = one panel file + its meta-row help string.
- A frame is a pure function of `(world, events, cursor, keys, panel
  locals)`. Same inputs, same pixels — testable by snapshot.

## Worked trace — one play, end to end

```
user: enter (hand zoomed, 2 cards selected)
  keys → Hand.HandleKey: guards CurrentTurn==me, derives indices+order
         from CURRENT world, returns play_hand action
  send(me, a): my door closes, HTTP dispatches
user: space (toggles another card while request is in the air)
  keys → Hand.HandleKey mutates sel (IDs) — display intent only,
         the in-flight action is unaffected
RTT:  serverDone{err:nil} → doors reopen. World not yet updated.
≤100ms tick → poll → serverDone{resp} → merge:
  fresh events sliced by prefix rule; world swapped atomically;
  cursor advances onto the new events; animStrip plays "Farmer ▶ +2⚡";
  Hand re-derives: played IDs are gone, sel filters itself,
  perm resets (length mismatch), caret clamps — all at read time.
mover: sees opponent's turn, returns their action through their door.
```

No step required remembering what any other step did.

## Invariants (PR checklist)

1. Only `send` touches the network; only key dispatch and the mover call it.
2. `Update` has seven cases. A new one needs a contract amendment.
3. Panel structs contain zero fields owned by another unit; zero snapshot refs.
4. `merge` is the only writer of shared state, in the fixed order.
5. Render path performs zero writes; a frame is a pure function.
6. Controls compile without importing `api`.
7. `Keyboard` compiles and tests without `Client` or real game states.
8. Deleting any single panel compiles (with a stub).
9. Every keybinding change touches exactly one panel file plus its meta-row
   help string. Nothing else.
10. Nothing in the render path reads the wall clock; frames are reproducible.
11. No timers exist except the pump tick.
12. All panel reads nil-guard the world.

## Deferred to the engine

Client machinery that exists only to compensate for engine behavior — filed
so the compensation stays visible:

1. Engine double-emits `card_played` (anim + trigger, same CardID) → client
   dedupes. Emit once → dedupe dies.
2. `score_update` carries running totals → client diffs for animation text.
   Emit deltas → the diff dies.

(Former ask #3 — turn-boundary event for selection clearing — is GONE: the
ID-based selection made it unnecessary.)

None blocking; the client works either way.

## Open items

1. Zoomed-mode strip contents (which collapsed rows appear) — layout impl
   detail; contract requires only "mode visible in one glance."
2. `end_turn` placement: currently `e` inside Hand. Revisit if a second
   action-taking panel appears.
3. World time-travel replay (board as of N events ago via `Replay(from)`) —
   deliberately out of scope; scrubbing is animation-only by contract.
