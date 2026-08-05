package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/phil/cardgame/v2/api"
	"github.com/phil/cardgame/v2/game"
	"github.com/phil/cardgame/v2/store"
)

func main() {
	// Load card definitions
	if err := game.LoadCards("card_data.json"); err != nil {
		log.Fatalf("load cards: %v", err)
	}
	log.Printf("loaded %d card templates", len(game.AllTemplates()))

	// Choose store backend
	var st store.Store

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL != "" {
		pgStore, err := store.NewPostgresStore(context.Background(), dbURL)
		if err != nil {
			log.Fatalf("postgres: %v", err)
		}
		defer func() { _ = pgStore.Close() }()
		st = pgStore
		log.Println("using postgres store")
	} else {
		st = store.NewMemoryStore()
		log.Println("using memory store (set DATABASE_URL for postgres)")
	}

	// Start HTTP server
	srv := api.NewServer(st)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("listening on :%s", port)
	if err := http.ListenAndServe(":"+port, srv); err != nil {
		log.Fatalf("server: %v", err)
	}
}