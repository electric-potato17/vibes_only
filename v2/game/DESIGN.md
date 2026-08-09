# Cardgame v2 — Engine Design

> Status: implemented & tested. This document explains the *why* and the *shape* of the engine. For specifics, read the code; for changes, update this doc first.

## 1. Core principle

**Events are the source of truth.** The engine never persists game state directly — it persists an ordered sequence of events. State is *derived* by replaying those events. This gives us:

- Deterministic replay (same events → same state).
- Time-travel debugging (replay from any seq).
- A clean separation between mechanics (the engine) and effect (cards).
- A natural place to attach triggers: cards listen for events.

## 2. The two event types

There is exactly one `Event` struct, but two roles it plays:

| Role | Where it appears | What drives it |
|---|---|---|
| **Log event** | `Store.GetEvents()` | Persisted, replayed, advances game state |
| **Animation event** | Returned from `processEvent` | Sent to the UI for visual feedback |

The engine produces log events *from* user actions, then runs them through `processEvent`, which produces animation events as a side effect. Animation events are NOT persisted — they're transient UI hints.

```
User action (POST /api/games/{id}/action)
   ↓
Validate against current state (ValidateAction)
   ↓
Convert to one or more log events
   ↓
Append to log
   ↓
processEvent → (newState, []animEvent)
   ↓
Return new state + anim events to client
```

## 3. Game state

```go
type GameState struct {
    Phase, Turn, CurrentTurn, Winner
    Player [2]SideState
    Deck, Discard
    seed, drawSeq
}
```

State is **never mutated by anything except `GameState` CRUD methods**. The engine uses these methods as the only path to mutation:

- `AddScore`, `UsePlay`, `ResetPlays`
- `FlipTurn`, `IncrementTurn`
- `MoveHandToBoard`, `RemoveFromBoard`
- `DiscardHandCard`, `DiscardCard`
- `DrawCards` (private `drawCard`)
- `SetPhase`, `SetWinner`
- `RebuildDeckFromDiscard`

This keeps the engine auditable: any state change is a CRUD call you can grep for.

## 4. Card actions

A card is a static template (`CardTemplate`) plus per-instance runtime state (`CardInstance`). Behavior is registered as `CardActionFunc`:

```go
type CardActionFunc func(ev Event, gs *GameState, self CardRef) *Action
```

When an event fires, the engine calls the registered function for every card that might care. If the function returns an `*Action`, the engine applies it via `applyAction`.

### Actions

Currently two:

| Action | Effect | Emits |
|---|---|---|
| `ActionAddScore` | `gs.AddScore(player, amount)` | `EventScoreGained` |
| `ActionDrawCard` | `gs.DrawCards(player, amount)` | `EventDrawGained` |

Each action's emitted event is what makes chain triggers possible.

## 5. Chain triggers

When a card's action emits an event, OTHER cards listening to that event fire too. This is the composition mechanism.

```
play knight
  → EventBeforeCardPlayed
    → red_ally: ActionAddScore(1)
      → score: 0 → 1
      → emits EventScoreGained
        → red_ally_score: ActionAddScore(1)
          → score: 1 → 2
          → emits EventScoreGained
            → seenTypes[score_gained] = true → STOP (type-set cycle guard)
```

### Two safeguards

1. **Type-set cycle guard** — within one chain, an event type fires at most once. If a card listens to its own emission, the chain stops on the second firing. This catches the real semantic cycle.
2. **Hard depth cap** (`maxChainDepth = 8`) — defense in depth. Should never trigger under normal play; catches anything the type-set misses.

### Chain UID

Each emitted event gets `UID = "{chainRoot}:{step}"` where `chainRoot` is the seq of the top-level event that started the chain. Useful for:

- Tracing chains in logs
- Future "this card triggered that card" reporting
- Distinguishing the same event type firing in different chains

## 6. Event catalog

| Event | When | Cards listening get |
|---|---|---|
| `game_start` | First event in a new game | Nothing usually |
| `game_over` | Win condition met | UI marker |
| `turn_start` | Beginning of a turn | — *(not yet fired)* |
| `turn_end` | Player ends their turn | farmer, score-on-end cards |
| `before_hand_played` | Before hand batch | — *(reserved)* |
| `before_card_played` | Card moving hand → board | red_ally |
| `after_card_played` | Card on board | — *(reserved)* |
| `after_hand_played` | After hand batch | — *(reserved)* |
| `before_discard` | Card moving hand → discard | salvager |
| `after_discard` | Post-discard notification | — *(reserved)* |
| `card_discarded` | Card in discard pile | — *(animation only)* |
| `card_drawn` | Card in hand | draw_witness |
| `card_expired` | Card removed from board | — *(animation only)* |
| `score_gained` | ActionAddScore applied | red_ally_score |
| `score_lost` | Score reduced | — *(not yet used)* |
| `draw_gained` | ActionDrawCard applied | — *(no card listens yet)* |
| `score_dealt`, `damage_taken`, `heal` | Reserved for future combat | — |

## 7. Why no "ActionPhase" abstraction

Earlier design had a system-handler layer (`ActionSetPhase`, `ActionFlipTurn`, etc.) that wrapped core game mechanics. We removed it because:

- The mechanic isn't a "card effect" — it's structural. Wrapping it as an action made the engine harder to read, not easier.
- Core mechanics belong in `processEvent`'s switch, where the flow is visible top-to-bottom.
- Cards only emit simple `ActionApplyScore` / `ActionDrawCard`. Composability comes from the chain recursion, not from a uniform "action" interface.

## 8. Storage

`Store` interface has two implementations:

- **MemoryStore** — in-memory, used by tests and the TUI.
- **PostgresStore** — persistent, used by the server.

Events are append-only. `Store.AppendEvent` is the only write path. Replay is the only read path. State is computed on demand.

## 9. Validation

`ValidateAction(state, action)` is called before any action reaches the log. It checks:

- Game not over
- Player index valid
- For `play_card`: hand_index in range, plays left, board not full
- For `discard_hand_card`: it's your turn, hand not empty, hand_index in range
- For `end_turn`: it's your turn

Validation runs against the *current* state (replay-derived). A successful validation doesn't guarantee the action succeeds — it guarantees the action is *legal*. The engine still no-ops on malformed events (e.g. hand_index 999).

## 10. Adding a new card

1. Add a `RegisterAction` call in `card.go`'s `init()`.
2. Add the card to `card_data.json` (name, score, duration, description).
3. Write a test that proves the card fires under the right conditions.

That's it. No engine changes needed.

## 11. Adding a new event type

1. Add the constant in `engine.go`'s `GameEvent` block.
2. Decide which case in `processEvent`'s switch handles it (or let it fall through to `default` for card-listener-only events).
3. If it's user-driven, add a `UserActionType` and `ValidateAction` case.
4. If it's emitted by an action, add an emission in `applyAction`.

## 12. Anti-patterns

- **Don't mutate state from inside a card action.** Return an `Action`; let the engine apply it.
- **Don't iterate cards from a card action.** Cards don't know about other cards; the engine does the fan-out.
- **Don't bypass `letCardsRespond`.** If you add a new event, route it through the default case or call `letCardsRespond` explicitly so chain triggers work.
- **Don't persist animation events.** They're UI hints, not history.