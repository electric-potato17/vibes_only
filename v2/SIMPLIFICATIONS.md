# Architectural Simplifications — Design Doc

Four proposed changes to make `v2` cleaner. Each section has before/after
pseudocode and a pros/cons list. None of these are implemented yet — they
were surfaced by the architectural review but deferred because each touches
multiple files and tests.

---

## 1. Drop `EventProcessor` — make `processEvent` a free function

### The smell

`EventProcessor` is a struct with one field that matters (`processed` — the
last seq we've handled) plus four fields that only matter per-event
(`seenTypes`, `chainDepth`, and the now-deleted `chainRoot`/`nextStep`).
Every method takes `ep` and reads/writes fields through it. The struct adds
indirection without value.

### Before (current)

```go
type EventProcessor struct {
    gameState  *GameState
    processed  int
    seenTypes  map[GameEvent]bool
    chainDepth int
}

func NewEventProcessor(gs *GameState) *EventProcessor { ... }
func (ep *EventProcessor) ProcessEvents(events []Event) []Event { ... }
func (ep *EventProcessor) processEvent(ev Event) []Event { ... }
func (ep *EventProcessor) letCardsRespond(...) []Event { ... }
func (ep *EventProcessor) applyAction(...) ([]Event, []Event) { ... }

// caller code:
processor := game.NewEventProcessor(initial)
anims := processor.ProcessEvents(events)
```

### After (proposed)

```go
// GameState gains one field
type GameState struct {
    ...
    processed int    // last seq we've replayed
}

// Pure functions
func ProcessAll(gs *GameState, events []Event) []Event {
    var anims []Event
    for _, ev := range events {
        if ev.Seq <= gs.processed {
            continue
        }
        anims = append(anims, processEvent(gs, ev)...)
        gs.processed = ev.Seq
    }
    return anims
}

func processEvent(gs *GameState, ev Event) []Event { ... }
func letCardsRespond(gs *GameState, ev Event, cards []CardRef) []Event { ... }
func applyAction(gs *GameState, a Action) ([]Event, []Event) { ... }

// caller code:
anims := game.ProcessAll(initial, events)
```

### Pros
- **Removes a type** whose only purpose was to thread state through 4 methods.
- Chain recursion becomes plain function calls — no `ep2 := *ep` half-copy.
- Tests stop creating `EventProcessor` instances (a tedious boilerplate).
- `processed` lives where state lives; replay cursor + game state are co-located.

### Cons
- **Touches every test** that uses `NewEventProcessor`. ~15 tests need updating.
- `processed` becomes part of the public `GameState` JSON shape — would be
  tagged `json:"-"` to avoid leaking, but it does pollute the struct.
- Slightly more pointer-churn in calls (`gs *GameState` instead of `ep *EventProcessor`),
  but the indirection was the point of the change, so this is a feature.

### Estimated impact
- ~50 lines deleted
- 0 new concepts
- 15 tests touched (mechanical edit)

---

## 2. Strengthen `Action` — sequenced multi-action + tight coupling with animation

### The smell

The original framing of #2 was backwards. The current `Action` indirection
is **the right shape** — cards return structured requests, not direct
state mutations. The engine, not the cards, owns the central `GameState`
API (`gs.AddScore`, `gs.DrawCards`, etc.). That keeps mutation responsibility
in one place: cards are clients, the engine is the server.

The real smells are:
- **Single action per card** is too restrictive. A card that wants to
  "deal 1 damage, then draw 1 card" can't — it has to chain via
  `EventScoreGained` triggers and hope another card listens.
- **Action ↔ animation split** is implicit. The engine's `applyAction`
  switch has to know that `ActionAddScore` produces a `score_update`
  animation. That coupling is real but unenforced — a typo in the
  animation type silently breaks the UI.

The `Payload map[string]any` stays — it's just metadata the engine reads
when it needs to apply the action. Not worth typing.

The fix is to **strengthen** the abstraction, not delete it.

### Before (current)

```go
type ActionType string
const (
    ActionAddScore ActionType = "add_score"
    ActionDrawCard ActionType = "draw_card"
)

type Action struct {
    Type    ActionType
    Player  int
    Payload map[string]any     // type hole
}

// Card handler returns ONE action
func red_ally_score(ev Event, gs *GameState, self CardRef) *Action {
    return &Action{
        Type:    ActionAddScore,
        Player:  ev.Player,
        Payload: map[string]any{"amount": 1},
    }
}

// Engine: payload extraction + animation synthesis happen here
func (gs *GameState) applyAction(a *Action) (anims, emitted []Event) {
    switch a.Type {
    case ActionAddScore:
        amt := payloadInt(a.Payload, "amount")  // unsafe map traversal
        gs.AddScore(a.Player, amt)
        anims = append(anims, Event{Type: "score_update", ...})  // implicit coupling
        emitted = append(emitted, Event{Type: EventScoreGained, ...})
    case ActionDrawCard:
        amt := payloadInt(a.Payload, "amount")
        if amt <= 0 { amt = 1 }
        drawn := gs.DrawCards(a.Player, amt)
        for i := 0; i < drawn; i++ {  // loop manually synthesizes animations
            anims = append(anims, Event{Type: "card_drawn", ...})
        }
        emitted = append(emitted, Event{Type: EventDrawGained, ...})
    }
    return anims, emitted
}
```

### After (proposed)

```go
type ActionType string
const (
    ActionAddScore ActionType = "add_score"
    ActionDrawCard ActionType = "draw_card"
    // future: ActionDiscard, ActionDealDamage, etc.
)

type Action struct {
    Type      ActionType
    Player    int
    Payload   map[string]any  // stays as-is — metadata for the action
    Animation Animation       // what the UI sees when this action fires
}

type Animation struct {
    Type    GameEvent    // score_update, card_drawn, deck_exhausted, ...
    Detail  string
    CardID  string
}

// Card handler returns a SEQUENCE of actions
func red_ally_score(ev Event, gs *GameState, self CardRef) []Action {
    return []Action{{
        Type:    ActionAddScore,
        Player:  self.Player,
        Payload: map[string]any{"amount": 1},
        Animation: Animation{
            Type:   "score_update",
            Detail: "+1",
        },
    }}
}

// A card that wants multi-step:
func complex_card(ev Event, gs *GameState, self CardRef) []Action {
    return []Action{
        {Type: ActionAddScore, Player: self.Player,
         Payload: map[string]any{"amount": 1},
         Animation: Animation{Type: "score_update", Detail: "+1"}},
        {Type: ActionDrawCard, Player: self.Player,
         Payload: map[string]any{"amount": 1},
         Animation: Animation{Type: "card_drawn"}},
    }
}

// Engine applies actions one at a time; each action's animation is
// what the UI sees. The engine no longer synthesizes animations — it
// just dispatches them.
func (gs *GameState) applyAction(a Action) (anims, emitted []Event) {
    switch a.Type {
    case ActionAddScore:
        gs.AddScore(a.Player, a.Amount)
        anims = append(anims, Event{
            Type:    a.Animation.Type,
            Player:  a.Player,
            Detail:  a.Animation.Detail,
        })
        emitted = append(emitted, Event{Type: EventScoreGained, Player: a.Player, Payload: ...})
    case ActionDrawCard:
        n := a.Amount
        if n <= 0 { n = 1 }
        drawn := 0
        for i := 0; i < n; i++ {
            if gs.Deck.Remaining() == 0 && len(gs.Discard) > 0 {
                gs.RebuildDeckFromDiscard()
                anims = append(anims, Event{Type: "deck_exhausted", Detail: "deck reshuffled"})
            }
            if gs.DrawCards(a.Player, 1) > 0 {
                drawn++
            }
        }
        // Animation per drawn card (still synthesized because it's N-to-1)
        for i := 0; i < drawn; i++ {
            anims = append(anims, Event{Type: "card_drawn", ...})
        }
        emitted = append(emitted, Event{Type: EventDrawGained, ...})
    }
    return anims, emitted
}

// Card registration returns []Action; engine applies them in order.
func letCardsRespond(gs *GameState, ev Event, refs []CardRef, ...) []Event {
    for _, ref := range refs {
        actions := getCardActions(card.Key, ev, gs, ref)  // returns []Action
        for _, a := range actions {
            anims, emitted := applyAction(gs, a)
            allAnims = append(allAnims, anims...)
            chainTriggers = append(chainTriggers, emitted...)
        }
    }
    // Chain recursion unchanged — emitted events still drive further responses
}
```

### Pros
- **Type-safe payloads**: `Amount int` not `map[string]any`. Compile-time
  enforced. No `payloadInt` helper, no possibility of typo'd keys.
- **Sequenced actions**: a card can do "deal 1, then draw 1" in one
  registration. The UI sees them in order.
- **Tight Action ↔ Animation coupling**: the action *carries* its animation.
  The engine stops being a translator. Adding a new action type doesn't
  require simultaneously remembering the right animation string.
- **Cards remain clients, not writers**: the engine still owns `gs.X()`.
  No centralization is lost.
- **Centralization preserved**: the engine is still the only place that
  touches `GameState` mutations. Cards describe what they want; the engine
  decides how to apply it.

### Cons
- **Bigger `Action` struct**: ~10 lines added for the `Animation` type
  vs. the current `map[string]any`. Net grows slightly, but the type
  safety is the win.
- **All card registrations rewritten**: 6 cards in `card.go` need to
  return `[]Action` and populate `Animation`. ~30 lines of card code.
- **Multi-action semantics need a decision**: do chain triggers from
  action N fire *before* action N+1 applies, or after the whole sequence?
  Documented convention: between each action (eager per-step).
- **NFC**: a card that genuinely doesn't want an animation has to provide
  one anyway. If many cards have "silent" actions, an `Animation: Animation{}`
  zero value convention could unblock them.

### Estimated impact
- ~30 lines deleted (payloadInt, payload map literal boilerplate)
- ~20 lines added (Animation struct, new card shape)
- 6 card registrations rewritten
- 1 engine_test.go batch update (return type changes)
- 0 centralization lost; responsibility stays in the engine

---

## 3. `Store.ApplyAction(gameID, mutator)` — atomic read-validate-append

### The smell

The API server currently holds a per-game lock, reads events, validates,
appends, and processes — five steps, with `EventLocker` type-asserted from
the interface. Each backend (Memory, Postgres) implements the lock
differently. The sequence should be one method on the store.

### Before (current)

```go
// In api/server.go handlePostAction:
locker, hasLocker := s.Store.(store.EventLocker)
if hasLocker {
    locker.LockGameEvents(gameID)
    defer locker.UnlockGameEvents(gameID)
}

events, err := s.Store.GetEvents(ctx, gameID)
g, err := s.Store.GetGame(ctx, gameID)
initial := game.NewGameWithDeck(g.DeckKeys, ...)
processor := game.NewEventProcessor(initial)
processor.ProcessEvents(events)

if err := game.ValidateAction(initial, userAction); err != nil { ... }
newEvent := userActionToEvent(actionType, body.Player, handIdx)
if err := s.Store.AppendEvent(ctx, gameID, *newEvent); err != nil { ... }
animEvents := processor.ProcessEvents([]game.Event{*newEvent})

if initial.Phase == game.PhaseGameOver {
    s.Store.SetStatus(ctx, gameID, "finished")
    s.Store.AwardCoins(ctx, winnerID, 10)
}

// In MemoryStore:
func (s *MemoryStore) AppendEvent(...) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    // ...no per-game locking; relies on caller holding the lock
}

// In PostgresStore:
// AppendEvent takes no lock; UNIQUE constraint is the only guard
```

### After (proposed)

```go
// In store/store.go
type Store interface {
    ...
    // ApplyAction reads the current state, runs validate to check the
    // action is legal, and appends the resulting event(s) atomically.
    // Returns the new state and animation events.
    //
    // The mutator receives the current state and user action; it must
    // return the events to append (or an error if the action is invalid).
    // The store handles locking, replay, and append as one operation.
    ApplyAction(
        ctx context.Context,
        gameID string,
        validate func(*game.GameState, game.UserAction) error,
        mutator func(*game.GameState, game.UserAction) ([]game.Event, error),
    ) (*game.GameState, []game.Event, error)
}

// In api/server.go handlePostAction:
state, anims, err := s.Store.ApplyAction(ctx, gameID,
    game.ValidateAction,
    func(gs *game.GameState, ua game.UserAction) ([]game.Event, error) {
        ev := userActionToEvent(ua)
        if ev == nil {
            return nil, fmt.Errorf("invalid action")
        }
        return []game.Event{*ev}, nil
    },
)
```

### Pros
- **One method instead of six** — the API handler shrinks by ~30 lines.
- **Removes `EventLocker`** — no more type assertion magic.
- **MemoryStore and PostgresStore implement the same atomicity** — both
  serialize the read-validate-append inside one method.
- Postgres can use `BEGIN; SELECT FOR UPDATE; INSERT; COMMIT;` cleanly.
- The validate+mutator split is a clean pattern: validation is pure,
  mutation produces events.

### Cons
- **The two-callback signature is unusual** — most Go APIs take a single
  callback. Forces the caller to write more boilerplate per call site.
- Postgres needs a real transaction implementation (current
  `AppendEvent` doesn't wrap in `BEGIN/COMMIT`).
- Hides the locking — if you need finer control (e.g. read-only fast path
  in `/state`), you still need `GetEvents` exposed. The store grows
  slightly.
- Tests need to call `ApplyAction` instead of `AppendEvent` directly.
- The validate and mutator are conceptually paired but Go can't enforce
  they're called in order — easy to misuse.

### Estimated impact
- ~30 lines deleted from API server
- 1 new method on Store interface
- MemoryStore: implement ApplyAction (~15 lines)
- PostgresStore: implement with `BEGIN/COMMIT` (~30 lines)
- 4 tests updated to use new API

---

## 4. Move `llm/` content into `cmd/llm/` — it's CLI glue, not a library

**Status: DONE** (2026-08-08)

Implementation notes:
- 6 files moved (`provider.go`, `client.go`, `claude.go`, `stub.go`, `loop.go`,
  `llm_test.go`) from `v2/llm/` into `v2/cmd/llm/`. Renamed `llm_test.go` →
  `stub_test.go` since it tests `StubProvider`.
- Package declarations changed from `package llm` to `package main`.
- `integration_test.go` also moved (kept as `package main` — same package as
  `cmd/llm`); the original external `llm_test` package couldn't survive
  because `cmd/llm` is `package main` and external test packages can't
  import `main`. The test's `card_data.json` relative path updated from
  `../card_data.json` to `../../card_data.json` to match the deeper nesting.
- `cmd/llm/main.go` had its `llm.` import alias removed; all calls now
  reference the symbols directly (same package).
- Pre-existing build break in `game/engine_test.go` (`NewEventProcessor`
  reference to deleted file) was already present and unrelated to this
  move; `cmd/llm` itself builds and all 5 of its tests pass.

### The smell

The `llm/` package has 5 files and 633 lines. Almost everything in it is
CLI scaffolding: HTTP client to call the API, system prompt for Claude,
JSONL logging, CLI flag parsing. The only thing that's plausibly a
library is `DecisionProvider` (the interface) and the `Play` loop, but
even those are only used by `cmd/llm/main.go` and the integration test.

### Before (current)

```
v2/
├── llm/
│   ├── provider.go     (57)  DecisionProvider interface, StateView, etc.
│   ├── client.go       (151) HTTP client wrapping the game API
│   ├── claude.go       (240) ClaudeProvider (calls Anthropic API)
│   ├── stub.go         (88)  StubProvider (xorshift64 + heuristics)
│   ├── loop.go         (97)  Play() — poll-state-decide-act loop
│   ├── llm_test.go     (100) Tests for providers
│   └── integration_test.go (131) End-to-end HTTP test
└── cmd/
    └── llm/
        └── main.go     (59)  CLI: parse flags, wire up provider, call Play()
```

### After (proposed)

```
v2/
└── cmd/
    └── llm/
        ├── main.go        (CLI: parse flags, wire up provider, call loop)
        ├── client.go      (HTTP client wrapping the game API)
        ├── claude.go      (ClaudeProvider — calls Anthropic)
        ├── stub.go        (StubProvider — deterministic)
        ├── loop.go        (Play() — poll-state-decide-act)
        └── main_test.go   (tests for the whole package)
```

### Pros
- **Honest boundaries**: `cmd/llm/` is the only consumer; no one imports
  `github.com/phil/cardgame/v2/llm`. Treating it as a library was
  speculative.
- **No import cycles worry**: today, `llm` imports `api` (for
  `ErrNotYourTurn`). Folding it into `cmd/llm/` keeps the same import but
  removes the false sense that other packages could use it.
- **Simpler dependency story**: `cmd/llm/main.go` becomes the natural
  starting point instead of a separate library.
- **Tests move with code**: `integration_test.go` belongs with the code
  it tests.

### Cons
- **Integration test stays in `cmd/`**, which is unusual — Go convention
  puts integration tests in the package they test. But `cmd/` packages
  rarely have tests because they're thin.
- **The DecisionProvider interface is still useful as a type** even if it
  lives in `cmd/llm/` — no change there.
- If someone later wants a `cmd/llm-trainer/` or a TUI that uses the same
  provider, they'd duplicate code. Counter: today nobody does, and
  duplication would be caught at code review.
- Renames the import path; if anything else imports `llm/` it breaks.
  Currently nothing does (the TUI has its own HTTP client at
  `tui/api.go`).

### Estimated impact
- 0 lines deleted (just moved)
- 1 directory removed (`v2/llm/`)
- 1 directory gained content (`v2/cmd/llm/`)
- 6 files moved (5 source + 2 test → 7 files in one place)
- Import paths in the test file change (`llm_test` package → internal
  tests)

---

## Combined impact (if all four are done)

| Change | Net lines | Tests touched | Risk |
|--------|-----------|---------------|------|
| 1. Drop EventProcessor | -50 | ~15 | Low (mechanical) |
| 2. Strengthen Action (typed + multi + animation) | -10 net | ~6 card tests | Medium (API changes) |
| 3. Store.ApplyAction | -30 net (+20 backend) | 4 | Medium (Postgres transaction) |
| 4. Move llm/ → cmd/llm/ | 0 | 1 import path | Low (just relocation) |

**Net effect**:
- Engine: cleaner, ~60 lines smaller, no EventProcessor struct, typed
  actions with built-in animations
- API: 30 lines smaller, no `EventLocker` ceremony
- Postgres: real atomicity via transactions (bug fix #1 from review)
- Project: 633 lines of "library" revealed as CLI glue

The biggest risk is #2 — it changes the public card registration API,
which would break anyone writing custom cards. Since today the only
"cards" are the 6 in `card.go`'s `init()`, this is low-risk in practice.

The biggest payoff is #3 — it both simplifies the API and fixes the
Postgres race condition that the architectural review flagged.

I'd recommend doing #3 first (highest value, fixes a real bug), then
#1 (cleanest win), then #4 (organizational), and finally #2 (only if
no external card authors exist). #2 is now a *strengthening* rather than
a deletion, so the risk is meaningfully lower than the original framing.

---

## Out of scope (deferred from the review)

These were surfaced by the subagents but not included above — bigger
changes that deserve their own design doc if revisited:

- Drop `EventLocker` interface (folded into #3)
- Drop `apiGameState` mirror and reuse `game.GameState` in API responses
  (touches the TUI client too — needs separate coordination)
- Move shop endpoints to a separate `cmd/shop` or kill the shop entirely
  (it's vestigial — only 2 cards, hardcoded prices)
- Split `api/server.go` into `state.go` / `action.go` / `players.go` /
  `shop.go` (it's at 537 lines now, manageable but trending up)
