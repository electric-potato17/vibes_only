# ShopScene — buyable card shop, code-built (no .tscn UI nodes).
# Freeze-frame: uses hardcoded inventory when no API is passed.
class_name ShopScene
extends Control

const CardData = preload("res://card_data.gd")

# ── State ──
var api
var coins: int = 0
var deck_id: String = ""
var _inventory: Array = []                # [{key, cost, stock}]
var _buy_cards: Array = []
var _row: HBoxContainer
var _coins_label: Label

# ── Signals ──
signal purchased(card_key: String)
signal closed

func setup(api_client = null, start_coins: int = 0) -> void:
	api = api_client
	coins = start_coins
	_build_ui()
	if api == null:
		_load_test_data()
	else:
		call_deferred("_load_shop")

func _build_ui() -> void:
	anchors_preset = PRESET_FULL_RECT

	# Background
	var bg = ColorRect.new()
	bg.color = Color(0.05, 0.04, 0.08)
	bg.anchors_preset = PRESET_FULL_RECT
	add_child(bg)

	# Top bar
	var top_bar = ColorRect.new()
	top_bar.color = Color(0.12, 0.08, 0.18)
	top_bar.size = Vector2(0, 80)
	top_bar.anchors_preset = PRESET_TOP_WIDE
	add_child(top_bar)

	# Title
	var title = Label.new()
	title.text = "🛒 STREET SHOP"
	title.add_theme_font_size_override("font_size", 28)
	title.add_theme_color_override("font_color", Color(0.9, 0.8, 0.5))
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title.position = Vector2(0, 15)
	title.size = Vector2(1280, 50)
	top_bar.add_child(title)

	# Coins
	_coins_label = Label.new()
	_coins_label.name = "CoinsLabel"
	_coins_label.text = "💰 %d" % coins
	_coins_label.add_theme_font_size_override("font_size", 22)
	_coins_label.add_theme_color_override("font_color", Color(1, 0.85, 0.2))
	_coins_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_coins_label.position = Vector2(1080, 15)
	_coins_label.size = Vector2(180, 50)
	top_bar.add_child(_coins_label)

	# Scrollable buy row (mirrors merchant services layout)
	var scroll = ScrollContainer.new()
	scroll.name = "ShopScroll"
	scroll.size = Vector2(840, 450)
	scroll.position = Vector2(340, 160)
	scroll.horizontal_scroll_mode = 2
	scroll.vertical_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	add_child(scroll)

	_row = HBoxContainer.new()
	_row.name = "BuyRow"
	_row.add_theme_constant_override("separation", 20)
	_row.custom_minimum_size = Vector2(0, 450)
	scroll.add_child(_row)

	# Close / leave button
	var close_btn = Button.new()
	close_btn.text = "✕ LEAVE"
	close_btn.position = Vector2(570, 660)
	close_btn.size = Vector2(140, 50)
	close_btn.add_theme_font_size_override("font_size", 18)
	close_btn.pressed.connect(_on_close)
	add_child(close_btn)

func _load_test_data() -> void:
	# Hardcoded inventory — real art via assets/<key>.png, emoji fallback.
	_inventory = [
		{"key": "farmer",      "cost": 12, "stock": 3},
		{"key": "red_ally",    "cost": 15, "stock": 2},
		{"key": "knight",      "cost": 20, "stock": 2},
		{"key": "coach",       "cost": 22, "stock": 1},
		{"key": "salvager",    "cost": 18, "stock": 2},
		{"key": "veteran",     "cost": 30, "stock": 1},
		{"key": "gardener",    "cost": 25, "stock": 1},
		{"key": "farmer_lord", "cost": 40, "stock": 1},
	]
	coins = 317
	_refresh_ui()

func _load_shop() -> void:
	if api == null:
		return
	var shop = api.get_shop()
	if shop.is_empty():
		_show_error("Failed to load shop")
		return
	_inventory = shop.get("inventory", [])
	coins = shop.get("coins", 0)
	_refresh_ui()

func _refresh_ui() -> void:
	if _coins_label:
		_coins_label.text = "💰 %d" % coins
	if _row:
		for child in _row.get_children():
			child.queue_free()
	_buy_cards.clear()
	for i in range(_inventory.size()):
		var item = _inventory[i]
		var card = _make_buy_card(item, i)
		_row.add_child(card)
		_buy_cards.append(card)

func _make_buy_card(item: Dictionary, index: int) -> Control:
	var card = BuyCard.new()
	card.setup(item, coins >= int(item.get("cost", 0)))
	card.buy_requested.connect(_on_buy_card.bind(index))
	return card

func _on_buy_card(index: int) -> void:
	if index < 0 or index >= _inventory.size():
		return
	var item = _inventory[index]
	var cost = int(item.get("cost", 0))
	if coins < cost or int(item.get("stock", 0)) <= 0:
		flash_error("Can't afford that yet!")
		return
	coins -= cost
	item["stock"] = int(item.get("stock", 0)) - 1
	_refresh_ui()
	if api:
		api.buy_card(item.get("key", ""), deck_id)
	emit_signal("purchased", item.get("key", ""))

func _on_close() -> void:
	emit_signal("closed")
	queue_free()

func _show_error(msg: String) -> void:
	var label = Label.new()
	label.text = msg
	label.add_theme_font_size_override("font_size", 24)
	label.add_theme_color_override("font_color", Color(1, 0.4, 0.4))
	label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	label.position = Vector2(300, 340)
	label.size = Vector2(680, 50)
	add_child(label)
	await get_tree().create_timer(2.0).timeout
	label.queue_free()

func flash_error(msg: String) -> void:
	_show_error(msg)
