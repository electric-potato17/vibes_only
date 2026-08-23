# Expanded Static AI Providers Design

## Current State
- `StubProvider`: Random choices with seeded xorshift64
- `RuleProvider`: Configurable presets (aggressive, conservative, balanced)

## New Architecture: Pluggable Provider System

### 1. Core Interfaces

```go
// testharness/providers.go

// DecisionProvider is the existing interface for gameplay decisions
type DecisionProvider interface {
    Decide(ctx context.Context, view StateView) (Decision, error)
}

// ShopProvider is NEW - handles shop phase decisions
type ShopProvider interface {
    // ChoosePack selects which pack to buy given catalog and coins
    ChoosePack(ctx context.Context, catalog []PackInfo, coins int) (packType string, err error)
    
    // ChooseSell selects a card to sell from collection
    ChooseSell(ctx context.Context, collection map[string]int) (cardKey string, err error)
    
    // BuildDeck constructs the game deck from collection
    BuildDeck(ctx context.Context, collection map[string]int) (deck map[string]int, err error)
}

// CompositeProvider combines gameplay + shop decisions
type CompositeProvider interface {
    DecisionProvider
    ShopProvider
    Name() string
}
```

### 2. Gameplay Strategy Providers

#### CardSynergyProvider
- Detects and plays combo chains
- Prioritizes: salvager + discard cards, red_ally + any play, chain_starter + chain_reactor
- Tracks board state for synergy opportunities

```go
type CardSynergyProvider struct {
    rng *xorShift64
    // Track synergy patterns
    synergies map[string][]string  // cardKey -> cards that synergize
}
```

#### TempoProvider
- Focuses on board control and efficient plays
- Prefers low-duration high-impact cards
- Discards high-cost cards when behind on board

```go
type TempoProvider struct {
    rng *xorShift64
    boardValueThreshold int  // minimum score/turn to keep card on board
}
```

#### ValueProvider
- Maximizes score per card over long game
- Prefers farmers (consistent score), card draw engines
- Conservative discards, saves high-value cards

```go
type ValueProvider struct {
    rng *xorShift64
    minScorePerCard float64
}
```

#### AggroProvider
- All-in early damage
- Plays knights aggressively, ignores card advantage
- Discards everything that doesn't deal immediate damage

```go
type AggroProvider struct {
    rng *xorShift64
    maxTurnsBeforeAllIn int
}
```

#### ControlProvider
- Card advantage, removal, disruption
- Prioritizes salvager, mod_delete, opponent disruption
- Wins by outlasting opponent

```go
type ControlProvider struct {
    rng *xorShift64
    removalPriority []string
}
```

### 3. Shop Strategy Providers

#### ValueShopper
- Best coins-per-card ratio
- Prefers basic pack (5 cards / 50 coins = 10 coins/card)
- Sells highest-value cards that don't fit deck

```go
type ValueShopper struct {
    rng *xorShift64
}
```

#### SynergyShopper
- Buys packs that enable combos
- Prefers premium for red_ally/salvager
- Buys modifier packs when deck has good targets

```go
type SynergyShopper struct {
    rng *xorShift64
    targetSynergies []string
}
```

#### RerollShopper
- Heavy modifier pack buyer
- Uses mod_reroll to fish for specific cards
- Sells "bad" cards aggressively

```go
type RerollShopper struct {
    rng *xorShift64
    rerollTargets []string
}
```

### 4. Composite/Adaptive Providers

#### MetaProvider
- Switches strategy based on game state
- Early game: Aggro
- Mid game: Tempo/Value
- Late game: Control
- Shop: SynergyShopper

```go
type MetaProvider struct {
    rng *xorShift64
    strategies map[string]CompositeProvider
    currentStrategy string
    
    // State tracking
    turnCount int
    scoreDiff int
}
```

#### LearningProvider
- Tracks win rates per strategy per opponent type
- Adapts strategy selection over time
- Persists learning across game sessions

```go
type LearningProvider struct {
    rng *xorShift64
    strategyWinRates map[string]float64
    gamesPlayed      map[string]int
    epsilon          float64  // exploration rate
}
```

### 5. Factory / Registry

```go
// ProviderRegistry holds all available providers
type ProviderRegistry struct {
    gameplay map[string]func() DecisionProvider
    shop     map[string]func() ShopProvider
    composite map[string]func() CompositeProvider
}

func NewProviderRegistry() *ProviderRegistry {
    r := &ProviderRegistry{
        gameplay: map[string]func() DecisionProvider{
            "stub":       func() DecisionProvider { return NewStubProvider(0) },
            "aggressive": func() DecisionProvider { return NewRuleProvider("aggressive") },
            "conservative": func() DecisionProvider { return NewRuleProvider("conservative") },
            "balanced":   func() DecisionProvider { return NewRuleProvider("balanced") },
            "synergy":    func() DecisionProvider { return NewCardSynergyProvider(0) },
            "tempo":      func() DecisionProvider { return NewTempoProvider(0) },
            "value":      func() DecisionProvider { return NewValueProvider(0) },
            "aggro":      func() DecisionProvider { return NewAggroProvider(0) },
            "control":    func() DecisionProvider { return NewControlProvider(0) },
        },
        shop: map[string]func() ShopProvider{
            "value":    func() ShopProvider { return NewValueShopper(0) },
            "synergy":  func() ShopProvider { return NewSynergyShopper(0) },
            "reroll":   func() ShopProvider { return NewRerollShopper(0) },
        },
        composite: map[string]func() CompositeProvider{
            "meta":     func() CompositeProvider { return NewMetaProvider(0) },
            "learning": func() CompositeProvider { return NewLearningProvider(0) },
        },
    }
    return r
}

func (r *ProviderRegistry) GetGameplay(name string) (DecisionProvider, bool) {
    fn, ok := r.gameplay[name]
    if !ok { return nil, false }
    return fn(), true
}

func (r *ProviderRegistry) GetShop(name string) (ShopProvider, bool) {
    fn, ok := r.shop[name]
    if !ok { return nil, false }
    return fn(), true
}

func (r *ProviderRegistry) GetComposite(name string) (CompositeProvider, bool) {
    fn, ok := r.composite[name]
    if !ok { return nil, false }
    return fn(), true
}
```

### 6. Integration with GameRunner

```go
// In runner.go - extend GameRunner to support shop providers
type GameRunner struct {
    Client      *Client
    MaxTurns    int
    ShopProvider ShopProvider  // NEW: for shop phase
}

// After each game, run shop phase for both players
func (r *GameRunner) RunShopPhase(ctx context.Context, gameID string, deckIDs [2]string) error {
    for i := 0; i < 2; i++ {
        // Get shop state via API
        // Call r.ShopProvider.ChoosePack/ChooseSell/BuildDeck
        // Execute via API
    }
    return nil
}
```

### 7. Configuration Presets

```go
// Pre-built provider combinations for testing
var ProviderPresets = map[string]struct {
    Gameplay string
    Shop     string
}{
    "baseline":     {"stub", "value"},
    "aggro_value":  {"aggro", "value"},
    "synergy_combo": {"synergy", "synergy"},
    "control_reroll": {"control", "reroll"},
    "meta_learning": {"meta", "learning"},
}
```

## Files to Create/Modify

1. **testharness/providers.go** - Add interfaces, new providers, registry
2. **testharness/shop_provider.go** - ShopProvider implementations (new file)
3. **testharness/composite_provider.go** - MetaProvider, LearningProvider (new file)
4. **testharness/provider_registry.go** - Registry and presets (new file)
5. **testharness/runner.go** - Extend for shop phase support
6. **integration_test.go** - New tests: strategy vs strategy tournaments

## Testing Strategy

- Round-robin tournament: each provider vs each other (10 games each)
- Track win rates, avg turns, avg score
- Shop phase: measure deck improvement over 20 games
- Identify OP strategies for balancing