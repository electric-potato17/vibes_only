// Package panel holds the behavioral core of the v2 TUI.
package panel

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/ui"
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
	ShopModeServices ShopMode = iota
	ShopModeContacts
)

type Shop struct {
	visit         *api.MerchantVisit
	contacts      []string
	coins         int
	collection    map[string]int
	cursor        int
	mode          ShopMode
	loaded        bool
	err           string
	toast         string
	availableContacts []api.MerchantContact // cached available contacts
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
	case "enter", " ":
		if svcCount > 0 && s.cursor >= 0 && s.cursor < svcCount {
			return &api.Action{
				Type: ShopActionType,
				Payload: map[string]any{
					"action_type": "buy_service",
					"index":       s.cursor,
				},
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

	if s.mode == ShopModeServices {
		lines = append(lines, s.renderServices()...)
	} else {
		lines = append(lines, s.renderContacts()...)
	}

	// Coins + collection summary
	coinsLine := coinStyle.Render("  Your Coins: ") + coinStyle.Render(itoa(s.coins)+"💰")
	collLine := ui.Dim.Render("  Collection: ") + ui.Dim.Render(formatCardMap(s.collection))
	lines = append(lines, "", coinsLine, collLine)

	if s.toast != "" {
		lines = append(lines, "", toastStyle.Render("  "+s.toast))
	}

	help := ""
	if s.mode == ShopModeServices {
		help = "↑↓ navigate  enter buy  c contacts  q exit"
	} else {
		help = "↑↓ navigate  enter buy  c/esc services  q exit"
	}
	lines = append(lines, "", ui.Dim.Render("  "+help))

	body := strings.Join(lines, "\n")
	wrapped := ui.Wrap(body, w)
	return strings.Join(wrapped, "\n")
}

func (s *Shop) renderServices() []string {
	var lines []string
	if s.visit == nil || len(s.visit.Services) == 0 {
		lines = append(lines, ui.Dim.Render("  No services available"))
		return lines
	}
	lines = append(lines, ui.FocusHead.Render("  Services:"))
	for i, svc := range s.visit.Services {
		prefix := "  "
		style := ui.Dim
		if i == s.cursor {
			prefix = "▶ "
			style = ui.FocusHead
		}
		typeLabel := string(svc.Type)
		if svc.Type == "buy_pack" && svc.PackType != "" {
			typeLabel = svc.PackType + " pack"
		}
		line := style.Render(prefix + typeLabel + " — " + itoa(svc.Cost) + "💰  " + ui.Dim.Render("("+typeLabel+")"))
		lines = append(lines, line)
	}
	return lines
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
	}

	// Available contacts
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
			afford = ui.Success.Render(" " + itoa(contact.Cost) + "💰")
		} else {
			afford = ui.Error.Render(" " + itoa(contact.Cost) + "💰")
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