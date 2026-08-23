#!/bin/bash
# Overnight batch runner - runs extensive AI vs AI matchups with new cards
# Usage: ./overnight_batch.sh

set -e

cd /Users/phil/cardgame/v2

TIMESTAMP=$(date +%Y%m%d_%H%M%S)
RESULTS_DIR="/tmp/overnight_${TIMESTAMP}"
mkdir -p "$RESULTS_DIR"

echo "========================================="
echo "OVERNIGHT BATCH RUNNER"
echo "Started: $(date)"
echo "Results: $RESULTS_DIR"
echo "========================================="

# Phase 1: Static Provider Tournaments (fast, deterministic)
echo ""
echo "=== PHASE 1: Static Provider Tournaments ==="

# New cards: gardener, veteran, coach, farmer_lord, modifier_magnet
# Each matchup runs 100 games with randomized decks

# Baseline: stub vs stub (pure RNG)
echo "--- Baseline: Stub vs Stub ---"
go test ./testharness -run "TestBatchRunner_Overnight/stub_vs_stub" -v -timeout 600s 2>&1 | tee "$RESULTS_DIR/phase1_stub.log"

# Aggressive vs Conservative
echo "--- Aggressive vs Conservative ---"
go test ./testharness -run "TestBatchRunner_Overnight/aggressive_vs_conservative" -v -timeout 600s 2>&1 | tee "$RESULTS_DIR/phase1_aggressive_vs_conservative.log"

# Balanced vs Aggressive
echo "--- Balanced vs Aggressive ---"
go test ./testharness -run "TestBatchRunner_Overnight/balanced_vs_aggressive" -v -timeout 600s 2>&1 | tee "$RESULTS_DIR/phase1_balanced_vs_aggressive.log"

# Phase 2: New Card Matchups
echo ""
echo "=== PHASE 2: New Card Matchups ==="

# Mixed deck with all new cards, balanced vs balanced
echo "--- Mixed Deck: Balanced vs Balanced ---"
go test ./testharness -run "TestBatchRunner_Overnight/mixed_deck_balanced" -v -timeout 600s 2>&1 | tee "$RESULTS_DIR/phase2_mixed_deck.log"

# New cards aggressive vs conservative
echo "--- New Cards: Aggressive vs Conservative ---"
go test ./testharness -run "TestBatchRunner_Overnight/new_cards_aggressive" -v -timeout 600s 2>&1 | tee "$RESULTS_DIR/phase2_new_cards_aggressive.log"

# All new cards with stub providers
echo "--- All New Cards: Stub vs Stub ---"
go test ./testharness -run "TestBatchRunner_Overnight/all_new_cards_stub" -v -timeout 600s 2>&1 | tee "$RESULTS_DIR/phase2_all_new_cards.log"

# Phase 3: Extended batches (larger sample sizes)
echo ""
echo "=== PHASE 3: Extended Batches ==="

# More games for statistically significant data
# Each matchup: 500 games with randomized decks
echo "--- Extended: Stub vs Stub (500 games) ---"
go test ./testharness -run "TestBatchRunner_Overnight" -v -timeout 3600s 2>&1 | tee "$RESULTS_DIR/phase3_all.log"

# Phase 4: LLM vs RuleProvider (if LLM server is running)
echo ""
echo "=== PHASE 4: LLM vs RuleProvider ==="
echo "Skipping LLM tests - run manually: go test ./testharness -run TestMilestone7_LLMPlayers -v -timeout 600s"

echo ""
echo "========================================="
echo "OVERNIGHT BATCH COMPLETE"
echo "Finished: $(date)"
echo "Results saved to $RESULTS_DIR"
echo "Metrics files:"
ls -la /tmp/batch_metrics_*.json 2>/dev/null || echo "  (no metrics files found)"
echo "========================================="