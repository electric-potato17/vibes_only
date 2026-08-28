# Contributing to Card Game v2

## Design Principles (MANDATORY)

Every change must follow these principles. If a PR violates them, it will be rejected.

### 1. Event Handler Dispatch Map — NOT Giant Switch
```go
// GOOD: dispatch map
var eventHandlers = map[GameEvent]EventHandler{
    EventPlayHand:      handlePlayHand,
    EventTurnEnd:       handleTurnEnd,
    EventBeforeDiscard: handleBeforeDiscard,
    EventTurnStart:     handleTurnStart,
}

func processEvent(gs *GameState, ev Event) []Event {
    if h, ok := eventHandlers[ev.Type]; ok {
        return h(gs, ev)
    }
    return defaultHandler(gs, ev) // letCardsRespond
}
```
```go
// BAD: 300-line switch in processEvent
func processEvent(gs *GameState, ev Event) []Event {
    switch ev.Type { ... } // NO
}
```

### 2. Single Shared Action Path
All card effects (including ghosts) MUST go through:
```
RegisterAction(cardKey, event, fn) → getCardAction → applyAction
```
NO special-casing in engine. No inline logic for specific cards.

### 3. Cards Own Their Triggers
Combos, rituals, watchers = CARDS that listen to events.
```go
// GOOD: card watches EventPlayHand
RegisterAction("combo_watcher", EventPlayHand, func(ev, gs, self) *Action { ... })
```
```go
// BAD: engine has processCombos() with color counting logic
```

### 4. Action Types Are Data, Not Logic
Add new `ActionType` constants. Implement in `applyAction` switch.
Cards return `Action{Type: ActionNewThing, ...}`. Engine executes.

### 5. Core Mechanics = Event Handlers
`play_hand`, `turn_end`, `before_discard`, `turn_start` are EventHandlers in the dispatch map — same as any other event. They emit sub-events (`card_played`, `turn_start`) that cards respond to.

### 6. Ghost System Is Pure Functions
`game/ghost.go` — `RegisterGhost`, `ProcessGhosts`, `TickGhosts`. No engine coupling. Ghosts fire same `getCardAction→applyAction` path.

### 7. Deterministic Replay Is Sacred
- `SeedFromString(gameID)` → same shuffle every replay
- Card IDs deterministic via `drawSeq`
- No `math/rand/v2` in engine — only `game/rng.go` XorShift64

### 8. State Derived from Event Log
`GameState` caches only what CAN'T be replayed (Deck RNG, Ghost TTL, CurrentHandPlay snapshot). Everything else from log.

---

## Checklist Before Commit

- [ ] No new `switch ev.Type` cases in `processEvent`
- [ ] New event → add handler func + register in `eventHandlers` map
- [ ] New card effect → `RegisterAction` in `card.go`, NOT engine logic
- [ ] New action type → constant + case in `applyAction` ONLY
- [ ] No card-specific logic in `engine.go`
- [ ] Tests pass with `-race`
- [ ] Architecture.html updated if new patterns

---

## For AI Assistants

**Read architecture.html and MECHANICS_IDEATION.md FIRST.**
If your change adds code to `engine.go` inside `processEvent` or `applyAction` beyond the defined patterns — STOP. You are violating the design.

Ask: "Where does this belong in the dispatch map / card registration / action system?"