package game

// Event is an animation instruction produced by the engine.
// The UI reads these and plays the corresponding visual effect.
// Events are purely informational — they never affect game state.
type Event struct {
	Type   string `json:"type"`
	CardID string `json:"card_id"`
	Player int    `json:"player"`         // which player's side (0 or 1)
	Detail string `json:"detail,omitempty"`
}

// Event types the UI should understand.
const (
	EvtCardPlayed   = "card_played"
	EvtCardScored   = "card_scored"
	EvtCardShake    = "card_shake"
	EvtCardGlow     = "card_glow"
	EvtCardExpired  = "card_expired"
	EvtCardDrawn    = "card_drawn"
	EvtTurnStart    = "turn_start"
	EvtTurnEnd      = "turn_end"
	EvtGameOver     = "game_over"
	EvtAttackUpdate = "attack_update"
)