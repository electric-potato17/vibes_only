# Mechanics Ideation — New Triggers & Card Concepts

Current event system has 14 event types. Here's what exists + what could exist.

---

## Existing Events (14)

| Event | Source | Payload |
|-------|--------|---------|
| `game_start` | Engine init | — |
| `game_over` | Win/deck exhaust | winner, detail |
| `turn_end` | After hand play / manual | player |
| `play_hand` | Player action | hand_indices, hand_order |
| `card_played` | Per card in batch | play_index, hand_play_len |
| `before_discard` | Player action / effect | hand_index |
| `card_discarded` | After discard | card_id, detail |
| `card_drawn` | Draw effect / turn start | card_id, detail |
| `card_expired` | Duration hit 0 | card_id, detail |
| `modifier_applied` | Shop/deck mutation | card_key, modifier_type |
| `score_gained` | Chain trigger | amount |
| `draw_gained` | Chain trigger | amount |

**Missing common events**: `turn_start`, `hand_reordered`, `deck_reshuffled`, `card_destroyed`, `card_moved`

---

## Proposed New Events

### Turn Lifecycle
| Event | When | Payload | Use Cases |
|-------|------|---------|-----------|
| `turn_start` | After flip, before draw | player, turn_number | "At start of your turn" effects, resource gain |
| `turn_begin_draw` | Before draw cards | player, cards_to_draw | Modify draw count, peek deck |
| `opponent_turn_start` | Other player's turn start | opponent | Reactive/watcher cards |

### Hand Manipulation
| Event | When | Payload | Use Cases |
|-------|------|---------|-----------|
| `hand_reordered` | After hand_order applied | player, old_order, new_order | Cards that care about position changes |
| `card_added_to_hand` | Draw/effect adds to hand | card_id, source (draw/steal/create) | "When you gain a card" triggers |
| `card_removed_from_hand` | Discard/play/steal removes | card_id, destination | "When you lose a card" triggers |

### Board Manipulation
| Event | When | Payload | Use Cases |
|-------|------|---------|-----------|
| `card_added_to_board` | Play/ghost/summon | card_id, position | "When a card enters board" |
| `card_removed_from_board` | Expire/destroy/sacrifice | card_id, reason | "When a card leaves board", death triggers |
| `card_moved_on_board` | Swap/reorder | from_idx, to_idx | Positional effects |
| `board_cleared` | All cards removed | player | Mass death triggers |

### Deck / Discard
| Event | When | Payload | Use Cases |
|-------|------|---------|-----------|
| `deck_reshuffled` | Discard→deck | player, cards_shuffled | "When deck refreshes" |
| `discard_pile_changed` | Any discard change | player, new_count | Discard-matter cards |
| `card_exiled` | Removed from game | card_key, player | Permanent removal tracking |

### Score / Resources
| Event | When | Payload | Use Cases |
|-------|------|---------|-----------|
| `score_lost` | Pay cost / penalty | amount, reason | "When you lose score" |
| `score_threshold` | Cross milestone | player, old_score, new_score | "At 10/20/30 score" |
| `currency_gained` | Shop coins etc | amount, source | Economy cards |

### Shop / Meta (Persistent)
| Event | When | Payload | Use Cases |
|-------|------|---------|-----------|
| `shop_purchase` | Buy pack/card | pack_type, cost | "When you buy" loyalty |
| `pack_opened` | Open pack | pack_type, cards_received | Pack-matter cards |
| `card_sold` | Sell to shop | card_key, price | "When you sell" |
| `modifier_purchased` | Buy modifier | modifier_type, target_card | Upgrade-matter cards |

---

## New Action Types Needed

| Action | Purpose |
|--------|---------|
| `ActionDiscardHand` | Discard specific card from hand (by index/key) |
| `ActionRemoveFromBoard` | Destroy board card (by index/key) |
| `ActionMoveBoardCard` | Swap/reorder board positions |
| `ActionModifyDeck` | Apply modifier to deck card (mod_plus1 etc) |
| `ActionAddToHand` | Create/add card directly to hand |
| `ActionExileCard` | Remove from game permanently |
| `ActionStealScore` | Transfer score between players |
| `ActionPeekDeck` | Look at top N, optionally reorder |
| `ActionShuffleDeck` | Force reshuffle |
| `ActionSetDuration` | Change card's duration on board |

---

## Card Concepts by Mechanic Category

### A. Turn-Start / Resource Engine
| Card | Hook | Effect |
|------|------|--------|
| **early_bird** | `turn_start` | +1 score at turn start |
| **hoarder** | `turn_start` | Draw 1, discard 1 |
| **ritualist** | `turn_start` | If score < opponent, +2 score |
| **clockwork** | `turn_start` | Add 1 duration to all your board cards |

### B. Opponent-Reactive (Watchers)
| Card | Hook | Effect |
|------|------|--------|
| **spy** | `opponent_card_played` | Peek opponent hand |
| **counterspell** | `opponent_card_played` | Negate next opponent play (ghost) |
| **mimic** | `opponent_card_played` | Copy played card's effect once |
| **vulture** | `opponent_card_discarded` | Gain copy of discarded card |

### C. Hand-State Conditional
| Card | Hook | Effect |
|------|------|--------|
| **empty_hand_bonus** | `turn_start` / `play_hand` | If hand empty, +5 score |
| **full_hand_penalty** | `turn_end` | If hand > 7, -2 score |
| **hand_size_scorer** | `turn_end` | +1 per card in hand (exists: test_hand_scorer) |
| **precision** | `play_hand` | If played exactly 1 card, double its score |

### D. Board-State Conditional (Beyond Counting)
| Card | Hook | Effect |
|------|------|--------|
| **monarch** | `turn_end` | If you have most board cards, +3 |
| **loner** | `turn_end` | If exactly 1 card on board, +5 |
| **swarm** | `turn_end` | +1 per card on board beyond 3 |
| **diversity** | `turn_end` | +1 per unique color on board |

### E. Deck / Discard Manipulation
| Card | Hook | Effect |
|------|------|--------|
| **archivist** | `deck_reshuffled` | Draw 2 |
| **scavenger** | `card_discarded` (any) | Put discarded card on your board |
| **recycler** | `turn_end` | Shuffle discard into deck, draw 1 |
| **excavator** | `turn_start` | Look at bottom 3 of deck, put 1 in hand |

### F. Score Threshold / Milestone
| Card | Hook | Effect |
|------|------|--------|
| **breakthrough** | `score_threshold` (10) | Gain "Breakthrough" marker: +1 to all future scores |
| **milestone_5** | `score_threshold` (5) | Draw 2 |
| **milestone_15** | `score_threshold` (15) | All farmers become +1 score permanently |
| **comeback** | `score_lost` | If behind by 10+, +3 score |

### G. Permanent Stacking / Upgrades (Shop-Matter)
| Card | Hook | Effect |
|------|------|--------|
| **loyal_customer** | `shop_purchase` | +1 permanent score per pack bought |
| **pack_rat** | `pack_opened` | +1 score per card from packs |
| **hoarder** | `modifier_purchased` | Modifiers cost 1 less (min 1) |
| **investor** | `game_start` | Start with +10 shop coins |

### H. Wizard / Multi-Factored / Random
| Card | Hook | Effect |
|------|------|--------|
| **chaos_wizard** | `turn_start` | Random: +2 score / draw 1 / deal 1 / +1 duration to board |
| **gambler** | `play_hand` | Flip coin: heads = double score, tails = discard hand |
| **diviner** | `turn_start` | Peek top 3 deck, choose order |
| **alchemist** | `card_played` | If card is red→+score, blue→draw, green→+duration, purple→modifier |

### I. Ghost / Duration Extensions
| Card | Hook | Effect |
|------|------|--------|
| **ghost_echo** | `ghost_triggered` | Copy the ghost's effect |
| **eternal_flame** | `turn_end` | All your ghosts +1 turn left |
| **necromancer** | `card_expired` | Return expired card to hand |
| **haunted** | `game_start` | Start with 3 random ghosts |

### J. Color-Matter (Beyond Combos)
| Card | Hook | Effect |
|------|------|--------|
| **prism** | `play_hand` | Count as all colors for combos |
| **color_drain** | `card_played` | Next card loses color, gains +2 score |
| **rainbow_bridge** | `turn_end` | If 5+ colors in discard, +5 score |
| **monochrome** | `turn_end` | If all board same color, double score |

---

## Permanent Non-Combat Upgrades (Shop Integration)

These persist across games for a deck (stored in deck metadata):

| Upgrade | Cost | Effect |
|---------|------|--------|
| **Starting Hand +1** | 500 | Start each game with +1 card |
| **Draw Per Turn +1** | 1000 | Draw 6 instead of 5 |
| **Max Board Size +1** | 1500 | Board holds 8 instead of 7 |
| **Ghost Duration +1** | 800 | All ghosts last 1 extra turn |
| **Combo Threshold -1** | 2000 | Combos trigger at 2+ instead of 3+ |
| **Farmer Score +1** | 1200 | All farmers score 3 instead of 2 |
| **Shop Discount 10%** | 2000 | All packs 10% cheaper |
| **Starting Coins +20** | 600 | Begin each run with 20 extra coins |
| **Reroll Hand (1/game)** | 1500 | Once per game, redraw hand |
| **Deck Vision** | 1000 | See top 3 cards of deck at all times |

Cards that interact with upgrades:
| Card | Hook | Effect |
|------|------|--------|
| **upgrade_seeker** | `shop_purchase` | If you own 3+ upgrades, +5 score |
| **tinkerer** | `turn_start` | If you have "Draw Per Turn +1", draw 1 extra |
| **collector** | `game_start` | Gain +1 score per upgrade owned |

---

## Implementation Priority

1. **Low effort, high value**: `turn_start`, `card_added_to_hand`, `card_removed_from_board`, `deck_reshuffled`
2. **Medium**: `opponent_card_played`, `score_threshold`, `score_lost`
3. **High effort (new actions)**: Board manipulation, deck modification, exile
4. **Meta**: Shop integration requires store schema changes

---

## V1 Port Candidates (from memory)

Need to check v1 for:
- "turn_right_green" → gardener (done)
- "all_green_plus_one" → veteran (done)  
- "buff_left_green" → coach (done)
- "turn_left_red" → left_trigger (planned)
- "buff_right_blue" → right_trigger (done)
- "discard_siphon" → planned
- "ghost_echo" → planned
- Modifier cards (mod_plus1 etc) — need ActionModifyDeck

---

## Next Steps

Pick 1-2 new events to implement, add 2-3 cards using them, test. Suggested order:

1. `turn_start` + `early_bird`, `hoarder`
2. `card_removed_from_board` + `scavenger`, `necromancer`
3. `score_threshold` + `breakthrough`, `comeback`
4. `opponent_card_played` + `spy`, `mimic`

Each proves one new event + action pattern.

---

## Additional Mechanics (User Requested)

### K. Multi-Turn Rituals / Sequence Tracking
Cards that remember play patterns across turns and pay off when sequence completes.

| Card | Mechanic | Effect |
|------|----------|--------|
| **ritual_dawn** | Track: 2 yellow played last turn → this turn play 3 green | If sequence met: +10 score, draw 3 |
| **ritual_dusk** | Track: 3 red played → next turn 2 purple | If sequence met: opponent discards 3, you draw 3 |
| **pattern_weaver** | Track any 3-color sequence | Complete 3-turn pattern → permanent +1 to all scores |
| **combo_chain** | Track combos across turns | 3 turns with combos → win condition progress |

**Needs**: Persistent per-player sequence state (stored in GameState), `ritual_progress` event emitted each turn.

### L. Prevention / Disruption / Suppression
Cards that restrict opponent's actions or disable effects.

| Card | Hook/Mechanic | Effect |
|------|---------------|--------|
| **silence_ward** | `turn_start` (opponent) | Opponent cannot play red cards for 3 turns |
| **color_ban** | `play_hand` (validation) | Choose color: opponent cannot play that color for 2 turns |
| **hand_lock** | `turn_start` (opponent) | Opponent max 1 card play per turn for 3 turns |
| **effect_nullifier** | Ghost on `card_played` | Next opponent card played has no effect (ghost consumes) |
| **draw_denial** | `turn_begin_draw` (opponent) | Opponent draws 0 instead of 5 for 2 turns |
| **score_freeze** | `score_gained` (opponent) | Opponent score gains halved (round down) for 3 turns |
| **ghost_banish** | `ghost_triggered` (opponent) | Prevent opponent ghost from firing, steal its turns |

**Needs**: Suppression state on GameState (per-player, keyed by restriction type), validation in `EventPlayHand` handler.

### M. Opponent Card Color / Type Triggers
React to specific colors or card types opponent plays.

| Card | Hook | Effect |
|------|------|--------|
| **red_hunter** | `opponent_card_played` (red) | Deal 2 damage (score to self) |
| **blue_thief** | `opponent_card_played` (blue) | Steal drawn card (copy to hand) |
| **green_warden** | `opponent_card_played` (green) | Your farmers gain +1 duration |
| **purple_inquisitor** | `opponent_card_played` (purple) | Opponent discards a purple card |
| **yellow_tax** | `opponent_card_played` (yellow) | Opponent pays 1 score to play yellow |
| **color_mirror** | `opponent_card_played` | Gain a card of same color from deck |
| **type_counter** | `opponent_card_played` (specific key) | Negate that specific card's effect |

**Needs**: `opponent_card_played` event with card color/key in payload.

### N. Hand Effect Disablers
Disable specific categories of card effects.

| Card | Mechanic | Effect |
|------|----------|--------|
| **anti_magic** | Suppression field | No `EventCardPlayed` triggers fire for opponent |
| **silence** | Suppression field | No `EventTurnEnd` triggers fire for opponent |
| **void_touch** | On play | Target opponent card loses all effects for 3 turns |
| **rule_breaker** | Global | Your cards ignore opponent's suppression fields |

**Needs**: Suppression flags checked in `letCardsRespond` before calling card actions.

### O. Delayed / Scheduled Effects
Cards that schedule future events.

| Card | Mechanic | Effect |
|------|----------|--------|
| **time_bomb** | On play | In 3 turns: deal 5 to all boards |
| **delayed_draw** | On play | In 2 turns: draw 3 |
| **future_boost** | On play | In 4 turns: all your board cards +2 score |
| **prophecy** | On play | Predict opponent's next play color → if right, +10 |

**Needs**: Scheduled event queue in GameState (turn_number, event_type, payload).

### P. State-Copying / Mirroring
Cards that copy opponent's state.

| Card | Hook | Effect |
|------|------|--------|
| **doppelganger** | `turn_start` | Copy opponent's board (cards become yours, 0 duration) |
| **parasite** | `turn_end` | Gain score equal to opponent's turn score gain |
| **shadow** | `opponent_card_played` | Play a copy of that card from your deck (free) |
| **echo** | `game_start` | Mirror opponent's first 3 plays each game |

**Needs**: Board copy action, deck search action.

---

## Implementation Priority (Updated)

1. **Low effort, high value**: `turn_start`, `card_removed_from_board`, `deck_reshuffled`
2. **Medium**: `opponent_card_played` (with color/key), `score_threshold`, `score_lost`
3. **Suppression system**: `suppression_state` on GameState + validation in play_hand
4. **Ritual system**: Per-player sequence tracker in GameState
5. **Scheduled events**: Turn-based event queue
6. **High effort (new actions)**: Board manipulation, deck modification, exile, copy
7. **Meta**: Shop integration requires store schema changes

---

## Proof of Concept: First Implementation

Start with `turn_start` event (trivial: emit after FlipTurn, before draw in TurnEnd handler) + 2 cards:
- `early_bird`: +1 score at turn start
- `hoarder`: draw 1, discard 1 at turn start

Then `opponent_card_played` + suppression state for prevention cards.