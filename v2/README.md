# v2 — Pure Go Backend

The game engine is a **pure function**: `(state, action) → (new_state, events)`.

The UI is a **renderer**: it polls state, plays events, sends actions. No game logic lives in the UI.

## Architecture

```
┌──────────────────────────────────────────────────┐
│                   CLI / Godot / Web               │
│                  (thin renderer)                  │
│                                                   │
│   polls GET /state  →  renders cards, scores      │
│   sends POST /action  →  play card, end turn      │
│   receives events  →  plays animations            │
└────────────────────┬─────────────────────────────┘
                     │  HTTP
┌────────────────────┴─────────────────────────────┐
│                   API Layer (api/)                │
│   - validates actions                             │
│   - routes to engine                              │
│   - returns state + events                        │
└────────────────────┬─────────────────────────────┘
                     │
┌────────────────────┴─────────────────────────────┐
│                  Engine (game/)                   │
│                                                   │
│   ┌─────────────┐   ┌──────────────┐             │
│   │  Actions    │   │   Effects    │             │
│   │             │   │              │             │
│   │ PlayCard()  │   │ score()      │             │
│   │ EndTurn()   │──▶│ buff_green() │             │
│   │             │   │ ...          │             │
│   └──────┬──────┘   └──────┬───────┘             │
│          │                 │                     │
│          └────────┬────────┘                     │
│                   ▼                              │
│          ┌────────────────┐                      │
│          │   GameState    │  (single source of   │
│          │   + Events     │   truth, never       │
│          └────────────────┘   mutated by UI)     │
└──────────────────────────────────────────────────┘
```

## Data Flow: End Turn

```
 Player clicks "End Turn"
          │
          ▼
 POST /action { type: "end_turn" }
          │
          ▼
 engine.EndTurn(state)
          │
          ├─ 1. Lock all board cards
          │
          ├─ 2. For each player card on board:
          │      resolve each effect → mutate state, collect events
          │
          ├─ 3. For each enemy card on board:
          │      resolve each effect → mutate state, collect events
          │
          ├─ 4. Calculate attack totals
          │
          ├─ 5. Check win condition (attack > 20)
          │
          ├─ 6. Expire cards (duration--, remove if ≤ 0)
          │
          ├─ 7. Draw cards (2 per turn)
          │
          └─ 8. Return (new state, events)
                    │
                    ▼
          JSON response: { state, events }
                    │
                    ▼
          UI renders state, plays animation events in sequence
```

## Effect System

Effects are **pure functions** registered by name:

```go
type EffectFunc func(s *GameState, source CardRef, owner int) []Event

var registry = map[string]EffectFunc{
    "score": func(s *GameState, ref CardRef, owner int) []Event {
        card := s.Player[owner].Board[ref.Index]
        s.Player[owner].AttackTotal += card.Attack() + card.TmpAttack
        return []Event{{Type: "card_scored", CardID: card.ID}}
    },
}
```

Each effect:
- Receives the full game state (can read/modify anything)
- Receives the source card reference (which card triggered it)
- Returns animation events for the UI

## Game State

```go
type GameState struct {
    Phase  string          // "planning" | "executing" | "game_over"
    Turn   int
    Player [2]SideState
    Deck   *Deck
    Winner int             // -1 = none, 0 or 1 = winner
}

type SideState struct {
    Hand        []CardInstance
    Board       []CardInstance
    AttackTotal int
    PlaysUsed   int
    MaxPlays    int
}

type CardInstance struct {
    ID        string   // uuid, unique per card instance
    Key       string   // card type key ("farmer", "knight")
    Duration  int      // turns remaining
    TmpAttack int      // temporary attack bonus
    Color     string   // mutable color (for color-based effects)
}
```

## Card Definitions (card_data.json)

```json
{
  "farmer": {
    "name": "Farmer",
    "attack": 2,
    "cost": 4,
    "duration": 1,
    "effects": ["score"],
    "description": "A humble farmer who works the land"
  },
  "knight": {
    "name": "Knight",
    "attack": 3,
    "cost": 2,
    "duration": 1,
    "effects": [],
    "description": "A brave warrior with sword and shield"
  }
}
```

## Testing

The engine is pure Go. No game loop, no frames, no async. Tests are table-driven:

```go
func TestEndTurn_OneCardWithScore(t *testing.T) {
    state := NewGame()
    // Play Farmer (attack 2, effect "score")
    state, _ = engine.PlayCard(state, 0, 0) // player 0, hand index 0
    // End turn
    state, events = engine.EndTurn(state)
    // Assert
    assert.Equal(t, 2, state.Player[0].AttackTotal)
    assert.Empty(t, state.Player[0].Board) // duration 1 → expired
}
```

## Starting Point

Two cards, one with a side effect, one without:

| Card   | Attack | Effect  | Behavior                          |
|--------|--------|---------|-----------------------------------|
| Farmer | 2      | `score` | Adds 2 to attack total each turn  |
| Knight | 3      | (none)  | Sits on board, does nothing       |

This proves the full pipeline: play → resolve → expire → draw.