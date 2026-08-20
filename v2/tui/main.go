package main

import (
	"flag"
	"log"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	server := flag.String("server", "", "API base URL (default http://localhost:8080)")
	gameID := flag.String("game", "", "attach to an existing game instead of creating a new one")
	flag.Parse()

	loadCards()
	m := &Model{c: NewClient(*server), me: 0, bot: 1, gameID: *gameID, spectate: *gameID != ""}

	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		log.Fatal(err)
	}
}
