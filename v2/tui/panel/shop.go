// Package panel holds the behavioral core of the v2 TUI.
package panel

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/ui"
)

// ShopActionType is a sentinel for shop actions (service/contact purchase).
const ShopActionType = "shop_action"

// Mode constants for the two Shop sections.
const (
	ShopModeServices = iota
	ShopModeContacts
)

// Shop is the merchant visit screen — a full-screen List of services,
// contacts, and packs. It owns merchant domain state (visit, coins,
// contacts, collection); the List owns navigation.
type Shop struct {
	visit      *api.MerchantVisit
	contacts   []string
	coins      int
	collection map[string]int
	mode       int // ShopModeServices | ShopModeContacts
	list       *List
	loaded     bool
	err        string
	toast      string
}

// compile-time check: Shop is a first-class Screen, not a keyboard leaf.
var _ Screen = (*Shop)(nil)

// NewShop creates the shop screen.
func NewShop() *Shop {
	return &Shop{list: NewList(nil)}
}

func (s *Shop) SetVisit(visit *api.MerchantVisit, contacts []string, coins int, collection map[string]int, err string) {
	s.visit = visit
	s.contacts = contacts
	s.coins = coins
	s.collection = collection
	s.loaded = true
	s.err = err
	s.mode = ShopModeServices
	s.toast = ""
	s.rebuildList()
}

func (s *Shop) SetToast(msg string) { s.toast = msg }

// Mode exposes the active section (tests + App help).
func (s *Shop) Mode() int { return s.mode }

// categoryItems build the flat List rows for the active mode.
func (s *Shop) buildItems() []ListItem {
	var items []ListItem

	// Mode 0: services + pack rows under a Services header.
	if s.visit != nil && s.mode == ShopModeServices {
		for i := range s.visit.Services {
			svc := s.visit.Services[i]
			if svc.Type == "buy_pack" {
				items = append(items, packItem{svc: svc, index: i})
			} else {
				items = append(items, serviceItem{svc: svc, index: i})
			}
		}
	}

	// Mode 1: owned then available contacts.
	if s.mode == ShopModeContacts {
		ownedSet := make(map[string]bool, len(s.contacts))
		for _, id := range s.contacts {
			ownedSet[id] = true
			items = append(items, contactItem{id: id, name: contactName(id), owned: true})
		}
		for _, c := range contactCatalog {
			if ownedSet[c.ID] {
				continue
			}
			if !checkReq(c.Requires, s.contacts) {
				continue
			}
			items = append(items, contactItem{
				id:    c.ID,
				name:  c.Name,
				cost:  c.Cost,
				req:   c.Requires,
				coins: s.coins,
			})
		}
	}
	return items
}

func (s *Shop) rebuildList() { s.list.SetItems(s.buildItems()) }

// exitShopAction builds the shared back action for the Shop.
func exitShopAction() *api.Action {
	return &api.Action{Type: ShopActionType, Payload: map[string]any{"action_type": "exit_shop"}}
}

// HandleKey delegates to the List, then translates the action. q is the
// consumer-owned exit key (Task 05 split); esc belongs to the List — it
// collapses an open section, then fires the focused item's BackKey.OnExit
// at the root, so esc reads as back everywhere.
func (s *Shop) HandleKey(g *api.GameState, k string) *api.Action {
	if !s.loaded {
		return nil
	}
	if s.err != "" {
		if k == "q" || k == "esc" {
			return exitShopAction()
		}
		return nil
	}
	if k == "q" {
		return exitShopAction()
	}
	if k == "c" || (k == "esc" && s.mode == ShopModeContacts) {
		s.mode = 1 - s.mode
		s.rebuildList()
		return nil
	}
	return s.list.HandleKey(k)
}

func (s *Shop) View(g *api.GameState, w, h int) string {
	if !s.loaded {
		return center("loading merchant…", w)
	}
	if s.err != "" {
		return center("error: "+s.err+"\n\npress q to exit", w)
	}
	if s.visit == nil {
		return center("no merchant visit", w)
	}

	var lines []string

	// Merchant header
	typeStyle := merchantStyle(string(s.visit.Type))
	header := typeStyle.Render("🏪 " + s.visit.Name + " (" + string(s.visit.Type) + ")")
	dialogue := ui.Dim.Render("  \"" + s.visit.Dialogue + "\"")
	lines = append(lines, header, dialogue, "")

	// Section header
	section := "▾ Services"
	if s.mode == ShopModeContacts {
		section = "▾ Contacts"
	}
	lines = append(lines, ui.Head.Render(section), "")

	// List body
	body := s.list.View(w, ui.FocusHead, ui.Dim)
	lines = append(lines, body)

	// Coins + collection
	coinStyle := ui.Success.Bold(true)
	coinsLine := coinStyle.Render("  Your Coins: ") + coinStyle.Render(itoa(s.coins)+"💰")
	collLine := ui.Dim.Render("  Collection: ") + ui.Dim.Render(formatCardMap(s.collection))
	lines = append(lines, "", coinsLine, collLine)

	if s.toast != "" {
		lines = append(lines, "", ui.Warning.Render("  "+s.toast))
	}

	help := "↑↓ navigate  enter buy/select  → expand  ← collapse  c toggle  q exit"
	lines = append(lines, "", ui.Dim.Render("  "+help))

	all := join(lines, "\n")

	// Scroll to keep list cursor in view
	if h > 0 {
		ls := splitLines(all)
		// cursor sits at: header(3) + section(2) + cursor + footer(4+)
		cursorLine := 5 + s.list.Sel()
		if len(ls) > h {
			off := max(0, min(cursorLine-h+1, len(ls)-h))
			all = join(ls[off:off+h], "\n")
		} else {
			all = join(ls, "\n")
		}
	}

	// Truncate wide lines
	var out []string
	for _, line := range splitLines(all) {
		out = append(out, lipgloss.NewStyle().Width(w).Render(line))
	}
	return join(out, "\n")
}

// serviceItem is a buyable merchant service.
type serviceItem struct {
	svc   api.MerchantService
	index int
}

func (s serviceItem) Header() string { return string(s.svc.Type) + " — " + itoa(s.svc.Cost) + "💰" }
func (s serviceItem) Content() string {
	if s.svc.Description != "" {
		return s.svc.Description
	}
	return ""
}
func (s serviceItem) OnSelect() *api.Action {
	return &api.Action{Type: ShopActionType, Payload: map[string]any{"action_type": "buy_service", "index": s.index}}
}
func (s serviceItem) OnExit() *api.Action { return exitShopAction() }

// packItem is a card pack, expandable to preview its contents.
type packItem struct {
	svc   api.MerchantService
	index int
}

func (p packItem) Header() string {
	packType := p.svc.PackType
	if packType == "" {
		packType = "mystery"
	}
	return packType + " pack — " + itoa(p.svc.Cost) + "💰"
}
func (p packItem) Content() string {
	var parts []string
	for _, k := range sortedKeys(getPackCards(p.svc.PackType)) {
		parts = append(parts, carddb.Icon(k)+" "+carddb.Name(k)+"×"+itoa(getPackCards(p.svc.PackType)[k]))
	}
	if len(parts) == 0 {
		return "Contents unknown"
	}
	return join(parts, "  ")
}
func (p packItem) OnSelect() *api.Action {
	return &api.Action{Type: ShopActionType, Payload: map[string]any{"action_type": "buy_service", "index": p.index}}
}
func (p packItem) OnExit() *api.Action { return exitShopAction() }

// contactItem is a merchant contact: owned or buyable.
type contactItem struct {
	id    string
	name  string
	cost  int
	req   []string
	owned bool
	coins int
}

func (c contactItem) Header() string {
	prefix := "○ "
	if c.owned {
		return "✓ " + c.name + " (owned)"
	}
	price := " " + itoa(c.cost) + "💰"
	if c.coins < c.cost {
		price = ui.Error.Render(" " + itoa(c.cost) + "💰")
	}
	s := prefix + c.name + price
	if len(c.req) > 0 {
		s += ui.Dim.Render(" [needs: " + strings.Join(c.req, ", ") + "]")
	}
	return s
}
func (c contactItem) Content() string { return "" }
func (c contactItem) OnSelect() *api.Action {
	if c.owned {
		return nil
	}
	return &api.Action{Type: ShopActionType, Payload: map[string]any{"action_type": "buy_contact", "contact_id": c.id}}
}
func (c contactItem) OnExit() *api.Action { return exitShopAction() }

// contactName resolves a contact ID to its display name.
func contactName(id string) string {
	for _, c := range contactCatalog {
		if c.ID == id {
			return c.Name
		}
	}
	return id
}

func checkReq(reqs, owned []string) bool {
	set := make(map[string]bool, len(owned))
	for _, o := range owned {
		set[o] = true
	}
	for _, r := range reqs {
		if !set[r] {
			return false
		}
	}
	return true
}

// contactCatalog is the immutable merchant contact catalog.
var contactCatalog = []api.MerchantContact{
	{ID: "contact_fence", Name: "Fence Connection", Cost: 200, Description: "The Fence visits twice as often.", Requires: []string{}, Effect: "merchant_weight:fence:2.0"},
	{ID: "contact_blesser", Name: "Blesser Connection", Cost: 200, Description: "The Blesser visits twice as often.", Requires: []string{}, Effect: "merchant_weight:blesser:2.0"},
	{ID: "contact_scavenger", Name: "Scavenger Connection", Cost: 150, Description: "The Scavenger visits twice as often.", Requires: []string{}, Effect: "merchant_weight:scavenger:2.0"},
	{ID: "discount_all", Name: "Merchant's Guild", Cost: 300, Description: "All merchant prices reduced by 20%.", Requires: []string{}, Effect: "discount:0.8"},
	{ID: "extra_service", Name: "Extended Wares", Cost: 250, Description: "Merchants offer one additional service.", Requires: []string{}, Effect: "extra_service:1"},
	{ID: "blessing_control", Name: "Guided Blessing", Cost: 300, Description: "Blesser lets you choose which card to bless.", Requires: []string{}, Effect: "blessing_control:true"},
}

// getPackCards mirrors the server's pack definitions.
func getPackCards(packType string) map[string]int {
	packs := map[string]map[string]int{
		"starter": {"farmer": 3, "knight": 2},
		"red":     {"knight": 3, "bandit": 2, "berserker": 1},
		"green":   {"farmer": 3, "druid": 2, "dryad": 1},
		"blue":    {"mage": 3, "scholar": 2, "crystal": 1},
	}
	if cards, ok := packs[packType]; ok {
		return cards
	}
	return map[string]int{}
}

func merchantStyle(t string) lipgloss.Style {
	switch t {
	case "peddler":
		return ui.Success.Bold(true)
	case "scavenger":
		return ui.Warning.Bold(true)
	case "blesser":
		return ui.Info.Bold(true)
	case "fence":
		return ui.Error.Bold(true)
	case "curio":
		return ui.FocusHead
	case "gambler":
		return ui.Dim
	default:
		return ui.Dim
	}
}