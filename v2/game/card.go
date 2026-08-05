package game

import (
	"encoding/json"
	"fmt"
	"os"
)

// CardTemplate is the static definition of a card type.
// Loaded once from card_data.json. Never modified at runtime.
type CardTemplate struct {
	Key         string   `json:"-"`
	Name        string   `json:"name"`
	Attack      int      `json:"attack"`
	Cost        int      `json:"cost"`
	Duration    int      `json:"duration"`
	Effects     []string `json:"effects"`
	Description string   `json:"description"`
}

// CardInstance is a specific card in play.
// References a template and carries mutable runtime state.
type CardInstance struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Duration  int    `json:"duration"`
	TmpAttack int    `json:"tmp_attack"`
	Color     string `json:"color"`
}

// Attack returns total attack (base + temp).
func (ci CardInstance) Attack() int {
	t := registry[ci.Key]
	if t == nil {
		return ci.TmpAttack
	}
	return t.Attack + ci.TmpAttack
}

// Name returns the display name.
func (ci CardInstance) Name() string {
	t := registry[ci.Key]
	if t == nil {
		return ci.Key
	}
	return t.Name
}

// CardEffects returns the template's effect names.
func (ci CardInstance) CardEffects() []string {
	t := registry[ci.Key]
	if t == nil {
		return nil
	}
	return t.Effects
}

// CardRef is a lightweight reference to a card on the board.
type CardRef struct {
	Player int
	Index  int
}

// registry holds all loaded card templates.
// Loaded once at startup. Never modified after that.
var registry = make(map[string]*CardTemplate)
var registryLoaded bool

// LoadCards loads card templates from a JSON file.
// Panics if called more than once — cards are immutable after loading.
func LoadCards(path string) error {
	if registryLoaded {
		panic("LoadCards called twice — cards are immutable after loading")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read card data: %w", err)
	}

	var raw map[string]struct {
		Name        string   `json:"name"`
		Attack      int      `json:"attack"`
		Cost        int      `json:"cost"`
		Duration    int      `json:"duration"`
		Effects     []string `json:"effects"`
		Description string   `json:"description"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parse card data: %w", err)
	}

	for key, tmpl := range raw {
		registry[key] = &CardTemplate{
			Key:         key,
			Name:        tmpl.Name,
			Attack:      tmpl.Attack,
			Cost:        tmpl.Cost,
			Duration:    tmpl.Duration,
			Effects:     tmpl.Effects,
			Description: tmpl.Description,
		}
	}

	registryLoaded = true
	return nil
}

// GetTemplate returns the template for a card key.
func GetTemplate(key string) *CardTemplate {
	return registry[key]
}

// MustLoadCards is LoadCards but panics on error. For tests.
func MustLoadCards(path string) {
	if err := LoadCards(path); err != nil {
		panic(err)
	}
}

// AllTemplates returns a copy of all loaded card templates.
func AllTemplates() map[string]*CardTemplate {
	out := make(map[string]*CardTemplate, len(registry))
	for k, v := range registry {
		out[k] = v
	}
	return out
}