# GameState Analysis: Cached vs Computable

**Goal:** Identify absolute minimum state needed to reconstruct full game from event log. Plan migration to derived/calculated state where possible, with batch lookup optimizations.

---

## Part 1: Game Engine State (`game/state.go`)

### Current GameState Fields (20+ fields)

| Field | Type | Cached | Computable from Events? | Required for Replay |
|-------|------|--------|------------------------|---------------------|
| `Phase` | `Phase` | ✅ | Yes — check for `game_over` event, `game_start` processed | No |
| `Turn` | `int` | ✅ | Yes — count `turn_end` events | No |
| `CurrentTurn` | `int` | ✅ | Yes — `Turn % 2` (0=even, 1=odd) | No |
| `Player[].Hand` | `[]CardInstance` | ✅ | Yes — initial draw + `card_drawn` - `card_played` - `card_discarded(hand)` | No |
| `Player[].Board` | `[]CardInstance` | ✅ | Yes — `card_played` - `card_expired` - `card_removed` - `card_discarded(board)` | No |
| `Player[].Score` | `int` | ✅ | Yes — sum `score_gained` events | No |
| `DeckRemaining` | `int` | ✅ | Yes — `DeckTotal - cards_drawn` | No |
| `DeckTotal` | `int` | ✅ | Fixed from initial deck | **Yes** (initial) |
| `Discard` | `[]string` | ✅ | Yes — all `card_discarded` events | No |
| `Ghosts` | `[]GhostEntry` | ✅ | Yes — on discard with duration>0 → register, on `turn_end` → tick | No |
| `Winner` | `int` | ✅ | From `game_over` event | No |
| `Deck` (shuffled) | `*Deck` | ✅ | **NO** — exact shuffle order determines future draws | **YES** |
| `rng` | `*XorShift64` | ✅ | Partially — reseed from `seed + drawSeq` | No |
| `drawSeq` | `int` | ✅ | Yes — count of draws | No |
| `processed` | `int` | ✅ | **The cursor** — single source of truth | **YES** |
| `seed` | `int64` | ✅ | Fixed from game creation | **YES** |
| `config` | `GameConfig` | ✅ | Fixed rules | **YES** |
| `CurrentHandPlay` | `[]CardInstance` | ✅ | In-flight only, not persisted | No |
| `BoardCountAtHandPlayStart` | `int` | ✅ | In-flight only, not persisted | No |

### Absolute Minimum to Reconstruct Full State

**4 items only:**

1. **`initialDeckKeys []string`** — combined deck at game start (from both players' decks)
2. **`seed int64`** — shuffle seed (derived from game ID)
3. **`processed int`** — replay cursor (highest event seq applied)
4. **`config GameConfig`** — rules (ScoreThreshold, MaxPlayPerTurn, DrawPerTurn, etc.)

From these 4 + `event_log[0:processed]`, you rebuild everything.

### What's Actually Persisted

**Only the event log is source of truth.** GameState is never persisted.

- `Store.GetEvents()` returns full event log
- `loadState()` replays from scratch: `NewGameWithDeck(deckKeys, seed)` → `ProcessAll(events)`
- `processed` lives only in memory during replay (tracks cursor)

---

## Part 2: TUI Panel State (`tui/panel/*.go`)

### Panel State Inventory

| Panel | State Fields | Purpose | Derivable from GameState? |
|-------|--------------|---------|---------------------------|
| **Hand** | `sel map[string]bool`, `caret int`, `cards []api.Card` | Selection, navigation, display order | **Partially** — `sel` + `caret` are UI-only; `cards` mirrors `GameState.Player[me].Hand` with `DisplayOrder` |
| **Board** | `side int`, `hover int` | Which side (you/enemy), hover index | **Yes** — purely UI navigation |
| **Log** | `scroll int`, `events func() []api.Event` | Scrollback offset | **Yes** — purely UI |
| **Info** | `scroll int`, `lens Lens` | Description scroll, card lens | **Yes** — purely UI |
| **List** | `items []ListItem`, `sel int`, `open map[int]bool`, `tail bool`, `prev int` | Generic list with selection/expansion | **No** — generic UI component, data injected |
| **Menu** | `list *List`, `loaded bool`, `err string` | Preset selection screen | **No** — screen-level state |
| **Shop** | `visit`, `contacts`, `coins`, `collection`, `mode`, `list`, `loaded`, `err`, `toast` | Shop screen state | **Partially** — `visit`, `contacts`, `coins`, `collection` from server; `mode`, `list`, `loaded`, `err`, `toast` are UI |

### TUI App State (`tui/app/app.go`)

| Field | Purpose | Derivable? |
|-------|---------|------------|
| `world *api.GameState` | Current game snapshot from server | **No** — source of truth |
| `events []api.Event` | Animation event log | **No** — from server |
| `cursor int` | Replay scrub position | **No** — UI-only |
| `keys *Keyboard` | Navigation focus state | **No** — UI-only |
| `hand`, `info`, `menu`, `shop` | Panel instances | **No** — UI components |
| `mover` | Bot policy | **No** — injected behavior |
| `sent [2]bool` | Action door locks | **No** — coordination |

---

## Part 3: Migration Plan — Move to Derived/Calculated

### Phase 1: Game Engine — Remove Redundant Cached Fields

| Field | Action | Effort | Risk |
|-------|--------|--------|------|
| `Phase` | **Remove** — compute from events: `game_over` exists → `GameOver`, `game_start` processed + no `game_over` → `Executing`, else `Planning` | Low | Low — only used in `ValidateEvent`, `handleTurnEnd` |
| `Turn` | **Remove** — compute from `turn_end` count | Low | Low — only used for display, `IncrementTurn` |
| `CurrentTurn` | **Remove** — compute `Turn % 2` | Low | Low — used in `ValidateEvent`, `handlePlayHand`, `handleTurnEnd`, `FlipTurn` |
| `Player[].Score` | **Remove** — compute sum of `score_gained` events | Medium | Medium — used in win check, card effects |
| `DeckRemaining` | **Remove** — compute `DeckTotal - draws` | Low | Low — used in `DrawCards`, `executeDrawCard` |
| `Discard` | **Remove** — compute from `card_discarded` events | Low | Low — used in `RebuildDeckFromDiscard`, ghosts |
| `Winner` | **Remove** — compute from `game_over` event | Low | Low — only used in `handleTurnEnd` win check |
| `drawSeq` | **Remove** — compute from draw count | Low | Low — used for deterministic card IDs |
| `config` | **Keep** — required for replay | N/A | N/A |
| `seed` | **Keep** — required for replay | N/A | N/A |
| `processed` | **Keep** — the cursor | N/A | N/A |
| `Deck` (shuffled) | **Keep** — only source of shuffle order | N/A | N/A |
| `rng` | **Keep** — deterministic effects need it | N/A | N/A |
| `Ghosts` | **Consider** — could replay from discard + events, but complex | High | Medium — used in `ProcessGhosts`, `TickGhosts` |
| `CurrentHandPlay`, `BoardCountAtHandPlayStart` | **Keep** — in-flight only | N/A | N/A |

**Implementation Strategy:**
1. Add computed getters: `Phase()`, `Turn()`, `CurrentTurn()`, `Score()`, `DeckRemaining()`, `Discard()`, `Winner()`
2. Update all internal references to use getters
3. Remove fields from struct
4. Run tests

**Batch Lookup Opportunity:** 
- When computing multiple derived fields, scan events **once** and accumulate all derived state
- Example: `ComputeDerivedState(events []Event) DerivedState` returns all computed fields in single pass

---

### Phase 2: TUI Panels — Eliminate Redundant Mirrors

| Panel | Field | Action | Effort |
|-------|-------|--------|--------|
| **Hand** | `cards []api.Card` | **Remove** — use `GameState.Player[me].Hand` directly; keep only `DisplayOrder` mapping locally | Medium |
| **Hand** | `sel`, `caret` | **Keep** — pure UI selection/navigation | N/A |
| **Board** | `side`, `hover` | **Keep** — pure UI navigation | N/A |
| **Log** | `scroll` | **Keep** — pure UI | N/A |
| **Info** | `scroll`, `lens` | **Keep** — pure UI | N/A |
| **Shop** | `visit`, `contacts`, `coins`, `collection` | **Remove** — read from `GameState` / server on render | Medium |
| **Shop** | `mode`, `list`, `loaded`, `err`, `toast` | **Keep** — UI state | N/A |

**Hand Panel Specific:**
- Current: maintains `cards []api.Card` with `DisplayOrder` for reordering
- Problem: `sync()` copies from server hand, preserves `DisplayOrder`
- Solution: Store only `displayOrder map[string]int` (cardID → position), compute display order on render from `GameState.Player[me].Hand`

**Batch Lookup Opportunity (TUI):**
- On `serverDone` (state merge), compute **all** derived UI state in one pass:
  - `handDisplayOrder`, `boardHoverClamped`, `logScrollClamped`, `infoScrollClamped`
  - Single iteration over `GameState` instead of each panel doing its own lookup

---

### Phase 3: Cross-Cutting Batch Lookups

#### Game Engine: `ComputeDerivedState(events []Event) DerivedState`

```go
type DerivedState struct {
    Phase         Phase
    Turn          int
    CurrentTurn   int
    Score         [2]int
    DeckRemaining int
    Discard       []string
    Winner        int
}

func ComputeDerivedState(events []Event) DerivedState {
    var ds DerivedState
    ds.CurrentTurn = 0
    for _, ev := range events {
        switch ev.Type {
        case EventGameStart:
            ds.Phase = PhaseExecuting
        case EventGameOver:
            ds.Phase = PhaseGameOver
            ds.Winner = ev.Player
        case EventTurnEnd:
            ds.Turn++
            ds.CurrentTurn = ds.Turn % 2
        case EventScoreGained:
            ds.Score[ev.Player] += ev.Payload["amount"].(int)
        case EventCardDrawn:
            ds.DeckRemaining--
        case EventCardDiscarded:
            ds.Discard = append(ds.Discard, ev.Payload["key"].(string))
        }
    }
    if ds.Phase == "" { ds.Phase = PhasePlanning }
    return ds
}
```

**Use in `ProcessAll`** — compute once per replay instead of maintaining incrementally.

#### TUI: `App.recomputeDerived()` on `serverDone`

```go
func (app *App) recomputeDerived() {
    g := app.world
    if g == nil { return }
    
    // Hand: rebuild displayOrder from server hand + local selection
    app.hand.rebuildFromServer(g)
    
    // Board: clamp hover to board sizes
    app.board.clampHover(g)
    
    // Log: clamp scroll
    app.log.clampScroll(len(app.events))
    
    // Info: clamp scroll
    app.info.clampScroll(g)
    
    // Shop: refresh from server data
    app.shop.refreshFromServer(g)
}
```

**Call once** in `serverDone` after `merge()` instead of each panel syncing independently.

---

### Phase 4: Validation & Testing Checklist

- [ ] All engine tests pass after Phase 1
- [ ] TUI harness tests pass after Phase 2
- [ ] No performance regression on `/state` polling (100ms)
- [ ] Memory usage stays flat or decreases
- [ ] Replay determinism verified (same seed → same state)

---

## Summary: Source of Truth Hierarchy

```
EVENT LOG (persisted, append-only)
    │
    ├── Game Engine: loadState() → ProcessAll(events[0:processed])
    │       └─► GameState (cached for perf)
    │              ├─ Core (kept): Deck, seed, config, processed, rng
    │              └─ Derived (computed): Phase, Turn, CurrentTurn, Score, DeckRemaining, Discard, Winner
    │
    └── TUI: serverDone → merge() → recomputeDerived()
            └─► Panels (pure UI state only)
                   ├─ Hand: selection, caret, displayOrder
                   ├─ Board: side, hover
                   ├─ Log: scroll
                   ├─ Info: scroll, lens
                   ├─ Shop: mode, toast, list (data from GameState)
                   └─ Keyboard: focus, active leaf
```

**Principle:** Cache only what cannot be derived (shuffle order, RNG, cursor). Everything else is a projection.