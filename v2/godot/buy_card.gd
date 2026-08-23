# BuyCard — a single buyable card in the shop row.
# Code-built (no .tscn). Shows art via res://assets/<key>.png with emoji fallback.
class_name BuyCard
extends Control

const CardData = preload("res://card_data.gd")

const CARD_W := 170
const CARD_H := 238

var _item: Dictionary
var _bg: ColorRect
var _sprite: TextureRect
var _name_label: Label
var _cost_label: Label
var _buy_btn: Button
var _stock_label: Label

signal buy_requested

func setup(item: Dictionary, affordable: bool) -> void:
	_item = item
	mouse_filter = Control.MOUSE_FILTER_PASS
	custom_minimum_size = Vector2(CARD_W, CARD_H)
	size = Vector2(CARD_W, CARD_H)

	# Background panel tinted by card color
	_bg = ColorRect.new()
	_bg.color = CardData.get_color(item.get("key", ""))
	_bg.size = Vector2(CARD_W, CARD_H)
	_bg.position = Vector2.ZERO
	add_child(_bg)

	# Border
	var border = ColorRect.new()
	border.color = Color(1, 1, 1, 0.18)
	border.size = Vector2(CARD_W, 4)
	border.position = Vector2.ZERO
	add_child(border)

	# Art sprite
	_sprite = TextureRect.new()
	_sprite.size = Vector2(CARD_W - 20, 140)
	_sprite.position = Vector2(10, 24)
	_sprite.expand_mode = TextureRect.EXPAND_FIT_WIDTH_PROPORTIONAL
	_sprite.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	_sprite.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var sprite_path = "res://assets/%s.png" % item.get("key", "")
	if ResourceLoader.exists(sprite_path):
		_sprite.texture = load(sprite_path)
		_sprite.modulate = Color(1, 1, 1, 1)
	else:
		_sprite.texture = null
		_sprite.modulate = Color(1, 1, 1, 0.25)
		var icon = Label.new()
		icon.text = _emoji_for(item.get("key", ""))
		icon.add_theme_font_size_override("font_size", 72)
		icon.add_theme_color_override("font_color", Color(0.6, 0.5, 0.7))
		icon.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		icon.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		icon.size = _sprite.size
		icon.position = _sprite.position
		add_child(icon)
	add_child(_sprite)

	# Name
	_name_label = Label.new()
	_name_label.text = CardData.get_name(item.get("key", ""))
	_name_label.add_theme_font_size_override("font_size", 14)
	_name_label.add_theme_color_override("font_color", Color(1, 1, 1, 0.9))
	_name_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_name_label.position = Vector2(10, 172)
	_name_label.size = Vector2(CARD_W - 20, 22)
	_name_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(_name_label)

	# Cost
	_cost_label = Label.new()
	_cost_label.text = "%d💰" % int(item.get("cost", 0))
	_cost_label.add_theme_font_size_override("font_size", 22)
	_cost_label.add_theme_color_override("font_color", Color(1, 0.85, 0.2))
	_cost_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_cost_label.position = Vector2(10, 198)
	_cost_label.size = Vector2(CARD_W - 20, 30)
	_cost_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(_cost_label)

	# Stock badge
	_stock_label = Label.new()
	_stock_label.text = "x%d" % int(item.get("stock", 0))
	_stock_label.add_theme_font_size_override("font_size", 12)
	_stock_label.add_theme_color_override("font_color", Color(0.8, 0.8, 0.8))
	_stock_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_stock_label.position = Vector2(CARD_W - 40, 8)
	_stock_label.size = Vector2(30, 18)
	_stock_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(_stock_label)

	# Buy button
	_buy_btn = Button.new()
	_buy_btn.text = affordable ? "BUY" : "🔒"
	_buy_btn.add_theme_font_size_override("font_size", 16)
	_buy_btn.position = Vector2(35, 204)
	_buy_btn.size = Vector2(100, 30)
	_buy_btn.disabled = not affordable or int(item.get("stock", 0)) <= 0
	_buy_btn.pressed.connect(func(): emit_signal("buy_requested"))
	add_child(_buy_btn)

func _emoji_for(key: String) -> String:
	match key:
		"farmer": return "🌾"
		"knight": return "⚔️"
		"red_ally": return "🔴"
		"coach": return "🎓"
		"salvager": return "🛠️"
		"veteran": return "🛡️"
		"gardener": return "🌱"
		"farmer_lord": return "👑"
		_: return "🃏"
