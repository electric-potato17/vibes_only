# Card Game v2 — Godot Client

HTTP client for the v2 card game server. Renders game state, replays animation events, and lets the user select/play cards.

## Setup

1. **Start the Go server:**
   ```bash
   cd v2 && go run .
   ```
   Listens on http://localhost:8080

2. **Open the Godot client:**
   ```bash
   cd v2/godot && godot .
   ```

3. **Or run headless check:**
   ```bash
   cd v2/godot && godot --headless --check-only
   ```

## Architecture

```
Godot Client                Go Server (HTTP API)
┌─────────────────┐        ┌──────────────────┐
│  main.gd        │ POST   │  POST /quickstart│
│  (menu)         │───────►│  (creates game)  │
│                 │        └────────┬─────────┘
│  board.gd       │ GET            │
│  (game loop)    │◄───────────────┘
│                 │───────►         │
│  card_node.gd   │ POST  │  POST /games/{id}/action│
│  (card visuals) │◄──────│  GET  /games/{id}/state │
└─────────────────┘        └──────────────────────────┘
```

## Files

| File | What it does |
|------|-------------|
| `main.gd` | Menu screen, `/api/quickstart` call |
| `main_scene.tscn` | Scene root for main.gd |
| `board.tscn` | Board scene layout |
| `board.gd` | Game loop: API → state → animations → input |
| `card_node.gd` | Card visuals, selection, animations |
| `card_data.gd` | Card definitions from `card_data.json` |
| `game_state.gd` | Parsed GameState data class |
| `api_client.gd` | HTTP client for v2 API |
| `card_data.json` | Symlink to `v2/card_data.json` |
| `assets/` | Symlink to `../assets/` (75 card sprites) |

## Game Flow

1. "Start Game" → `POST /api/quickstart` creates players + decks + game
2. `GET /api/games/{id}/state` → full GameState + animation Events
3. Animations play sequentially (cards fly from hand to board to discard)
4. Player selects cards (click to toggle, max 5), presses "Play Selected"
5. `POST /api/games/{id}/action` with `play_hand` + `hand_indices`
6. Response has new state + events → animate → repeat
7. "End Turn" submits `end_turn` action

## Server Quickstart Endpoint

A `POST /api/quickstart` handler was added to the server:
- Creates two players and two decks with default cards
- Creates a game between them
- Returns `{ game_id, deck_ids, player_ids }`

This lets the Godot client start a game with one API call.