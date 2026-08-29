# GameState Analysis: Cached vs Computable

**Goal:** Identify absolute minimum state needed to reconstruct full game from event log.

---

## Current GameState Fields (20+ fields)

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

---

## Absolute Minimum to Reconstruct Full State

**4 items only:**

1. **`initialDeckKeys []string`** — combined deck at game start (from both players' decks)
2. **`seed int64`** — shuffle seed (derived from game ID)
3. **`processed int`** — replay cursor (highest event seq applied)
4. **`config GameConfig`** — rules (ScoreThreshold, MaxPlayPerTurn, DrawPerTurn, etc.)

From these 4 + `event_log[0:processed]`, you rebuild everything.

---

## What's Actually Persisted

**Only the event log is source of truth.** GameState is never persisted.

- `Store.GetEvents()` returns full event log
- `loadState()` replays from scratch: `NewGameWithDeck(deckKeys, seed)` → `ProcessAll(events)`
- `processed` lives only in memory during replay (tracks cursor)

---

## Implications

### Current Implementation
- Caches ~50 fields of derived state
- `GameState` struct is large
- Memory: O(state size) per replay

### Minimal Implementation
- Store only: `deckKeys`, `seed`, `processed`, `config`
- Replay computes everything on demand
- Memory: O(event log) only

### Trade-offs

| Aspect | Current (Cached) | Minimal (Derived) |
|--------|------------------|-------------------|
| Read latency | O(1) — direct field access | O(events) — replay on access |
| Write latency | N/A (state not written) | N/A |
| Memory | Higher | Lower |
| Simplicity | More fields, more code | Fewer fields, pure functions |
| Debugging | Inspect state directly | Must replay to inspect |

---

## Recommendation

**Keep current design.** Reasons:

1. **Read performance matters** — TUI polls `/state` every 100ms. Full replay on every poll = 1000s of events × 10 polls/sec = too slow.
2. **State is small** — ~2KB per player, negligible.
3. **`processed` cursor already exists** — incremental replay in `ProcessAll` skips already-processed events.
4. **Engine is pure** — no external dependencies, deterministic.

**Optimization if needed:** Cache `processed` state snapshot periodically (every N events), replay only delta.

---

## The Single Source of Truth

```
EVENT LOG (persisted) 
    │
    ▼
loadState() → NewGameWithDeck(deckKeys, seed) → ProcessAll(events[0:processed])
    │
    ▼
GameState (in-memory, derived, cached)
```

**Only `processed` (cursor) + initial params are "state" — everything else is projection.**