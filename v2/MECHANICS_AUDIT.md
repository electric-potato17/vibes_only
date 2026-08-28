# Card Mechanics Audit — v2 Backend

Generated: 2026-08-25
Updated: 2026-08-26 (new events + prevention/ritual cards)

---

## All Cards in card_data.json (36 cards)

| Card Key | Has Action? | Hook(s) | Test? | Notes |
|----------|-------------|---------|-------|-------|
| **farmer** | ✅ | `EventCardPlayed` → +score | ✅ `TestPlayHand_Farmer_ScoreEffect` | Base score card |
| **knight** | ❌ | — | ❌ | No effect (vanilla) |
| **red_ally** | ✅ | `EventCardPlayed` → +1 score | ✅ `TestPlayHand_RedAlly_ChainTrigger` | Chain trigger demo |
| **red_ally_score** | ✅ | `EventScoreGained` → +1 score | ❌ | Chain depth demo (no dedicated test) |
| **salvager** | ✅ | `EventBeforeDiscard` → draw 1 | ❌ | Draw on discard |
| **end_turn_witness** | ✅ | `EventTurnEnd` → nil | ❌ | Validation only |
| **discard_witness** | ✅ | `EventBeforeDiscard` → nil | ❌ | Validation only |
| **draw_witness** | ✅ | `EventCardDrawn` → nil | ❌ | Validation only |
| **test_chain_starter** | ✅ | `EventCardPlayed` → +2 score | ❌ | Starts chain |
| **test_chain_reactor** | ✅ | `EventScoreGained` → opponent +1 | ❌ | Reacts to chain |
| **test_draw_on_discard** | ✅ | `EventBeforeDiscard` → draw 2 | ❌ | Draw chain |
| **test_board_scorer** | ✅ | `EventTurnEnd` → score = board count | ❌ | Board counting |
| **test_hand_scorer** | ✅ | `EventTurnEnd` → score = hand count | ❌ | Hand counting |
| **test_explosive** | ✅ | `EventCardPlayed` → +3 score (placeholder) | ❌ | Needs discard-other action |
| **test_sacrifice** | ✅ | `EventCardPlayed` → +3 score (placeholder) | ❌ | Needs destroy-board action |
| **mod_plus1** | ❌ | — | ❌ | Modifier (deck mutation) |
| **mod_delete** | ❌ | — | ❌ | Modifier (deck mutation) |
| **mod_copy** | ❌ | — | ❌ | Modifier (deck mutation) |
| **mod_reroll** | ❌ | — | ❌ | Modifier (deck mutation) |
| **gardener** | ✅ | `EventTurnEnd` → +1 per farmer on board | ✅ `TestPlayHand_Gardener_TurnEndBoardCount` | Conditional board count |
| **veteran** | ✅ | `EventCardPlayed` → +1 per knight in discard | ✅ `TestPlayHand_Veteran_DiscardCount` | Discard pile counting |
| **coach** | ✅ | `EventCardPlayed` → draw 1 | ✅ `TestPlayHand_Coach_DrawEffect` | Draw on play |
| **farmer_lord** | ✅ | `EventTurnEnd` → +3 if 3+ farmers | ✅ `TestPlayHand_FarmerLord_ConditionalScore` | Conditional board count |
| **modifier_magnet** | ✅ | `EventModifierApplied` → +2 score | ❌ | Modifier reaction |
| **area_scorer** | ✅ | `EventCardPlayed` → score = pre-existing board | ✅ `TestPlayHand_AreaScorer_BoardCount` | Board snapshot |
| **right_trigger** | ✅ | `EventCardPlayed` → next card +3 | ✅ `TestPlayHand_RightTrigger_Positional` | Positional (play_index) |
| **early_bird** | ✅ | `EventTurnStart` → +1 score | ✅ `TestTurnStart_EarlyBird_OnBoard` | Turn-start engine |
| **hoarder** | ✅ | `EventTurnStart` → draw 1 | ✅ `TestTurnStart_Hoarder_Draw` | Turn-start draw |
| **color_ward** | ✅ | `EventOpponentCardPlayed` (red) | ✅ `TestOpponentCardPlayed_ColorWard` | Punishment ghost |
| **max_plays_ward** | ✅ | `EventOpponentCardPlayed` (2nd+) | ✅ `TestOpponentCardPlayed_MaxPlaysWard` | Punishment ghost |
| **silence_ward** | ✅ | `EventOpponentCardPlayed` (any) | ✅ `TestOpponentCardPlayed_SilenceWard` | Punishment ghost |
| **draw_denial** | ✅ | `EventTurnStart` (opponent) | ✅ `TestTurnStart_DrawDenial` | Punishment ghost |
| **ritual_tracker** | ✅ | `EventTurnEnd` (board>=3) | ✅ `TestRitualTracker_TurnEndPayoff` | Multi-turn ritual |
| **combo_chain** | ✅ | `EventTurnEnd` (board count) | ✅ `TestComboChain_TurnEndBoardScore` | Multi-turn ritual |

---

## Combos (5 registered, 0 tested)

| Combo Key | Trigger | Effect | Test |
|-----------|---------|--------|------|
| combo_3_red | 3+ red in hand | +3 score | ❌ |
| combo_3_blue | 3+ blue in hand | draw 1 | ❌ |
| combo_3_green | 3+ green in hand | +1 per green | ❌ |
| combo_3_purple | 3+ purple in hand | +2 score | ❌ |
| combo_3_yellow | 3+ yellow in hand | +2 score | ❌ |

---

## Mechanics Taxonomy

### 1. On-Play Effects (`EventCardPlayed`)
| Card | Effect | Test |
|------|--------|------|
| farmer | +score (base) | ✅ |
| red_ally | +1 score (any card) | ✅ |
| test_chain_starter | +2 score | ❌ |
| test_explosive | +3 (placeholder) | ❌ |
| test_sacrifice | +3 (placeholder) | ❌ |
| veteran | +1 per knight in discard | ✅ |
| coach | draw 1 | ✅ |
| area_scorer | score = board count | ✅ |
| right_trigger | next card +3 (positional) | ✅ |

**Missing variants**: left_trigger (prev card), self-buff on play, conditional on-play (color, hand size, etc.)

### 2. Turn-Start Effects (`EventTurnStart`) — NEW
| Card | Effect | Test |
|------|--------|------|
| early_bird | +1 score at turn start | ✅ |
| hoarder | draw 1 at turn start | ✅ |
| draw_denial (ghost) | +1 score on opponent turn start | ✅ |

### 3. Turn-End Effects (`EventTurnEnd`)
| Card | Effect | Test |
|------|--------|------|
| gardener | +1 per farmer on board | ✅ |
| farmer_lord | +3 if 3+ farmers | ✅ |
| test_board_scorer | score = board count | ❌ |
| test_hand_scorer | score = hand count | ❌ |
| end_turn_witness | nil (validation) | ❌ |
| ritual_tracker (ghost) | +5 if board>=3 | ✅ |
| combo_chain (ghost) | +1 per board card | ✅ |

**Missing variants**: opponent turn-end reaction, multi-turn buildup, decay

### 4. Opponent Card Played (`EventOpponentCardPlayed`) — NEW
| Card | Trigger | Effect | Test |
|------|---------|--------|------|
| color_ward (ghost) | opponent plays red | +2 score (punish) | ✅ |
| max_plays_ward (ghost) | opponent plays 2nd+ card | +3 score (punish) | ✅ |
| silence_ward (ghost) | opponent plays any card | +2 score (punish) | ✅ |

**Missing variants**: opponent discard reaction, steal on opponent play, copy opponent card

### 5. Discard Effects (`EventBeforeDiscard`)
| Card | Effect | Test |
|------|--------|------|
| salvager | draw 1 | ❌ |
| test_draw_on_discard | draw 2 | ❌ |
| discard_witness | nil (validation) | ❌ |

**Missing variants**: opponent discard reaction, score on discard, steal on discard

### 6. Chain Triggers (`EventScoreGained`, `EventDrawGained`)
| Card | Trigger | Effect | Test |
|------|---------|--------|------|
| red_ally_score | score_gained | +1 score | ❌ |
| test_chain_reactor | score_gained | opponent +1 | ❌ |

**Missing variants**: draw_gained chains, multi-step chain limits

### 7. Modifier System (`EventModifierApplied`)
| Card | Effect | Test |
|------|--------|------|
| modifier_magnet | +2 on any modifier | ❌ |
| mod_plus1 | +1 score to deck card | ❌ (no action registered) |
| mod_delete | remove from deck | ❌ |
| mod_copy | duplicate in deck | ❌ |
| mod_reroll | transform to random | ❌ |

**Missing**: Modifier application action type, deck mutation engine

### 8. Positional / Hand-Order Effects
| Card | Effect | Test |
|------|--------|------|
| right_trigger | next card +3 | ✅ |
| (coach) | draw (not positional) | ✅ |

**Missing**: left_trigger, center_trigger, play-order-dependent combos

### 9. Ghost System (Duration > 0)
- Register on discard/play → fires on matching event for N turns
- Same `getCardAction` → `applyAction` path as normal cards
- Tested: ✅ `TestGhost_RegistersOnDiscard`, `TestGhost_FiresOnMatchingEvent`, `TestGhost_ExpiresAfterTurns`

### 10. Color Combos (3+ same color in hand play)
- 5 colors registered, 0 tested

### 11. Board State Queries (used in effects)
- Count by key (farmer, knight)
- Count total board
- Count hand
- Count discard pile
- Check color

---

## Test Coverage Summary

| Category | Cards with Actions | Cards Tested | Coverage |
|----------|-------------------|--------------|----------|
| On-Play | 9 | 5 | 56% |
| Turn-End | 5 | 2 | 40% |
| Discard | 3 | 0 | 0% |
| Chain | 2 | 0 | 0% |
| Modifier | 1 | 0 | 0% |
| Positional | 1 | 1 | 100% |
| Ghost | N/A (system) | 3 | 100% |
| Combos | 5 | 0 | 0% |
| **Total** | **26** | **8** | **31%** |

*Excludes: knight (no effect), 4 modifiers (no action), 3 witnesses (nil action)*

---

## Missing Mechanics from v1 / Design Docs

From earlier conversations and NEW_CARDS.md references:

1. **left_trigger** — boost previous card in hand play
2. **discard_siphon** — on discard, steal score from opponent
3. **turn_end_counter** — counts turn ends, bursts at threshold
4. **opponent_watcher** — reacts to opponent's plays (EventCardPlayed on other player)
5. **ghost_echo** — copies/extends ghost triggers
6. **color_combo_card** — conditional on color mix (not just 3+ same)
7. **board_manipulation** — move/swap/destroy cards on board (needs new actions)
8. **hand_manipulation** — reorder/draw/discard from hand programmatically
9. **deck_manipulation** — search/shuffle/peek deck (modifiers touch this)
10. **score_threshold** — effects that trigger at specific score milestones

---

## Action Types Currently Defined

```go
ActionAddScore      // +score to player
ActionDrawCard      // draw N cards
ActionAddScoreBoard // +score = board count (snapshot at hand start)
```

**Needed for missing mechanics**:
- `ActionDiscardHand` — discard specific card from hand
- `ActionRemoveFromBoard` — destroy board card
- `ActionModifyDeck` — apply modifier to deck card
- `ActionSwapBoard` — swap two board cards
- `ActionStealScore` — transfer score between players

---

## Recommended Next Steps

1. **Write tests for untested registered cards** (18 cards)
   - Priority: chain cards, discard cards, modifier_magnet, test_* cards
2. **Implement missing action types** for board/hand/deck manipulation
3. **Port v1 cards** one-by-one, each proving one new mechanic
4. **Add combo tests** (5 combos)
5. **Implement planned missing cards** (left_trigger, discard_siphon, etc.)