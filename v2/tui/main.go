package main

import (
	"flag"
	"log"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/app"
)

func main() {
	server := flag.String("server", "", "API base URL (default http://localhost:8080)")
	gameID := flag.String("game", "", "attach to an existing game instead of creating a new one")
	spectate := flag.Bool("spectate", false, "watch mode: auto-play both sides")
	shopDeck := flag.String("shop", "", "start in the merchant scene for this deck ID")
	pace := flag.Int("pace", 3, "bot acts every N polls (100ms each); raise for QA framing")
	flag.Parse()

	client := api.NewClient(*server)
	var a *app.App
	if *spectate || *gameID != "" {
		a = app.NewSpectator(client)
		if *gameID != "" {
			a.GameID = *gameID
		}
	} else {
		a = app.NewApp(client, 0)
	}
	a.SetBotPace(*pace)
	if *shopDeck != "" {
		a.StartInShop(*shopDeck)
	}

	if _, err := tea.NewProgram(a, tea.WithAltScreen()).Run(); err != nil {
		log.Fatal(err)
	}
}