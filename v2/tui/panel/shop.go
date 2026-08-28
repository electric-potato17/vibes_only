// Package panel holds the behavioral core of the v2 TUI.
package panel

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/ui"
	"github.com/phil/cardgame/v2/game"
)

// ShopActionType is a sentinel for shop actions (service/contact purchase).
// App intercepts these and calls the API.
const ShopActionType = "shop_action"

type ShopActionPayload struct {
	ActionType string // "buy_service" | "buy_contact" | "exit_shop"
	Index      int    // service index or contact index
	ContactID  string // for buy_contact
}

// Package-level styles (hoisted from render paths for reuse + zero allocations/frame)
var (
	// Merchant type → style map (bold variants of semantic colors)
	merchantStyles = map[string]lipgloss.Style{
		"peddler":   ui.Success.Bold(true),   // green
		"scavenger": ui.Warning.Bold(true),   // orange
		"blesser":   ui.Info.Bold(true),      // blue
		"fence":     ui.Error.Bold(true),     // red
		"curio":     ui.FocusHead,            // cyan (existing)
		"gambler":   ui.Dim,                  // dim (existing)
	}

	coinStyle  = ui.Success.Bold(true)  // green bold for coins
	toastStyle = ui.Warning              // orange for toast
	ownedStyle = ui.Success              // green for owned contacts
)

type ShopMode int

const (
	ShopModeServices    ShopMode = iota
	ShopModeContacts
	ShopModeScavenger
	ShopModeBlesser
)

type Shop struct {
	visit              *api.MerchantVisit
	contacts           []string
	coins              int
	collection         map[string]int
	cursor             int
	mode               ShopMode
	loaded             bool
	err                string
	toast              string
	availableContacts  []api.MerchantContact // cached available contacts

	// Scavenger state
	scavengerCards     []string            // 3 cards drawn from deck
	scavengerSellVals  map[string]int      // sell value for each card
	scavengerSelected  int                 // which card is selected (0-2)

	// Blesser state
	blesserCard        string              // card being blessed
	blesserModifier    string              // modifier being applied
	blesserPhase       int                 // animation phase (0=sparkles, 1=card, 2=modifier, 3=done)
	blesserAnimTime    int                 // frame counter for animation
}

func NewShop() *Shop {
	return &Shop{}
}

func (s *Shop) SetVisit(visit *api.MerchantVisit, contacts []string, coins int, collection map[string]int, err string) {
	s.visit = visit
	s.contacts = contacts
	s.coins = coins
	s.collection = collection
	s.loaded = true
	s.err = err
	s.cursor = 0
	s.mode = ShopModeServices
	s.toast = ""
	s.invalidateContactCache()
	s.scavengerCards = nil
	s.scavengerSellVals = nil
	s.scavengerSelected = -1
	s.blesserCard = ""
	s.blesserModifier = ""
	s.blesserPhase = 0
	s.blesserAnimTime = 0
}

func (s *Shop) SetToast(msg string) {
	s.toast = msg
}

func (s *Shop) invalidateContactCache() {
	s.availableContacts = nil
}

func (s *Shop) getAvailableContacts() []api.MerchantContact {
	if s.availableContacts != nil {
		return s.availableContacts
	}
	s.availableContacts = computeAvailableContacts(s.contacts)
	return s.availableContacts
}

func (s *Shop) HandleKey(g *api.GameState, k string) *api.Action {
	if !s.loaded {
		return nil
	}
	if s.err != "" {
		if k == "q" || k == "esc" {
			return &api.Action{Type: ShopActionType, Payload: map[string]any{"action_type": "exit_shop"}}
		}
		return nil
	}

	switch s.mode {
	case ShopModeServices:
		return s.handleServicesKeys(k)
	case ShopModeContacts:
		return s.handleContactsKeys(k)
	case ShopModeScavenger:
		return s.handleScavengerKeys(k)
	case ShopModeBlesser:
		return s.handleBlesserKeys(k)
	}
	return nil
}

func (s *Shop) handleServicesKeys(k string) *api.Action {
	svcCount := 0
	if s.visit != nil {
		svcCount = len(s.visit.Services)
	}

	switch k {
	case "up", "k":
		s.cursor--
	case "down", "j":
		s.cursor++
	case "c":
		s.mode = ShopModeContacts
		s.cursor = 0
		return nil
	case "b":
		// Street shop is a separate scene; the app owns the switch.
		return &api.Action{Type: ShopActionType, Payload: map[string]any{"action_type": "open_street_shop"}}
	case "enter", " ":
		if svcCount > 0 && s.cursor >= 0 && s.cursor < svcCount {
			svc := s.visit.Services[s.cursor]
			// Special handling for interactive services
			switch svc.Type {
			case api.ServiceSellFromDeck:
				s.enterScavengerMode()
				return nil
			case api.ServiceBlessCard:
				s.enterBlesserMode(svc)
				return nil
			default:
				return &api.Action{
					Type: ShopActionType,
					Payload: map[string]any{
						"action_type": "buy_service",
						"index":       s.cursor,
					},
				}
			}
		}
	case "q", "esc":
		return &api.Action{Type: ShopActionType, Payload: map[string]any{"action_type": "exit_shop"}}
	}

	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor >= svcCount {
		s.cursor = svcCount - 1
	}
	return nil
}

func (s *Shop) handleContactsKeys(k string) *api.Action {
	contactCount := len(s.contacts)
	available := s.getAvailableContacts()

	switch k {
	case "up", "k":
		s.cursor--
	case "down", "j":
		s.cursor++
	case "c", "esc":
		s.mode = ShopModeServices
		s.cursor = 0
		return nil
	case "enter", " ":
		if contactCount > 0 && s.cursor >= 0 && s.cursor < contactCount {
			contactID := s.contacts[s.cursor]
			return &api.Action{
				Type: ShopActionType,
				Payload: map[string]any{
					"action_type": "buy_contact",
					"contact_id":  contactID,
				},
			}
		}
		// If cursor is past owned contacts, show available to buy
		if s.cursor >= contactCount && s.cursor < contactCount+len(available) {
			idx := s.cursor - contactCount
			return &api.Action{
				Type: ShopActionType,
				Payload: map[string]any{
					"action_type": "buy_contact",
					"contact_id":  available[idx].ID,
				},
			}
		}
	case "q":
		return &api.Action{Type: ShopActionType, Payload: map[string]any{"action_type": "exit_shop"}}
	}

	maxCursor := contactCount + len(available) - 1
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor > maxCursor {
		s.cursor = maxCursor
	}
	return nil
}

// enterScavengerMode prepares the scavenger draw (draw 3 cards from deck)
func (s *Shop) enterScavengerMode() {
	s.mode = ShopModeScavenger
	s.cursor = 0
	s.scavengerSelected = -1
	s.scavengerCards = s.drawThreeFromDeck()
	s.scavengerSellVals = make(map[string]int)
	for _, card := range s.scavengerCards {
		s.scavengerSellVals[card] = cardSellValue(card)
	}
}

func (s *Shop) drawThreeFromDeck() []string {
	// Build deck cards list from visit (we don't have full deck here, use a representative pool)
	// In real implementation, this would come from the API
	// For now, use a pool based on the visit seed or collection
	pool := []string{
		"farmer", "farmer", "farmer", "knight", "knight",
		"red_ally", "salvager", "gardener", "veteran", "coach",
		"farmer_lord", "modifier_magnet",
	}
	// Deterministic shuffle based on visit seed
	if s.visit != nil {
		rng := game.NewXorShift64(s.visit.Seed + 1)
		shuffled := make([]string, len(pool))
		copy(shuffled, pool)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		pool = shuffled
	}
	if len(pool) > 3 {
		return pool[:3]
	}
	return pool
}

// enterBlesserMode prepares the blessing animation
func (s *Shop) enterBlesserMode(svc api.MerchantService) {
	s.mode = ShopModeBlesser
	s.cursor = 0
	s.blesserPhase = 0
	s.blesserAnimTime = 0
	// Pick a random card from collection to bless.
	// Keys sorted first — map iteration order would otherwise randomize
	// which card lands at the rng's chosen index.
	keys := make([]string, 0, len(s.collection))
	for k := range s.collection {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var cards []string
	for _, k := range keys {
		for i := 0; i < s.collection[k]; i++ {
			cards = append(cards, k)
		}
	}
	if len(cards) > 0 {
		rng := game.NewXorShift64(s.visit.Seed + 2)
		s.blesserCard = cards[rng.IntN(len(cards))]
	}
	// Pick modifier from bless pool
	if len(svc.BlessPool) > 0 {
		rng := game.NewXorShift64(s.visit.Seed + 3)
		s.blesserModifier = svc.BlessPool[rng.IntN(len(svc.BlessPool))]
	} else {
		s.blesserModifier = "mod_plus1"
	}
}

// handleScavengerKeys handles key input in scavenger mode
func (s *Shop) handleScavengerKeys(k string) *api.Action {
	switch k {
	case "left", "h":
		if s.scavengerSelected > 0 {
			s.scavengerSelected--
		}
	case "right", "l":
		if s.scavengerSelected < 2 {
			s.scavengerSelected++
		}
	case "up", "k", "down", "j":
		// Also allow up/down for selection
		if s.scavengerSelected < 0 {
			s.scavengerSelected = 0
		} else if s.scavengerSelected >= len(s.scavengerCards) {
			s.scavengerSelected = len(s.scavengerCards) - 1
		}
	case "enter", " ":
		if s.scavengerSelected >= 0 && s.scavengerSelected < len(s.scavengerCards) {
			// Find the service index for sell_from_deck
			svcIdx := s.findServiceIndex(api.ServiceSellFromDeck)
			return &api.Action{
				Type: ShopActionType,
				Payload: map[string]any{
					"action_type":       "buy_service",
					"index":             svcIdx,
					"scavenger_sell":    s.scavengerCards[s.scavengerSelected],
				},
			}
		}
	case "esc", "q":
		s.mode = ShopModeServices
		s.cursor = 0
		s.scavengerSelected = -1
		return nil
	}
	return nil
}

// handleBlesserKeys handles key input in blesser mode
func (s *Shop) handleBlesserKeys(k string) *api.Action {
	switch k {
	case "enter", " ", "esc", "q":
		// Advance animation phase or exit
		s.blesserPhase++
		if s.blesserPhase >= 4 {
			// Animation complete, execute service
			svcIdx := s.findServiceIndex(api.ServiceBlessCard)
			return &api.Action{
				Type: ShopActionType,
				Payload: map[string]any{
					"action_type": "buy_service",
					"index":       svcIdx,
				},
			}
		}
	}
	return nil
}

func (s *Shop) findServiceIndex(svcType api.MerchantServiceType) int {
	if s.visit == nil {
		return 0
	}
	for i, svc := range s.visit.Services {
		if svc.Type == svcType {
			return i
		}
	}
	return 0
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

	// Merchant header - use package-level style map
	typeStyle, ok := merchantStyles[string(s.visit.Type)]
	if !ok {
		typeStyle = ui.Dim
	}
	header := typeStyle.Render("🏪 " + s.visit.Name + " (" + string(s.visit.Type) + ")")
	dialogue := ui.Dim.Render("  \"" + s.visit.Dialogue + "\"")
	lines = append(lines, header, dialogue, "")

	switch s.mode {
	case ShopModeServices:
		lines = append(lines, s.renderServices()...)
	case ShopModeContacts:
		lines = append(lines, s.renderContacts()...)
	case ShopModeScavenger:
		lines = append(lines, s.renderScavenger()...)
	case ShopModeBlesser:
		lines = append(lines, s.renderBlesser()...)
	}

	// Coins + collection summary
	coinsLine := coinStyle.Render("  Your Coins: ") + coinStyle.Render(itoa(s.coins)+"💰")
	collLine := ui.Dim.Render("  Collection: ") + ui.Dim.Render(formatCollection(s.collection))
	lines = append(lines, "", coinsLine, collLine)

	if s.toast != "" {
		lines = append(lines, "", toastStyle.Render("  "+s.toast))
	}

	help := ""
	switch s.mode {
	case ShopModeServices:
		help = "↑↓ navigate  enter buy  b street shop  c contacts  q exit"
	case ShopModeContacts:
		help = "↑↓ navigate  enter buy  c/esc services  q exit"
	case ShopModeScavenger:
		// Contextual line already rendered inside the card list — no bottom help.
		help = ""
	case ShopModeBlesser:
		help = "enter/space continue  q skip"
	}
	if help != "" {
		lines = append(lines, "", ui.Dim.Render("  "+help))
	}

	// Wrap only overlong lines — ui.Wrap collapses whitespace via
	// strings.Fields, which would eat center()'s indentation.
	var out []string
	for _, ln := range lines {
		if lipgloss.Width(ln) <= w {
			out = append(out, ln)
			continue
		}
		out = append(out, ui.Wrap(ln, w)...)
	}
	return strings.Join(out, "\n")
}

func (s *Shop) renderServices() []string {
	var lines []string
	if s.visit == nil || len(s.visit.Services) == 0 {
		lines = append(lines, ui.Dim.Render("  No services available"))
		return lines
	}

	// Service type → icon and display name
	svcIcons := map[string]string{
		"buy_card":         "🎴",
		"buy_rare":         "✨",
		"sell_from_deck":   "🗑️",
		"bless_card":       "🔮",
		"buy_modifier":     "🧪",
		"buy_mystery":      "❓",
		"buy_pack":         "📦",
	}
	svcNames := map[string]string{
		"buy_card":         "Buy Card",
		"buy_rare":         "Buy Rare",
		"sell_from_deck":   "Scavenger",
		"bless_card":       "Bless Card",
		"buy_modifier":     "Buy Modifier",
		"buy_mystery":      "Mystery Card",
		"buy_pack":         "Buy Pack",
	}

	// Service type → border color (like v1's service card borders)
	svcColors := map[string]lipgloss.Style{
		"buy_card":         ui.Success,   // green
		"buy_rare":         lipgloss.NewStyle().Foreground(lipgloss.Color("13")),   // purple
		"sell_from_deck":   ui.Warning,   // orange
		"bless_card":       ui.Info,      // blue
		"buy_modifier":     lipgloss.NewStyle().Foreground(lipgloss.Color("13")),   // purple
		"buy_mystery":      lipgloss.NewStyle().Foreground(lipgloss.Color("214")),  // orange
		"buy_pack":         lipgloss.NewStyle().Foreground(lipgloss.Color("46")),   // green
	}

	lines = append(lines, ui.FocusHead.Render("  Services:"))

	// Column widths so names and prices align across rows.
	nameW, costW := 0, 0
	type svcRow struct{ icon, name string; cost int; desc string }
	rows := make([]svcRow, 0, len(s.visit.Services))
	for _, svc := range s.visit.Services {
		icon := svcIcons[string(svc.Type)]
		name := svcNames[string(svc.Type)]
		if svc.Type == api.ServiceBuyPack && svc.PackType != "" {
			name = svc.PackType + " Pack"
		}
		rows = append(rows, svcRow{icon: icon, name: name, cost: svc.Cost, desc: svc.Description})
		if w := lipgloss.Width(name); w > nameW {
			nameW = w
		}
		if w := len(fmt.Sprintf("%d", svc.Cost)); w > costW {
			costW = w
		}
	}

	for i, row := range rows {
		prefix := "  "
		style := ui.Dim
		if i == s.cursor {
			prefix = "▶ "
			style = ui.FocusHead
		}

		coloredIcon := svcColors[string(s.visit.Services[i].Type)].Render(row.icon)
		name := padTo(row.name, nameW)
		cost := fmt.Sprintf("%*d", costW, row.cost)

		line := style.Render(fmt.Sprintf("%s%s %s  — %s💰  %s",
			prefix, coloredIcon, name, cost, ui.Dim.Render(row.desc)))
		lines = append(lines, line)
	}
	return lines
}

// padTo right-pads s with spaces so its visible width reaches w.
func padTo(s string, w int) string {
	if gap := w - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return s
}

func (s *Shop) renderContacts() []string {
	var lines []string
	catalog := getContactCatalog()
	owned := s.contacts
	available := s.getAvailableContacts()

	lines = append(lines, ui.FocusHead.Render("  Contacts:"))

	// Owned contacts first
	for i, cid := range owned {
		prefix := "  "
		style := ownedStyle
		if i == s.cursor {
			prefix = "▶ "
			style = ui.FocusHead
		}
		contact := findContact(catalog, cid)
		name := contact.Name
		if contact == nil {
			name = cid
		}
		line := style.Render(prefix + "✓ " + name + " (owned)")
		lines = append(lines, line)
		if i == s.cursor && contact != nil && contact.Description != "" {
			lines = append(lines, ui.Dim.Render("      "+contact.Description))
		}
	}

	// Available contacts
	costW := 0
	for _, contact := range available {
		if w := len(itoa(contact.Cost)); w > costW {
			costW = w
		}
	}
	for i, contact := range available {
		idx := len(owned) + i
		prefix := "  "
		style := ui.Dim
		if idx == s.cursor {
			prefix = "▶ "
			style = ui.FocusHead
		}
		afford := ""
		if s.coins >= contact.Cost {
			afford = ui.Success.Render(fmt.Sprintf(" %*d💰", costW, contact.Cost))
		} else {
			afford = ui.Error.Render(fmt.Sprintf(" %*d💰", costW, contact.Cost))
		}
		req := ""
		if len(contact.Requires) > 0 {
			met := true
			for _, r := range contact.Requires {
				found := false
				for _, o := range owned {
					if o == r {
						found = true
						break
					}
				}
				if !found {
					met = false
					break
				}
			}
			if !met {
				req = ui.Error.Render(" [needs: " + strings.Join(contact.Requires, ", ") + "]")
			} else {
				req = ui.Dim.Render(" [req met]")
			}
		}
		line := style.Render(prefix+"○ "+contact.Name) + afford + req
		lines = append(lines, line)
		if idx == s.cursor && contact.Description != "" {
			lines = append(lines, ui.Dim.Render("      "+contact.Description))
		}
	}

	if len(owned) == 0 && len(available) == 0 {
		lines = append(lines, ui.Dim.Render("  No contacts available"))
	}
	return lines
}

// contactCatalog is the immutable contact catalog (package-level, allocated once)
var contactCatalog = []api.MerchantContact{
	{ID: "contact_fence", Name: "Fence Connection", Cost: 200, Description: "The Fence visits twice as often.", Requires: []string{}, Effect: "merchant_weight:fence:2.0"},
	{ID: "contact_blesser", Name: "Blesser Connection", Cost: 200, Description: "The Blesser visits twice as often.", Requires: []string{}, Effect: "merchant_weight:blesser:2.0"},
	{ID: "contact_scavenger", Name: "Scavenger Connection", Cost: 150, Description: "The Scavenger visits twice as often.", Requires: []string{}, Effect: "merchant_weight:scavenger:2.0"},
	{ID: "discount_all", Name: "Merchant's Guild", Cost: 300, Description: "All merchant prices reduced by 20%.", Requires: []string{}, Effect: "discount:0.8"},
	{ID: "extra_service", Name: "Extended Wares", Cost: 250, Description: "Merchants offer one additional service.", Requires: []string{}, Effect: "extra_service:1"},
	{ID: "blessing_control", Name: "Guided Blessing", Cost: 300, Description: "Blesser lets you choose which card to bless.", Requires: []string{}, Effect: "blessing_control:true"},
}

func getContactCatalog() []api.MerchantContact {
	return contactCatalog
}

func findContact(catalog []api.MerchantContact, id string) *api.MerchantContact {
	for i := range catalog {
		if catalog[i].ID == id {
			return &catalog[i]
		}
	}
	return nil
}

// computeAvailableContacts computes available contacts (not cached, pure function)
func computeAvailableContacts(owned []string) []api.MerchantContact {
	ownedSet := make(map[string]bool, len(owned))
	for _, o := range owned {
		ownedSet[o] = true
	}
	var avail []api.MerchantContact
	for _, c := range contactCatalog {
		if ownedSet[c.ID] {
			continue
		}
		// Check prerequisites
		met := true
		for _, req := range c.Requires {
			if !ownedSet[req] {
				met = false
				break
			}
		}
		if met {
			avail = append(avail, c)
		}
	}
	return avail
}

// renderScavenger renders the scavenger draw UI (3 cards drawn, sell 1 keep 2)
func (s *Shop) renderScavenger() []string {
	var lines []string
	lines = append(lines, ui.FocusHead.Render("  🗑️ Scavenger's Pick"))
	lines = append(lines, ui.Dim.Render("  Three cards from your deck. Sell ONE for coins — the other two join your collection."))
	lines = append(lines, "")

	for i, card := range s.scavengerCards {
		prefix := "  "
		style := ui.Dim
		if i == s.scavengerSelected {
			prefix = "▶ "
			style = ui.FocusHead
		}
		icon := carddb.Icon(card)
		name := carddb.Name(card)
		sellVal := s.scavengerSellVals[card]
		line := style.Render(fmt.Sprintf("%s%s %-14s sells for %s",
			prefix, icon, name, coinStyle.Render(itoa(sellVal)+"💰")))
		lines = append(lines, line)
	}

	switch {
	case s.scavengerSelected < 0:
		lines = append(lines, "", ui.Dim.Render("  ←→ to select · enter sells it · esc walks away"))
	default:
		selCard := s.scavengerCards[s.scavengerSelected]
		var keep []string
		for i, c := range s.scavengerCards {
			if i != s.scavengerSelected {
				keep = append(keep, carddb.Icon(c)+" "+carddb.Name(c))
			}
		}
		lines = append(lines, "",
			ui.FocusHead.Render(fmt.Sprintf("  Sell %s %s → keep %s",
				carddb.Icon(selCard), carddb.Name(selCard), strings.Join(keep, ", "))))
	}
	return lines
}

// renderBlesser renders the blesser animation UI
func (s *Shop) renderBlesser() []string {
	var lines []string

	switch s.blesserPhase {
	case 0:
		// Sparkles phase
		lines = append(lines, ui.Info.Render("  🔮 Blessing Ritual"))
		lines = append(lines, ui.Dim.Render("  The Blesser chants ancient words..."))
		lines = append(lines, "")
		lines = append(lines, center("✨ ⭐ 💫 🌟 ✨ ⭐ 💫 🌟", 60))
		lines = append(lines, center("  ✨  💫  ⭐  ✨  💫  ⭐", 60))
		lines = append(lines, "", ui.Dim.Render("  press enter to continue"))

	case 1:
		// Card reveal
		lines = append(lines, ui.Info.Render("  🔮 Blessing Ritual"))
		lines = append(lines, "")
		if s.blesserCard != "" {
			icon := carddb.Icon(s.blesserCard)
			name := carddb.Name(s.blesserCard)
			lines = append(lines, center(fmt.Sprintf("%s  %s", icon, name), 60))
			lines = append(lines, center("← chosen for blessing", 60))
		}
		lines = append(lines, "", ui.Dim.Render("  press enter to continue"))

	case 2:
		// Modifier reveal
		lines = append(lines, ui.Info.Render("  🔮 Blessing Ritual"))
		lines = append(lines, "")
		if s.blesserCard != "" {
			icon := carddb.Icon(s.blesserCard)
			name := carddb.Name(s.blesserCard)
			lines = append(lines, center(fmt.Sprintf("%s  %s", icon, name), 60))
		}
		lines = append(lines, ui.Success.Bold(true).Render(center("  ↓ BLESSED WITH ↓", 60)))
		if s.blesserModifier != "" {
			modName := getModifierName(s.blesserModifier)
			modDesc := getModifierDesc(s.blesserModifier)
			lines = append(lines, ui.Success.Render(center(fmt.Sprintf("  %s — %s", modName, modDesc), 60)))
		}
		lines = append(lines, "", ui.Dim.Render("  press enter to confirm"))

	case 3:
		// Done
		lines = append(lines, ui.Success.Render("  ✅ Blessing complete!"))
		lines = append(lines, ui.Dim.Render("  press enter to execute"))
	}

	return lines
}

// getModifierName returns the display name for a modifier
func getModifierName(key string) string {
	switch key {
	case "mod_plus1": return "Polished"
	case "mod_delete": return "Disposed"
	case "mod_copy": return "Duplicated"
	case "mod_reroll": return "Transformed"
	}
	return key
}

// getModifierDesc returns the description for a modifier
func getModifierDesc(key string) string {
	switch key {
	case "mod_plus1": return "+1 Score"
	case "mod_delete": return "Remove Card"
	case "mod_copy": return "Duplicate Card"
	case "mod_reroll": return "Random Transform"
	}
	return ""
}

// cardSellValue returns the base sell value for a card key (local copy)
func cardSellValue(key string) int {
	switch key {
	case "farmer":
		return 1
	case "knight":
		return 2
	case "red_ally":
		return 3
	case "salvager":
		return 3
	case "gardener":
		return 4
	case "veteran":
		return 5
	case "coach":
		return 4
	case "farmer_lord":
		return 6
	case "modifier_magnet":
		return 4
	case "mod_plus1":
		return 5
	case "mod_delete":
		return 5
	case "mod_copy":
		return 8
	case "mod_reroll":
		return 8
	default:
		return 1
	}
}

// formatCollection formats the collection using carddb for icons and names
func formatCollection(m map[string]int) string {
	if len(m) == 0 {
		return "(none yet)"
	}
	var parts []string
	for _, k := range sortedKeys(m) {
		icon := carddb.Icon(k)
		name := carddb.Name(k)
		parts = append(parts, fmt.Sprintf("%s %s×%d", icon, name, m[k]))
	}
	return join(parts, ", ")
}