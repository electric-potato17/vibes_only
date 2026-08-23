# New Test Cards for Expanded Functionality

## Overview
15 new cards designed to test: hand sequencing, deck manipulation, opponent interaction, conditional triggers, duration stacking, copy/transform, modifier synergy, win conditions, multi-turn setup.

## Card Definitions (JSON for card_data.json)

```json
{
  "sequencer": {
    "name": "Sequencer",
    "score": 1,
    "duration": 1,
    "description": "When played, if remaining hand alternates red/black suits, gain +5 score. Tests hand_order sequencing."
  },
  "deck_manipulator": {
    "name": "Deck Manipulator", 
    "score": 0,
    "duration": 1,
    "description": "When played, put a random card from your discard pile on top of your deck. Tests deck manipulation via ActionModifyDeck."
  },
  "mind_thief": {
    "name": "Mind Thief",
    "score": 2,
    "duration": 1,
    "description": "When played, opponent discards a random card from hand. Tests opponent interaction via ActionModifyDeck on opponent."
  },
  "farmer_lord": {
    "name": "Farmer Lord",
    "score": 1,
    "duration": 3,
    "description": "At turn end, if you have 3+ farmers on board, gain +3 score. Tests conditional board counting trigger."
  },
  "growing_power": {
    "name": "Growing Power",
    "score": 0,
    "duration": 5,
    "description": "Each turn end, this card's score increases by 1 permanently. Tests duration stacking and persistent modification."
  },
  "mirror_image": {
    "name": "Mirror Image",
    "score": 0,
    "duration": 1,
    "description": "When played, copy target card on your board (create duplicate in hand). Tests copy/transform mechanics."
  },
  "modifier_magnet": {
    "name": "Modifier Magnet",
    "score": 1,
    "duration": 3,
    "description": "When a modifier is applied to any card, this gains +2 score. Tests EventModifierApplied chain trigger."
  },
  "enhanced_farmer": {
    "name": "Enhanced Farmer",
    "score": 2,
    "duration": 1,
    "description": "Base farmer. When you have mod_plus1 applied to farmers, this gains +2 additional score. Tests modifier synergy."
  },
  "copy_target": {
    "name": "Copy Target",
    "score": 3,
    "duration": 2,
    "description": "High-value target for mod_copy. When copied, both copies gain +1 score. Tests mod_copy interaction."
  },
  "reroll_bait": {
    "name": "Reroll Bait",
    "score": 0,
    "duration": 1,
    "description": "When transformed by mod_reroll, becomes a random premium card. Tests mod_reroll transformation."
  },
  "sudden_victory": {
    "name": "Sudden Victory",
    "score": 0,
    "duration": 3,
    "description": "At turn end, if your score >= 15, you win immediately. Tests alternative win condition."
  },
  "ritualist": {
    "name": "Ritualist",
    "score": 0,
    "duration": 4,
    "description": "Each turn end, add a 'ritual_counter' to this card. When counters reach 3, deal 10 damage to opponent. Tests multi-turn setup."
  },
  "coin_master": {
    "name": "Coin Master",
    "score": 1,
    "duration": 2,
    "description": "When played, gain 3 coins (added to deck's currency). Tests resource/coin mechanics if implemented."
  },
  "deck_diviner": {
    "name": "Deck Diviner",
    "score": 0,
    "duration": 2,
    "description": "When played, reveal top 3 cards of deck, put one in hand, rest on bottom. Tests deck inspection/manipulation."
  },
  "opponent_watcher": {
    "name": "Opponent Watcher",
    "score": 1,
    "duration": 3,
    "description": "At turn end, if opponent has more cards in hand than you, draw 2 cards. Tests cross-player state observation."
  }
}
```

## Event/Action Mapping

| Card | Listens To | Emits Action |
|------|------------|--------------|
| sequencer | EventBeforeCardPlayed (self) | ActionAddScore (+5 if pattern) |
| deck_manipulator | EventBeforeCardPlayed (self) | ActionModifyDeck (move discard→deck top) |
| mind_thief | EventBeforeCardPlayed (self) | ActionModifyDeck (opponent discard) |
| farmer_lord | EventTurnEnd (self on board) | ActionAddScore (+3 if condition) |
| growing_power | EventTurnEnd (self on board) | ActionModifyDeck (self score++) |
| mirror_image | EventBeforeCardPlayed (self) | ActionModifyDeck (copy target to hand) |
| modifier_magnet | EventModifierApplied (any) | ActionAddScore (+2) |
| enhanced_farmer | EventTurnEnd (self on board) | ActionAddScore (bonus if mod_plus1 on farmers) |
| copy_target | EventModifierApplied (mod_copy on self) | ActionAddScore (+1 to both) |
| reroll_bait | EventModifierApplied (mod_reroll on self) | ActionModifyDeck (transform) |
| sudden_victory | EventTurnEnd (self on board) | ActionModifyDeck (set game_over) |
| ritualist | EventTurnEnd (self on board) | ActionAddScore (at 3 counters) |
| coin_master | EventBeforeCardPlayed (self) | ActionModifyDeck (add coins) |
| deck_diviner | EventBeforeCardPlayed (self) | ActionModifyDeck (reveal + move) |
| opponent_watcher | EventTurnEnd (self on board) | ActionDrawCard (if condition) |

## Engine Extensions Needed

1. **Opponent hand access** in CardRef / GameState for mind_thief
2. **Deck inspection** API for deck_diviner
3. **Coin gain action** for coin_master (extend ActionType)
4. **Cross-player condition checking** for opponent_watcher
5. **Persistent card modification** for growing_power (score increase persists across turns)
6. **Win condition injection** for sudden_victory

## Test Scenarios

1. **Sequencing test**: Build hand [red, black, red, black], play sequencer → +5
2. **Deck manipulation**: Fill discard, play deck_manipulator → next draw is from discard
3. **Opponent discard**: Opponent has 5 cards, play mind_thief → opponent has 4
4. **Conditional trigger**: 3 farmers on board, farmer_lord turn end → +3
5. **Duration stacking**: growing_power on board 3 turns → score = 3
6. **Copy mechanics**: mirror_image + copy_target → two copy_targets in hand
7. **Modifier chain**: Apply mod_plus1 to farmer → enhanced_farmer bonus triggers
8. **Mod copy**: Apply mod_copy to copy_target → both get +1
9. **Mod reroll**: Apply mod_reroll to reroll_bait → becomes premium card
10. **Alt win**: Reach 15 score with sudden_victory on board → instant win
11. **Multi-turn**: ritualist survives 3 turns → 10 damage
12. **Coin gain**: Play coin_master → deck coins +3
13. **Deck divining**: Play deck_diviner → choose best of top 3
14. **Catch-up**: Opponent has 7 cards, you have 3, opponent_watcher → draw 2

## Integration Priority

**Phase 1** (no engine changes): sequencer, farmer_lord, modifier_magnet, enhanced_farmer, copy_target, reroll_bait
**Phase 2** (minor engine): deck_manipulator, mirror_image, deck_diviner
**Phase 3** (new mechanics): mind_thief, growing_power, sudden_victory, ritualist, coin_master, opponent_watcher