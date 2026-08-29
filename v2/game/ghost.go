package game

// GhostSystem handles persistent card effects that outlive the card instance.
// When a card with Duration > 0 is discarded/played, it registers a GhostEntry
// that fires its handler on matching events for TurnsLeft turns.
//
// Design: pure functions on GameState, no global state. Easy to test in isolation.

// GhostEntry is a lingering card effect that persists after the card is discarded.
// Registered when a card with duration > 0 is played/discarded. Fires its handler
// each time the matching event type fires, for TurnsLeft turns.
type GhostEntry struct {
	CardKey   string    `json:"card_key"`
	Player    int       `json:"player"`
	EventType GameEvent `json:"event_type"`
	TurnsLeft int       `json:"turns_left"`
}

// RegisterGhost adds a ghost effect for a card that was played/discarded.
// Called when a card with Duration > 0 leaves play (goes to discard).
func RegisterGhost(gs *GameState, cardKey string, player int, duration int, eventType GameEvent) {
	gs.Ghosts = append(gs.Ghosts, GhostEntry{
		CardKey:   cardKey,
		Player:    player,
		EventType: eventType,
		TurnsLeft: duration,
	})
}

// ProcessGhosts runs all active ghosts that match the given event.
// Returns animation events produced by ghost handlers.
func ProcessGhosts(gs *GameState, ev Event) []Event {
	var anims []Event
	for _, ghost := range gs.Ghosts {
		if ghost.EventType != ev.Type {
			continue
		}
		// Create a fake CardRef - the handler won't need getCard(self)
		// since the ghost registration already guarantees the card key.
		ref := CardRef{Player: ghost.Player, Index: -1, InHand: false}
		action := getCardAction(ghost.CardKey, ev, gs, ref)
		if action != nil {
			newAnims, emitted := applyAction(gs, action)
			anims = append(anims, newAnims...)
			anims = append(anims, emitted...)
		}
	}
	return anims
}

// TickGhosts decrements TurnsLeft on all ghosts and removes expired ones.
// Returns animation events for expired ghosts. Called at turn end.
func TickGhosts(gs *GameState) []Event {
	var anims []Event
	newGhosts := make([]GhostEntry, 0, len(gs.Ghosts))
	for _, ghost := range gs.Ghosts {
		ghost.TurnsLeft--
		if ghost.TurnsLeft > 0 {
			newGhosts = append(newGhosts, ghost)
		} else {
			anims = append(anims, Event{
				Type:    "ghost_expired",
				Player:  ghost.Player,
				Detail:  ghost.CardKey + " ghost expired",
				Payload: map[string]any{"card_key": ghost.CardKey},
			})
		}
	}
	gs.Ghosts = newGhosts
	return anims
}
