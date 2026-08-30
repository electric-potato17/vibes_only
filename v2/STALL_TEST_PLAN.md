# Stall Test Plan — supervisor guide for parallel-code-agent (pca) execution

## Purpose

Reproduce the **economy/modifiers server-flow stall** (0/0 scores, turns 41–61,
`card_played_farmer=148`, `score_ev=0`, game never ends) in progressively
smaller engine-side unit tests, then fix it. One supervising LLM dispatches each
phase to a fresh pca worker with the **phase prompt** below; the worker runs it,
reports, and the supervisor reads the result and picks the next phase.

The reproduction ladder starts from a known-red baseline (full stored-log replay)
and strips one variable at a time. The first rung that **goes green** after a
**red** one pins the necessary cause; the first rung that stays **red at
minimal inputs** is the isolated bug.

---

## Supervisor orchestration rules (read first)

1. **Sequential, not parallel, for mutating phases.** Every phase writes Go test
   files in `game/`. If pca workers run concurrently they collide on
   `engine_test.go` and the package. Run phases one at a time. Only pure-
   read / analysis work (reading presets, tracing `card.go` hooks) may be
   delegated in parallel.
2. **One worker = one new file.** Each phase writes ONLY its own
   `game/stall_phaseN_test.go` (plus, where explicitly stated, a tiny shared
   helper in `game/stall_helpers_test.go` owned by Phase 0). Workers never edit
   `engine_test.go`, `engine.go`, `card.go`, or any non-test file. Fixes happen
   only in the final Fix phase, by the supervisor or one designated worker.
3. **Shared file ownership**: `game/stall_helpers_test.go` (deck builders,
   mover, event constructors) is written in Phase 0 and frozen. Later phases may
   read it but must not change it; if a phase needs a new helper, it adds it
   locally in its own file.
4. **Branch & commit**: all work on branch `tui/completion-bugfixes`. NO commits
   until the Fix phase produces all-green (`go build ./... && go vet ./... &&
   go test ./...`) AND the harness passes. `tui/harness/probe_test.go` must never
   be committed. Worker exit reports include `git status --short` for the
   supervisor to verify scope.
5. **Expected red is a success for repro phases.** For Phases 0–7 the worker's
   job is to make a test that FAILS with the stall signature, or to prove a
   candidate variable is NOT the cause (green). Both outcomes are data; the exit
   report decides the next phase, per each phase's "Decision tree".
6. **Every command run must be shown.** Workers report exact `go test ./game/ -run
   '<pattern>' -v` output tails (the phase's success criteria list the exact
   commands). No `t.Logf`-only blind assertions — every assertion must `t.Fatalf`/
   `t.Errorf`, never a bare `t.Logf("expected X, got %d")`.

---

## Shared environment facts (paste into every worker prompt)

- Repo: `/Users/phil/cardgame/cardgame-tui-playloop/v2`, Go module
  `github.com/phil/cardgame/v2`. Subpackages: `game` (engine),
  `api` (HTTP server, owns presets), `store`, `tui/harness` (e2e probes).
- Config (`game/config.go`): `ScoreThreshold: 20`, `DrawPerTurn: 3`,
  `MaxPlayPerTurn: 5`. **No deck-exhaustion win condition and no max-turn cap** —
  a game where nobody scores ≥20 can spin forever. Winner = first player ≥20.
- Engine API (`game/engine.go`): `ProcessAll(state *GameState, events []Event)`
  processes events in order. Event types: `game_start`, `play_hand`, `turn_end`,
  `turn_start`, `discard`, `card_played` (engine-internal). The main loop posts
  ONLY `game_start` (via quickstart) and `play_hand`. `handlePlayHand` processes,
  in order: (1) `discard_indices` (into pre-reorder hand), (2) `hand_order`
  reorder (non-destructive; unlisted card IDs append in relative order), (3)
  `hand_indices` played from the reordered hand. No hook (`RegisterAction`) fires
  if `gs.getCard(self)` returns nil or `card.Key` ≠ the hook's key — zero-value
  cards (`CardInstance{Key:""}`) satisfy neither and silently produce no action.
- Card hooks live in `game/card.go` via `RegisterAction(key, event, handler)`:
  farmer +2 on play, knight +3 on play, red_ally +1/play (chain), veteran +1 per
  knight in discard pile on play, coach draw 1 on play, gardener +1/farmer on
  board at turn end, farmer_lord +3 if ≥3 farmers at turn end, salvager draw 1 on
  discard. **`mod_plus1/mod_delete/mod_copy/mod_reroll` have NO hooks and score
  0** — `starter_modifiers` includes them in the play deck (possible design bug).
- Preset decks (defined in `api/server.go`, doubled to 52 cards):
  - `starter_economy`: farmer 14→28, gardener 4→8, coach 3→6, salvager 3→6,
    veteran 2→4. Sum 52.
  - `starter_modifiers`: knight 8→16, farmer 6→12, mod_plus1 3→6, mod_delete 2→4,
    mod_copy 2→4, mod_reroll 2→4. (Verify actual composition by reading
    `api/server.go`; treat listed numbers as approximate until then.)
  - `starter_balanced` / `starter_aggro`: end fine (turn 4–6) — useful as
    green controls.
- Stall signature to assert on (numbers from stored-log replay): after replay,
  `state.Phase == "executing"`, `state.Turn >= 40`, `scores == 0/0`,
  `game_over` never reached.
- Green controls that MUST NOT stall: balanced ✓ (ends ~turn 43, 34/8), aggro ✓
  (ends ~turn 5, 28/15). Economy is the red case.
- Deck/seed facts: on the server path, `game_start` payload contains
  `shuffle_seed` as a STRING (which becomes the replay seed) and possibly an
  empty `deck` array (fallback = `gm.DeckKeys`). Seeds are huge `SeedFromString`
  int64s — the stall is systematic (4/4 server rounds), not seed luck
  (seed sweep 1..100 in pure engine: 0/100 stalls).

---

# Phases

## Phase 0 — Bootstrap: deck-level replay baseline in `game/`

**Goal.** Move the known-red reproduction into the `game` package as a permanent
test + write the shared helpers every later phase uses. This is the sandbox all
smaller rungs are carved from.

**Worker prompt.**

```
You are a coding agent working in /Users/phil/cardgame/cardgame-tui-playloop/v2
(Go module github.com/phil/cardgame/v2). The game engine stalls for the
starter_economy deck in the real flow: 0/0 scores, turns 40+, never game_over.
The reproduction is proven at full-log scale via tui/harness/probe_test.go
(TestProbeStoreEvents). Your job: build the engine-side baseline repro plus
frozen shared helpers, in new test files ONLY.

Context you may rely on (verified): game.ProcessAll(state *GameState, events
[]Event) processes ordered events; game_start then alternating play_hand events
drive the whole game (each play_hand implicitly ends the turn and deals 3).
handlePlayHand order: discard_indices → hand_order (non-destructive) →
hand_indices (into reordered hand). Card hooks fire only if
gs.getCard(self) resolves a non-nil card whose Key equals the hook key.
Config: ScoreThreshold 20, DrawPerTurn 3, MaxPlayPerTurn 5, no deck-exhaust
win, no max-turn cap.

Task:
1. Read game/engine.go (handlePlayHand, runCardTriggers, processEvent),
   game/card.go (hook registrations), game/config.go, game/state.go
   (NewGameWithDeck, DiscardHandCard, getCard, Summary), game/engine_test.go
   (test style used in this package), and tui/harness/probe_test.go
   (TestProbeStoreEvents — THE data source for the stall event log shape).
2. Create game/stall_helpers_test.go (package game) with:
   - deckEconomy() []string — 52 cards: farmer×28, gardener×8, coach×6,
     salvager×6, veteran×4 (verify counts sum to 52).
   - deckModifiers() []string — mirror starter_modifiers composition read
     from api/server.go at runtime of YOUR analysis (hardcode the final
     counts; add a comment with the api/server.go source lines).
   - moverEvent(state *GameState, player int) Event — the server mover's
     exact play_hand shape: hand_indices = [0..min(5,len(hand))-1] as
     []interface{} of float64 (JSON-decoded shape), hand_order = ALL hand
     card IDs (identity order, []interface{} of string). This is
     TestProbeServerPlay's exact payload.
   - Use deterministic seeds; no t.Logf-only assertions anywhere.
3. Create game/stall_phase0_test.go with TestStallPhase0_Baseline:
   Assert game_over cannot be reached using deckEconomy + moverEvent for 60
   synthetic turns — EXCEPT this must be run against the STORED-LOG shape,
   not your own generated moves, because generated moves currently end
   (seed sweep 1..100 ends turn 4–6). So:
   a. First reproduce the stored-log stall IN GAME: copy the essential
      shape from TestProbeStoreEvents — events[0] game_start with
      shuffle_seed (string) + deck from DeckFromStart fallback, then 41
      play_hand events with the EXACT payloads the stored log had
      (hand_order = the ≤5 subset shape, float64 indices, detail "play_hand").
      Put the 2–3 representative raw play_hand payloads as inline samples in
      a comment so later phases can see the server's actual shape.
   b. Assert stall signature: after ProcessAll, phase != game_over,
      total score == 0, turn >= 40. This test is EXPECTED RED (it
      reproduces). Also hard-assert the green control: same helper with
      deckEconomy + moverEvent (full-order mover) for 60 turns MUST reach
      game_over — if that control ever fails, report it immediately, it
      means the engine-side full-order path broke.
4. Report, do not fix. If any file outside game/stall_phase0_test.go and
   game/stall_helpers_test.go would need editing, stop and report instead.
   Do NOT edit engine.go, card.go, state.go, api/, tui/, or engine_test.go.

Files to write (ONLY): game/stall_helpers_test.go, game/stall_phase0_test.go.
Do NOT modify any other file. Do NOT commit. Do NOT touch
tui/harness/probe_test.go.

Success criteria (all must hold; show command+output):
- `cd /Users/phil/cardgame/cardgame-tui-playloop/v2 && go build ./...` passes.
- `go test ./game/ -run TestStallPhase0_Baseline -v` FAILS with the stall
  signature (0/0 scores, turn>=40, no game_over) — that is the expected red.
- `go test ./game/ -run TestStallPhase0_GreenControl -v` PASSES (economy +
  full-order mover reaches game_over) — prove the mover path is green.
- `go test ./game/ -run TestStallPhase0_StoredLog -v` FAILS with the stored-log
  shape (subset hand_order) — the genuine server-shaped reproduction.
- Share helpers compile; `go vet ./game/` clean for the new files.

Exit report: the three test names + pass/fail + key numbers; the inline sample
payloads you recorded; git status --short; a one-paragraph description of the
difference between the green mover shape and the red stored-log shape (watch
hand_order subset vs full, game_start payload contents, seed handling).
```

**Decision tree (supervisor reads exit report).**
- StoredLog red + GreenControl green + Baseline(turn60) red → the server-shaped
  subset payload is the culprit class. Proceed Phase 4 (order shape) then 5
  (zero slots). 
- GreenControl ALSO red → engine's full-order path is broken post-simplification;
  halt and diff `handlePlayHand` reorder (this would be a regression from the
  2-event change, not the original stall).

---

## Phase 1 — Drop `game_start` from the replay

**Goal.** Determine whether the stall requires the `game_start` event (its
payload, deck re-init, or seed handling), or whether pure `play_hand` logs
reproduce it.

**Worker prompt.**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2.
Context: Phase 0 built game/stall_helpers_test.go + game/stall_phase0_test.go
(TestStallPhase0_StoredLog reproduces the stall from a stored-log-shaped event
sequence). Your job: same stored-log sequence, but WITHOUT the game_start event.

Read: game/stall_phase0_test.go (the stored-log fixture — reuse its payloads),
game/engine.go (processEvent / handleGameStart — what does game_start actually
do to state?), game/state.go (NewGameWithDeck + how seed flows into the draw
order).

Task:
1. Create game/stall_phase1_test.go, TestStallPhase1_NoGameStart: take the
   exact stored-log play_hand sequence from Phase 0 (copy the fixture; do not
   refactor it), drop events[0] (game_start), ProcessAll on a fresh
   NewGameWithDeck(deckEconomy(), seed) where seed matches the original.
   Assert the stall signature (phase != game_over, total score == 0,
   turn >= 40).
2. Second test TestStallPhase1_GameStartOnlyThenPlay: same but KEEP game_start
   with its raw payload (empty-or-size-52 deck, shuffle_seed string) and replay
   the SAME play_hand sequence. Assert stall signature again.
3. Compare: run both. If neither reproduces, run the Phase 0 StoredLog again to
   confirm the fixture still stalls — if it does NOT, report that the fixture
   degraded and stop (the Phase 0 worker's stored payloads were not stable).

Files to write (ONLY): game/stall_phase1_test.go. Never edit shared helpers or
engine files. Do not commit.

Success criteria (show command+output for each):
- `go test ./game/ -run 'TestStallPhase1' -v` — report per-test pass/fail.
- At least one of: (a) NoGameStart FAILS with stall signature → game_start NOT
  required; (b) NoGameStart PASSES (reaches game_over) AND GameStartOnlyThenPlay
  FAILS → game_start IS required; (c) both PASS → the stall needs more than
  these two inputs, report and proceed.
- `go build ./...` and `go vet ./game/` clean for the new file.

Exit report: which of (a)/(b)/(c) held; exact numbers; if (b), what in the
game_start payload differs (deck size in payload? seed string? detail?) — quote
the payload sample from the fixture; git status --short.
```

**Decision tree.** (a) → stall is in play_hand processing; go Phase 2 (single
event). (b) → game_start payload re-inits something (deck? phase? turn?); give
Phase 1.5 (below) or fold into Phase 2's fixture which keeps game_start. (c) →
need multi-event accumulation; go Phase 2 to test a single event anyway, then
Phase 3/4 as the accumulation probe.

---

## Phase 2 — First single `play_hand` event

**Goal.** Is the very first play_hand enough to stall (hooks dead on event #1),
or does the stall require accumulation over many turns?

**Worker prompt.**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2.
Context: Phase 0/1 established the stored-log replay and what game_start does.
Now: does ONE play_hand on turn 1 already fail to score?

Read: game/stall_helpers_test.go, game/engine_test.go (TestPlayHand_Farmer_ScoreEffect,
TestPlayHand_MultipleCards for how single-turn assertions are written), one
stored play_hand payload from the Phase 0 fixture comment.

Task:
1. Create game/stall_phase2_test.go. TestStallPhase2_FirstTurn:
   NewGameWithDeck(deckEconomy(), fixedSeed) → game_start event (raw payload
   from fixture) → the FIRST stored play_hand payload verbatim. Assert:
   player who moved has score > 0 (economy's first mover plays ≥1 farmer or
   coach/gardener scoring card). Use the SAME seed and hand the fixture uses;
   if the first mover's hand has no scoring card, use the second player's
   first play.
2. TestStallPhase2_IdentityMove: same setup but with moverEvent() (full-order
   identity shape). Assert score > 0 after the single play_hand.
3. If both pass, the hooks fire on event 1 in both shapes → the stall is
   accumulation: report and move to Phase 3 (index typing) which strips the
   envelope further.

Files to write (ONLY): game/stall_phase2_test.go. Do not edit helpers/engine.
Do not commit.

Success criteria (show command+output):
- `go test ./game/ -run 'TestStallPhase2' -v` per-test pass/fail.
- If the stored-shape single event FAILS to score (score stays 0) while the
  identity-shape single event scores — that difference IS the minimal repro;
  report loudly with both numbers.
- `go build ./...` clean.

Exit report: per-test pass/fail + scores observed; if a single stored-shape
event fails to score, quote its full payload and the hand it was played
against; git status --short.
```

**Decision tree.** Stored-shape single event red (0 score) → JACKPOT, minimal
repro found; diff that payload vs the identity shape (float indices? hand_order
subset? extra keys?) → Phase 4 then 5 refine which part. Both green →
accumulation (multi-turn) — jump to Phase 3 (float typing) and 4 (order shape),
then Phase 5 with a multi-turn fixture if needed.

---

## Phase 3 — Minimal payload, JSON-float indices

**Goal.** Isolate whether `float64` decoded indices (vs Go `int`) break the
engine's `hand_indices` resolution.

**Worker prompt.**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2.
Context: engine validates payloads with type-assertion; a JSON-decoded
"hand_indices": [0,1,2] arrives as []interface{} of float64. If any code path
asserts int, the card silently never plays. Verify.

Read: game/engine.go (validatePlayHand, handlePlayHand index resolution —
find every place hand_indices elements are type-asserted), game/action.go
(PayloadInt / any slice helpers), api/server.go (how the server decodes the
payload — same JSON lib the TUI uses).

Task:
1. Create game/stall_phase3_test.go. TestStallPhase3_FloatIndices:
   NewGameWithDeck(deckEconomy(), seed) → game_start (payload as in fixture) →
   ONE play_hand with hand_indices = []interface{}{float64(0), float64(1), ...}
   covering first ≤5 cards of the mover's hand, hand_order = full identity
   (moverEvent shape). Assert score > 0 and the played cards left the hand
   (hand size decreased by the number played).
2. TestStallPhase3_IntIndices: same but hand_indices as []interface{} of int —
   control. Must score.
3. TestStallPhase3_ReplayMany: replay a 10-turn moverEvent sequence (full
   order) with float indices. If this stalls while single-turn passes → the
   accumulation is real even with float indices and no subset; report the
   smallest turn count at which scores stop growing (binary-search it if the
   sequence is long).

Files to write (ONLY): game/stall_phase3_test.go. No helper/engine edits.
No commit.

Success criteria (show command+output):
- `go test ./game/ -run 'TestStallPhase3' -v` per-test pass/fail + numbers.
- Identify exactly where float64 vs int is (or isn't) handled: quote the type
  assertion lines from engine.go you relied on.
- `go build ./...`, `go vet ./game/` clean.

Exit report: per-test pass/fail; if float vs int differs, that's the bug class
(the server always sends floats); if identity full-order replay stalls at N
turns, report N; git status --short.
```

**Decision tree.** Float red + int green → engine index typing bug, minimal
repro, go straight to Fix phase. Both green → floats fine; next suspect is the
order/shape path (Phase 4) or hand-vs-draw bookkeeping over turns (Phase 5).

---

## Phase 4 — `hand_order` shape: subset vs full vs held-reorder

**Goal.** Pin the reorder path. Historically the mover sent hand_order = ≤5
played IDs only (subset), which the OLD engine used to truncate the hand; the
new engine appends unmatched IDs. Confirm the new engine is truly safe for all
three shapes, server-faithfully.

**Worker prompt.**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2.
Context: engine handlePlayHand reorders with hand_order (list of card IDs).
Three real shapes: (A) full identity (moverEvent), (B) subset = only the
played ≤5 IDs (old mover/old stored log), (C) subset + held-card reorder (new
TUI behavior — played ids first, then reordered unplayed ids). The old engine
truncated unlisted cards into zero-value CardInstances; the new one appends.
Your job: prove what the CURRENT engine does for (B) and (C) at the hand level.

Read: game/engine.go handlePlayHand + the reorder block, game/stall_helpers_test.go.

Task:
1. Create game/stall_phase4_test.go. For each shape A, B, C (table-driven):
   - NewGameWithDeck(deckEconomy(), seed), game_start.
   - Build hand_order as the shape defines; hand_indices = first ≤5.
   - After ProcessAll, assert: (i) every card NOT in hand_order is STILL in
     the hand (no truncation leak); (ii) every card still in the hand has
     Key != "" (no zero-value cards); (iii) hand length == pre-play length
     minus len(hand_indices); (iv) played card graveyarded/discarded.
   - For shape C specifically: also assert the held cards' relative order
     matches the reorder request.
2. TestStallPhase4_Replay60: replay 60 turns of shape B through game_start,
   assert stall signature (should FAIL/scoring-0 if subset still breaks
   something, or game_over if it's fixed). If shape B 60-turn passes (game
   over) that CONTRADICTS Phase 0's stored-log red — report the contradiction
   explicitly (fixture shape differs? detail field? seq?).
3. If contradictions appear, capture the difference between your generated
   shape-B 60-turn sequence and the stored-log fixture (compare: detail,
   turn-count per player, presence of empty play_hand passes, card counts).

Files to write (ONLY): game/stall_phase4_test.go. No helper/engine edits.
No commit.

Success criteria (show command+output):
- `go test ./game/ -run 'TestStallPhase4' -v` per-case pass/fail.
- The 60-turn shape-B result (red or green) with the contradiction analysis.
- `go build ./...`, `go vet ./game/` clean.

Exit report: per-shape (A/B/C) hand-integrity results; the shape-B 60-turn
outcome; if contradiction with Phase 0, list the fixture-vs-generated
differences you found; git status --short.
```

**Decision tree.** Shape B still destroys held cards → reorder fix incomplete;
minimal repro = single turn shape B; straight to Fix. Shape B 60-turn green →
subset alone is NOT the stall; the stored log must differ elsewhere (detail,
seed, game_start) — feed that diff into the Phase 5 fixture. Held-reorder (C)
integrity matters even if not the stall — it guards the new TUI behavior.

---

## Phase 5 — Zero-value card slots & `getCard` resolution

**Goal.** Prove or disprove the prime suspect: cards that end up with
`Key==""` (from reorder/mismatched IDs) make every farmer/knight hook guard
(`card == nil || card.Key != "farmer" → nil`) fire, so score stays 0 forever.

**Worker prompt.**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2.
Context: hooks (game/card.go) return nil unless gs.getCard(self) resolves a
card whose Key equals the hook's key. Zero-value CardInstance{Key:""} entries
— whether in hand, board, or referenced by a CardRef — null every hook.
Stored-log replays show card_played_farmer×148 but score_ev==0: evidence the
hooks are all returning nil. Find the zero-value cards and where refs point.

Read: game/engine.go (runCardTriggers — how CardRefs are built and resolved;
collectAllCards / collectBoardCards), game/state.go (getCard, CardRef),
game/card.go (hook guards), game/stall_helpers_test.go.

Task:
1. Create game/stall_phase5_test.go. TestStallPhase5_ScanHand: replay the
   stored-log fixture (Phase 0) to completion. After EACH play_hand, walk
   both players' Hands/Board/Discard and collect any CardInstance with
   Key=="" — report (via t.Fatalf if found, so it's a real assertion) the
   first turn where one appears, its ID, and how it entered (was it an
   unmatched hand_order slot? a draw from a corrupted deck?).
   Assert: NO zero-value cards ever appear in hand/board across the replay.
   (This fails if the fixture itself produced them — the fixture is the
   server-shaped repro, so a fail here = the bug.)
2. TestStallPhase5_RefResolution: mid-replay (turn 5), before a play_hand,
   snapshot the player's hand; simulate processEvent's ref building — for
   each played CardRef, resolve via getCard and assert non-nil + Key match.
   If any ref resolves nil during the stored-log replay, capture the ref and
   the card it SHOULD have pointed to.
3. If both pass (no zero cards, refs resolve), the hook guard is not being
   tripped by shape — look for the OTHER nil path: runCardTriggers' seenTypes/
   ghost ordering, or a Detail/seq that makes the event type not match
   EventCardPlayed. Report what you find; do NOT fix.

Files to write (ONLY): game/stall_phase5_test.go. No helper/engine edits.
No commit.

Success criteria (show command+output):
- `go test ./game/ -run 'TestStallPhase5' -v` per-test pass/fail.
- If zero-value cards are found: quote the first occurrence (turn, player,
  ID, how it entered).
- If refs resolve and no zero cards but score still 0: report the first
  point score stops growing (turn number) and the last scoring play before it.
- `go build ./...`, `go vet ./game/` clean.

Exit report: which nil path (zero-value cards / unresolvable ref / event-type
mismatch / ghost ordering) is PROVEN, with the evidence; if none proven, list
what was eliminated; git status --short.
```

**Decision tree.** Zero-value cards found → root cause = reorder/mismatch
creating Key=="" slots; the stall is caused by hook guards. Goes straight to
Fix phase (engine reorder or CardRef resolution). Refs unresolvable → CardRef
indexing bug (board index vs hand index). Neither → suspicion moves to Phase 6
(ghost/discard ordering) or Phase 7/8 (design: mod dead cards / policy).

---

## Phase 6 — Discard + ghost + salvager internal order (simplification guard)

**Goal.** Not strictly the stall — validates that the new 2-event internal
order (discard → reorder → play) fires the discard-triggered chain
(ghost registration, salvager draw) correctly, because the simplification
changed the order and any regression here would surface as another stall.

**Worker prompt.**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2.
Context: play_hand now carries discard_indices (pre-reorder), hand_order
(reorder), hand_indices (play). handlePlayHand order: discard → reorder →
play. Events: EventDiscard, EventCardPlayed are engine-internal; ghosts
register on EventDiscard; salvager draws on EventDiscard. Verify the chain
fires in the right order with a real deck.

Read: game/engine.go (handlePlayHand full body — order of discard/reorder/play
and the anim events), game/ghost.go, game/card.go (salvager hook), game/state.go
(DiscardHandCard), game/stall_helpers_test.go.

Task:
1. Create game/stall_phase6_test.go. TestStallPhase6_DiscardThenReorder:
   NewGameWithDeck(deckEconomy(), seed), game_start. play_hand with
   discard_indices=[1], hand_order = reordered full hand (swap two held IDs),
   hand_indices = [0] (play first card). Assert: (i) discarded card left the
   hand AND is in Discard; (ii) the two swapped held cards actually swapped
   positions post-hand; (iii) the played card scored; (iv) hand length ==
   pre − (1 discard + 1 played).
2. TestStallPhase6_SalvagerChain: same but ensure a salvager is in one hand;
   play_hand with a discard; assert hand DREW 1 (hand grew by draw − discard)
   via the salvager hook — proves discard-triggered hooks fire inside play_hand.
3. TestStallPhase6_GhostOnDiscard: discard a card while a ghost exists (see
   game/ghost.go test helpers for creating one); assert ghost fired once and
   expired. Guards ghost mechanics under the new order.

Files to write (ONLY): game/stall_phase6_test.go. No helper/engine edits.
No commit.

Success criteria (show command+output):
- `go test ./game/ -run 'TestStallPhase6' -v` per-test pass/fail.
- `go build ./...`, `go vet ./game/` clean.

Exit report: per-test pass/fail; if any fails, quote the state summary at the
failing point (state.Summary()); git status --short.
```

**Decision tree.** All green → simplification's internal chain is sound; stall
is not here. Any red → regression within the new order; stops before the
policy phases.

---

## Phase 7 — Mod dead-card turn + modifiers preset play-through

**Goal.** Determine whether `starter_modifiers` can EVER reach 20 (or game
over), or whether mod cards (hook-less, score 0) make it a structural
no-win deck — a design/preset bug rather than engine.

**Worker prompt.**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2.
Context: mod_plus1/mod_delete/mod_copy/mod_reroll exist in card_data.json
(tui/carddb/card_data.json) with score 0 and NO RegisterAction hook in
game/card.go. They are included in starter_modifiers (composition in
api/server.go) and thus dealt into the play deck where they score nothing.
If the deck can't reach ScoreThreshold 20, the game can only stall.

Read: api/server.go (starter_modifiers composition — get EXACT counts),
game/card.go (confirm no hooks for mod_*), game/stall_helpers_test.go,
game/config.go.

Task:
1. Create game/stall_phase7_test.go. TestStallPhase7_ModCardPlays:
   hand containing a mod_plus1 (build deck with several); play it alone via
   play_hand. Assert: card left the hand, score unchanged, no error, game
   continues (phase still executing). Document observed behavior.
2. TestStallPhase7_ModifiersPlaythrough: deckModifiers() + moverEvent for up
   to 60 turns. Assert game_over IS reached. Run it and report the outcome:
   does it stall? at what turn? what score? (Expected: it stalls 0/0 — the
   FINDING.)
3. TestStallPhase7_ScoringPotential: hand-score the whole modifiers deck
   (sum of card.Score() across 52 cards) minus mod cards, and report whether
   total buildable score can reach 20 in a plausible curve (state your
   assumption: e.g. 16 knights + 12 farmers = potential). Comment your math
   in the test. If max theoretical score < 20, that's a hard design bug.

Files to write (ONLY): game/stall_phase7_test.go. No helper/engine edits.
No commit.

Success criteria (show command+output):
- `go test ./game/ -run 'TestStallPhase7' -v` per-test pass/fail + numbers.
- Exact starter_modifiers composition quoted with api/server.go line refs.
- Explicit statement of whether the deck can theoretically reach 20.
- `go build ./...`, `go vet ./game/` clean.

Exit report: the playthrough outcome (stall turn + score, or game over); the
scoring-potential math and its conclusion; quote card_data.json score values
for mod_*; git status --short.
```

**Decision tree.** Modifiers cannot reach 20 (design bug) → the stall's second
half follows from deck composition, and the fix is composition OR game-over
policy — routed to Phase 8's decision, not engine surgery. Modifiers CAN reach
20 in theory → the stall is emergent play strategy (mover plays mods instead
of scoring cards); fix may be mover/strategy or policy.

---

## Phase 8 — Deck-exhaustion / pass-forever policy

**Goal.** Decide what game-over rule protects against endless play when both
hands are empty or scoring stalls. Turns 41+ at the server strongly imply two
empty/zero-scoring hands passing forever. This phase is a RULES decision,
delegated for evidence, decided by the supervisor+user.

**Worker prompt.**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2.
Context: engine has ScoreThreshold 20 win; NO deck-exhaustion win and NO
max-turn cap. Games can spin forever (observed turn 41–61). The fix is a
policy choice: e.g. (a) deck exhausted → highest score wins / draw,
(b) max turns → highest score wins, (c) both hands empty × N consecutive
passes → game over. Your job: quantify the need and propose, NOT implement.

Read: game/config.go (current fields), game/state.go (draw/win logic), game/
engine.go handleTurnEnd/handlePlayHand end-of-turn (draw 3 FROM WHAT? deck or
discard reshuffle? — this determines whether decks CAN exhaust), store/*.go
(only if an existing "winner" field must persist), api/server.go (Response State
shape — winner field already there?).

Task:
1. Create game/stall_phase8_test.go, TestStallPhase8_DeckExhaustion: play
   moverEvent turns with deckEconomy until DrawPerTurn can no longer be
   satisfied; record the turn where a player would draw fewer than 3, and
   whether the engine reshuffles discard into deck (find the reshuffle path;
   if it reshuffles, decks can NOT exhaust — report that). Assert current
   behavior honestly (no judgment baked in; just record).
2. TestStallPhase8_PassForever: after both hands empty, post empty
   play_hand (hand_indices: []) 50 times; assert the engine happily spins
   with phase executing, scores frozen. This documents the gap.
3. Write the outcome as a PROPOSAL (in test comments + exit report, not code):
   pick one policy from (a)/(b)/(c) with a one-line rationale and cite the
   numbers from tests 1–2. Mark it clearly as a proposal awaiting
   supervisor/user sign-off.

Files to write (ONLY): game/stall_phase8_test.go. No helper/engine edits.
No commit. Do NOT implement any policy.

Success criteria (show command+output):
- `go test ./game/ -run 'TestStallPhase8' -v` per-test pass/fail + numbers.
- Explicit statement: can the deck exhaust? (reshuffle exists or not — quote
  the code line.)
- A single-sentence policy proposal with rationale.
- `go build ./...`, `go vet ./game/` clean.

Exit report: exhaustion capacity + the pass-forever evidence (turn where it
spins); the policy proposal (one line); git status --short.
```

**Decision tree (supervisor + user).** If Phase 7 proved mods can't reach 20 OR
decks can't exhaust AND passes spin forever → a game-over policy is REQUIRED for
completeness regardless of the engine bug; the Fix phase implements engine bug
fix + (approved) policy together. If decks can't exhaust AND scores do grow
normally, policy is a nice-to-have; primary fix stays the engine bug from
Phases 2–5.

---

## Phase 9 — Fix + regression (supervisor- or single-worker-executed)

**Goal.** Implement the minimal fix proven by Phases 0–8, then grow the repro
back up the ladder: green single-turn → green 60-turn → green stored-log →
green harness e2e.

**Worker prompt (assign only after Phases 0–8 exit reports are read and the
cause is proven; a fresh worker gets cause + repro tests).**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2.
You are fixing a proven engine/policy bug. The MINIMAL repro (test name) is:
<supervisor fills> — it fails with: <numbers>. Root cause established:
<one paragraph from supervisor>. Of the policy options, user approved:
<proposal (if any)>.

Task:
1. Read the failing test + the code path it touches (engine.go handlePlayHand /
   runCardTriggers / state.go / card.go — as established).
2. Implement the SMALLEST fix that makes the repro green WITHOUT changing
   public API shape (game_start / play_hand remain the only posted events).
   Keep the internal order discard → reorder → play.
3. Run the fixed rung's test, then EACH prior red rung's test in order
   (stored-log, single-event, order-shape, zero-slot, playthrough, policy).
   Every one must now PASS.
4. Do NOT delete stall_phase*.go tests — they become permanent regression
   tests (rename to stable names like TestDeck_EconomyReachesGameOver if
   supervisor asks). Keep assertion quality high.
5. Full gate: go build ./... && go vet ./... && go test ./... (ALL packages,
   incl. tui/harness WITHOUT probe_test.go — remove it or `git rm` last).
   Then run `go test ./tui/harness/ -run TestPlayLoop -count=3` twice and
   report both runs' outcomes; the shop-wait 90s vs 30s question will be
   answered by whether hits land in <30s (if yes, proposal: tighten timeout
   to 30s for CI speed).
6. Report: the diff (files+summary), each test before/after, gate output tail,
   and a 3-line explanation of the root cause in plain words.

Files you MAY edit: game/engine.go, game/state.go, game/card.go, game/config.go
(only if policy approved), the stall_phase*_test.go files (rename/keep), and
api/server.go ONLY if the fix must touch preset composition (justify). Do NOT
edit TUI panels, store schema, or CONTRACT.md unless the change alters the
client-visible contract (then update tui/CONTRACT.md to match). No probe_test.go
in the final tree.

Success criteria (ALL):
- The proven repro test passes.
- All prior red rung tests pass.
- go build ./... && go vet ./... && go test ./... green (tui/harness included).
- TestPlayLoop -count=3 green twice.
- git diff shows ONLY intended files; git status clean of probe_test.go.

Exit report: cause (3 lines), fix (files+lines), gate output, harness runs,
any CONTRACT.md delta, final git status.
```

**Decision tree.** Green → Phase 10. Red → supervisor re-reads the proven-cause
notes; if the fix ripples (API contract, config), stop and re-plan with the user
before queueing more workers.

---

## Phase 10 — Cleanup, docs, commit, final summary

**Goal.** Land the fix with a clean tree, a stable regression suite, sync'd
contract, and a summary the user can read.

**Worker prompt.**

```
You are a coding agent in /Users/phil/cardgame/cardgame-tui-playloop/v2,
branch tui/completion-bugfixes. The stall is fixed and all gates are green
(you verified in Phase 9). Final hygiene pass:

Task:
1. Confirm no tui/harness/probe_test.go exists (`git status`, `ls`). If it
   does, git rm it. Also drop stale scratch files if any.
2. gofmt -l . across the repo; fix any formatting (gofmt -w).
3. Update tui/CONTRACT.md if the Phase 9 fix changed the client-visible
   event/endpoint contract (read the diff first; only edit — justify — if
   reality diverges from the doc).
4. Read STALL_TEST_PLAN.md (this file). Under each phase, annotate the
   actual outcome (red/green + cause) in one line so the plan doubles as a
   postmortem. Keep the guide structure intact.
5. Full gate: go build ./... && go vet ./... && go test ./... (tui/harness
   included, probe file absent).
6. Commit with the repo's message style (check git log for convention, one or
   two lines). Message draft: "fix: economy/modifiers stall — <cause one-liner>;
   add deck-level stall regression suite; pan 2-event contract in CONTRACT.md".
   Run the commit. Do NOT push.
7. Final summary to user (500 words max): what stalled, the root cause, the
   fix, the two-event simplification status, the new regression tests, API
   surface notes (quickstart {enemy,deck}, /api/local/decks,
   /api/quickstart/resume), knight-hook note, and the DeckRemaining display
   bug (RebuildDeckFromDiscard missing DeckRemaining reset — flagged, not
   fixed). NOTE: git identity may be unconfigured — if commit fails on
   identity, report the error instead of fabricating; the supervisor will let
   you set user.name/email if the user approves.

Files you MAY edit: any (cleanup), but every edit must be justified in the
exit report. Do NOT change engine behavior.

Success criteria (ALL):
- `git status --short` shows zero untracked probe/scratch files.
- gofmt -l . is empty.
- go build/vet/test all green, harness included.
- One commit exists with the summary message; HEAD is clean.
- STALL_TEST_PLAN.md annotated per-phase.

Exit report: commit hash + message, file list in the commit, gate output tail,
the annotated plan summary, the user-facing summary text.
```

---

## Supervision cheat-sheet (for the supervisor LLM)

- **Dispatch order (sequential)**: P0 → P1 → P2 → P3 → P4 → P5 → P6 → P7 → P8 →
  P9 → P10. Skip-ahead rule: after P2's "JACKPOT" (single stored event red), go
  P3 (floats) → P4 (order) → P5 (slots) in order — the red one is the fix target.
  After P7 "mods cannot reach 20", still do P8 before deciding policy.
- **Red = data, not failure.** A repro test that fails with the stall signature
  is the phase's SUCCESS. Only a *mis-asserting* test (fails for no reason, or
  green control failing) is a worker failure → re-dispatch that phase with notes.
- **Contradiction rule**: if a later phase's green output contradicts an earlier
  red (e.g., P4 shape-B 60-turn green vs P0 stored-log red), stop the ladder and
  re-run BOTH against the same fixture — the fixtures drifted; restore stability
  before proceeding.
- **Never two mutating workers at once.** Only reads/analysis parallelize.
- **Never commit mid-ladder.** All phases end uncommitted; P9/P10 own commits.
- **User decisions needed at**: Phase 8 (game-over policy) and Phase 10 (git
  identity). Everything else a competent worker can run autonomously.

## Definition of done (whole effort)

1. A `game/` unit test reproduces the stall at minimal inputs (from the ladder).
2. Root cause proven (zero-slot / CardRef / policy), fix minimal and porcelain.
3. All ladder tests green as permanent regression suite; deck-level economy
   replay (P0 stored-log + green control) committed.
4. `go build ./... && go vet ./... && go test ./...` green; harness green
   (TestPlayLoop ×3 twice); no probe file in tree.
5. CONTRACT.md in sync; STALL_TEST_PLAN.md annotated as postmortem; commit landed.