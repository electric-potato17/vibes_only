# Milestone 7 Plan: LLM AI Players

## Overview
Implement LLM-driven AI players that can play full games including shop decisions, using headless Claude Code via the TinyTown runner or direct `claude -p` subprocess.

## Architecture

### 1. LLM Provider Interface
```go
// In testharness/llm_provider.go
type LLMProvider struct {
    client       *LLMClient
    systemPrompt string
    playerIndex  int
    memory       *AgentMemory  // persistent across games
}

type LLMClient interface {
    Complete(ctx context.Context, prompt string) (string, error)
}
```

### 2. Client Implementations
- **TinyTownRunnerClient**: HTTP client to `~/Documents/tinytown/runner` (port 1234)
- **DirectClaudeClient**: Spawns `claude -p` subprocess directly
- **AnthropicAPIClient**: Uses Anthropic SDK for cloud models

### 3. Prompt Templates

#### Gameplay Prompt
```
You are playing a card game as Player {playerIndex}.

CURRENT STATE:
- Turn: {turn}
- Phase: {phase}
- Your Score: {myScore}
- Opponent Score: {oppScore}
- Your Hand: [{card1}, {card2}, ...]
- Your Board: [{card1}, {card2}, ...]
- Opponent Board: [{card1}, ...]
- Deck Remaining: {deckRemaining}
- Plays Used/Max: {playsUsed}/{maxPlays}

YOUR HISTORY:
- Deck: {deckComposition}
- Previous games: {win/loss record}
- Strategy notes: {memory.strategy}

VALID ACTIONS:
1. play_card: { "type": "play_card", "payload": { "hand_index": N, "hand_order": ["card-id-1", "card-id-2", ...] } }
   - hand_order is optional for sequencing triggers
2. end_turn: { "type": "end_turn", "payload": {} }
3. discard_hand_card: { "type": "discard_hand_card", "payload": { "hand_index": N } }

RESPOND WITH JSON ONLY:
{
  "action": "play_card|end_turn|discard_hand_card",
  "payload": { ... },
  "reasoning": "brief explanation"
}
```

#### Shop Prompt
```
SHOP PHASE - Game {gameNum} complete. You {won|lost}.

CURRENT RESOURCES:
- Coins: {coins}
- Collection: {cardKey: count, ...}
- Deck: {cardKey: count, ...}

PACK CATALOG:
{packType}: {cost} coins, {count} cards, pool: {cardKeys...}

VALID ACTIONS:
1. open_pack: { "type": "open_pack", "payload": { "pack_type": "basic|premium|modifier" } }
2. sell_card: { "type": "sell_card", "payload": { "card_key": "farmer" } }
3. save_deck: { "type": "save_deck", "payload": { "cards": { "farmer": 10, "knight": 5 } } }
4. done: { "type": "done", "payload": {} }

RESPOND WITH JSON ONLY:
{
  "action": "open_pack|sell_card|save_deck|done",
  "payload": { ... },
  "reasoning": "brief explanation"
}
```

### 4. Memory/Context System
```go
type AgentMemory struct {
    DeckComposition    map[string]int
    WinLossRecord      []GameResult
    PreferredStrategy  string
    CardEvaluations    map[string]CardEval  // learned card values
    ShopPreferences    ShopPrefs
    GameCount          int
}
```

### 5. Integration Points
- **TestHarness**: New `LLMProvider` in `testharness/providers.go`
- **GameRunner**: Works unchanged - uses `DecisionProvider` interface
- **Milestone 7 Test**: `TestMilestone7_LLMPlayers` - 2-4 LLM players, 10 games

## Configuration
```go
type LLMConfig struct {
    Provider      string  // "tinytown", "direct", "anthropic"
    BaseURL       string  // for tinytown/anthropic
    Model         string  // e.g., "qwen3-coder-30b", "claude-opus-4"
    APIKey        string  // for anthropic
    WorkDir       string  // working directory for claude
    SkipPerms     bool    // --dangerously-skip-permissions
}
```

## Implementation Steps
1. Create `testharness/llm_client.go` - client interfaces + implementations
2. Create `testharness/llm_provider.go` - LLMProvider struct
3. Create `testharness/llm_prompts.go` - prompt templates
4. Create `testharness/llm_memory.go` - memory persistence
5. Add `LLMProvider` to `testharness/providers.go` exports
6. Write `TestMilestone7_LLMPlayers` in `integration_test.go`
7. Add config flags for model selection (local vs API)

## Dependencies
- TinyTown runner running on port 1234 (or claude CLI in PATH)
- For local models: lmstudio running on localhost:1234
- For Anthropic: ANTHROPIC_API_KEY env var

## Testing
- Start with 2 LLM players, 3 games
- Verify deterministic replay still works
- Compare LLM vs static provider win rates
- Log all decisions for analysis