// llm is a play-loop client for the v2 card game. It drives a game via the
// HTTP API, using a DecisionProvider to choose actions. The default provider
// is a deterministic stub (seeded random); real LLM providers can be plugged
// in by satisfying the DecisionProvider interface.
//
// Usage:
//
//	llm -game <gameID> -player 0 -seed 42              # stub (deterministic)
//	llm -game <gameID> -player 0 -provider claude       # Claude (needs ANTHROPIC_API_KEY)
//
// Decisions are logged to stdout as JSONL (one object per line).
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
)

func main() {
	var (
		base     = flag.String("base", "http://localhost:8080", "API base URL")
		gameID   = flag.String("game", "", "game ID to play")
		player   = flag.Int("player", 0, "which player to control (0 or 1)")
		provider = flag.String("provider", "stub", "decision provider: stub | claude")
		seed     = flag.Uint64("seed", 42, "RNG seed for the stub provider")
		maxT     = flag.Int("max-turns", 200, "safety cap on turns before giving up")
	)
	flag.Parse()

	if *gameID == "" {
		fmt.Fprintln(os.Stderr, "usage: llm -game <gameID> [-player 0|1] [-provider stub|claude]")
		flag.PrintDefaults()
		os.Exit(2)
	}

	c := NewClient(*base)

	var p DecisionProvider
	switch *provider {
	case "stub":
		p = NewStubProvider(*seed)
	case "claude":
		cp, err := NewClaudeProvider()
		if err != nil {
			log.Fatalf("claude provider: %v", err)
		}
		p = cp
	default:
		log.Fatalf("unknown provider %q (want stub|claude)", *provider)
	}

	if err := Play(context.Background(), c, *gameID, *player, p, os.Stdout, *maxT); err != nil {
		log.Fatalf("play loop: %v", err)
	}
}