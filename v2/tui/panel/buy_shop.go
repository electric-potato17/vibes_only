// Package panel holds the behavioral core of the v2 TUI.
package panel

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/ui"
)

// BuyShopActionType is a sentinel for buy shop actions.
const BuyShopActionType = "buy_shop_action"

// BuyShopMode represents the mode of the buy shop.
type BuyShopMode int

const (
	BuyShopModeBrowse BuyShopMode = iota
	BuyShopModeConfirm
)

// BuyShop is a panel for buying cards directly from a shop inventory.
// Inventory rows reuse api.ShopItem — same shape as the server's wire type,
// mirroring how Shop consumes api.MerchantVisit directly.
type BuyShop struct {
	deckID       string
	inventory    []api.ShopItem
	coins        int
	collection   map[string]int
	cursor       int
	mode         BuyShopMode
	loaded       bool
	err          string
	toast        string
	confirmIndex int // index of item being confirmed for purchase
}

func NewBuyShop() *BuyShop {
	return &BuyShop{}
}

// SetInventory sets the shop inventory and state.
func (b *BuyShop) SetInventory(deckID string, items []api.ShopItem, coins int, collection map[string]int, err string) {
	b.deckID = deckID
	b.inventory = items
	b.coins = coins
	b.collection = collection
	b.loaded = true
	b.err = err
	b.cursor = 0
	b.mode = BuyShopModeBrowse
	b.toast = ""
	b.confirmIndex = -1
}

func (b *BuyShop) SetToast(msg string) {
	b.toast = msg
}

// ApplyPurchase updates local state after a confirmed buy: stock drops by
// one, coins are set to the server-reported balance, collection gains the
// card. A full inventory refetch would also clobber the success toast.
func (b *BuyShop) ApplyPurchase(key string, coins int) {
	b.coins = coins
	if b.collection != nil {
		b.collection[key]++
	}
	for i := range b.inventory {
		if b.inventory[i].Key == key && b.inventory[i].Stock > 0 {
			b.inventory[i].Stock--
		}
	}
	b.mode = BuyShopModeBrowse
	b.confirmIndex = -1
}

func (b *BuyShop) HandleKey(g *api.GameState, k string) *api.Action {
	if !b.loaded {
		return nil
	}
	if b.err != "" {
		if k == "q" || k == "esc" {
			return &api.Action{Type: BuyShopActionType, Payload: map[string]any{"action_type": "exit_buy_shop"}}
		}
		return nil
	}

	switch b.mode {
	case BuyShopModeBrowse:
		return b.handleBrowseKeys(k)
	case BuyShopModeConfirm:
		return b.handleConfirmKeys(k)
	}
	return nil
}

func (b *BuyShop) handleBrowseKeys(k string) *api.Action {
	itemCount := len(b.inventory)

	switch k {
	case "up", "k":
		b.cursor--
	case "down", "j":
		b.cursor++
	case "enter", " ":
		if itemCount > 0 && b.cursor >= 0 && b.cursor < itemCount {
			item := b.inventory[b.cursor]
			switch {
			case item.Stock <= 0:
				b.toast = carddb.Name(item.Key) + " is sold out"
			case b.coins < item.Cost:
				need := itoa(item.Cost - b.coins)
				b.toast = fmt.Sprintf("Need %s💰 more for %s", need, carddb.Name(item.Key))
			default:
				b.mode = BuyShopModeConfirm
				b.confirmIndex = b.cursor
				return nil
			}
		}
	case "q", "esc":
		return &api.Action{Type: BuyShopActionType, Payload: map[string]any{"action_type": "exit_buy_shop"}}
	}

	if b.cursor < 0 {
		b.cursor = 0
	}
	if b.cursor >= itemCount {
		b.cursor = itemCount - 1
	}
	return nil
}

func (b *BuyShop) handleConfirmKeys(k string) *api.Action {
	switch k {
	case "y", "enter", " ":
		if b.confirmIndex >= 0 && b.confirmIndex < len(b.inventory) {
			item := b.inventory[b.confirmIndex]
			return &api.Action{
				Type: BuyShopActionType,
				Payload: map[string]any{
					"action_type": "buy_card",
					"card_key":    item.Key,
					"cost":        item.Cost,
				},
			}
		}
	case "n", "esc", "q":
		b.mode = BuyShopModeBrowse
		b.confirmIndex = -1
		return nil
	}
	return nil
}

func (b *BuyShop) View(g *api.GameState, w, h int) string {
	if !b.loaded {
		return center("loading shop…", w)
	}
	if b.err != "" {
		return center("error: "+b.err+"\n\npress q to exit", w)
	}

	var lines []string

	// Header
	header := ui.FocusHead.Render("  🛒 STREET SHOP")
	subheader := ui.Dim.Render("  Browse and buy cards for your collection")
	lines = append(lines, header, subheader, "")

	// Inventory
	if len(b.inventory) == 0 {
		lines = append(lines, ui.Dim.Render("  No items available"))
	} else {
		lines = append(lines, b.renderInventory()...)
	}

	// Coins + collection summary
	coinsLine := ui.Success.Bold(true).Render("  Your Coins: ") + ui.Success.Bold(true).Render(fmt.Sprintf("%d💰", b.coins))
	collLine := ui.Dim.Render("  Collection: ") + ui.Dim.Render(formatCollection(b.collection))
	lines = append(lines, "", coinsLine, collLine)

	if b.toast != "" {
		lines = append(lines, "", ui.Warning.Render("  "+b.toast))
	}

	help := ""
	switch b.mode {
	case BuyShopModeBrowse:
		help = "↑↓ navigate  enter buy  esc back to merchant"
	case BuyShopModeConfirm:
		item := b.inventory[b.confirmIndex]
		help = fmt.Sprintf("Buy %s for %d💰? (y/n)", carddb.Name(item.Key), item.Cost)
	}
	lines = append(lines, "", ui.Dim.Render("  "+help))

	// Wrap only overlong lines — ui.Wrap eats indentation (strings.Fields).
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

func (b *BuyShop) renderInventory() []string {
	var lines []string
	lines = append(lines, ui.FocusHead.Render("  Inventory:"))

	// Column widths so names, prices and stock align across rows.
	nameW, costW := 0, 0
	for _, item := range b.inventory {
		if w := lipgloss.Width(carddb.Name(item.Key)); w > nameW {
			nameW = w
		}
		if w := len(fmt.Sprintf("%d", item.Cost)); w > costW {
			costW = w
		}
	}

	for i, item := range b.inventory {
		prefix := "  "
		style := ui.Dim
		if i == b.cursor {
			prefix = "▶ "
			style = ui.FocusHead
		}

		icon := carddb.Icon(item.Key)
		name := padTo(carddb.Name(item.Key), nameW)

		// Affordability indicator
		costStr := fmt.Sprintf("%*d💰", costW, item.Cost)
		if b.coins >= item.Cost {
			costStr = ui.Success.Render(costStr)
		} else {
			costStr = ui.Error.Render(costStr)
		}

		// Stock indicator
		stockStr := fmt.Sprintf("x%d", item.Stock)
		if item.Stock <= 0 {
			stockStr = ui.Error.Render("SOLD OUT")
		} else if item.Stock <= 2 {
			stockStr = ui.Warning.Render(stockStr)
		} else {
			stockStr = ui.Dim.Render(stockStr)
		}

		// Description
		desc := item.Description
		if desc == "" {
			// Generate from carddb
			score := carddb.ScoreOf(item.Key)
			color := carddb.ColorOf(item.Key)
			if score > 0 {
				desc = fmt.Sprintf("Score %d", score)
			}
			if color != "" {
				desc += fmt.Sprintf(" (%s)", color)
			}
		}

		line := style.Render(fmt.Sprintf("%s%s %s  %s  %s  %s",
			prefix, icon, name, costStr, stockStr, ui.Dim.Render(desc)))
		lines = append(lines, line)
	}
	return lines
}
