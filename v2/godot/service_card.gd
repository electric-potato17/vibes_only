# ServiceCard — individual service button in merchant row
class_name ServiceCard
extends Control

var service_data: Dictionary
var index: int
var _buy_btn: Button
var _cost_label: Label
var _desc_label: Label
var _icon_label: Label

signal service_selected(index: int)

func setup(data: Dictionary, idx: int) -> void:
	service_data = data
	index = idx
	_build_ui()

func _build_ui() -> void:
	# Background panel
	var bg = ColorRect.new()
	bg.color = Color(0.15, 0.12, 0.2, 0.95)
	bg.size = Vector2(220, 280)
	bg.position = Vector2.ZERO
	add_child(bg)

	# Border
	var border = ColorRect.new()
	border.color = _get_rarity_color()
	border.size = Vector2(220, 4)
	border.position = Vector2.ZERO
	add_child(border)

	# Service icon
	_icon_label = Label.new()
	_icon_label.text = _get_icon()
	_icon_label.add_theme_font_size_override("font_size", 48)
	_icon_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_icon_label.position = Vector2(0, 10)
	_icon_label.size = Vector2(220, 60)
	add_child(_icon_label)

	# Description
	_desc_label = Label.new()
	_desc_label.text = service_data.get("description", "")
	_desc_label.add_theme_font_size_override("font_size", 14)
	_desc_label.add_theme_color_override("font_color", Color(0.9, 0.9, 0.9))
	_desc_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_desc_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_desc_label.position = Vector2(10, 70)
	_desc_label.size = Vector2(200, 80)
	add_child(_desc_label)

	# Cost
	_cost_label = Label.new()
	var cost = service_data.get("cost", 0)
	_cost_label.text = "%d💰" % cost
	_cost_label.add_theme_font_size_override("font_size", 24)
	_cost_label.add_theme_color_override("font_color", Color(1, 0.85, 0.2))
	_cost_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_cost_label.position = Vector2(0, 160)
	_cost_label.size = Vector2(220, 30)
	add_child(_cost_label)

	# Type badge
	var type_label = Label.new()
	var s_type = service_data.get("type", "")
	type_label.text = s_type.replace("_", " ").capitalize()
	type_label.add_theme_font_size_override("font_size", 11)
	type_label.add_theme_color_override("font_color", _get_rarity_color())
	type_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	type_label.position = Vector2(0, 195)
	type_label.size = Vector2(220, 20)
	add_child(type_label)

	# Buy button
	_buy_btn = Button.new()
	_buy_btn.text = "BUY"
	_buy_btn.position = Vector2(60, 225)
	_buy_btn.size = Vector2(100, 40)
	_buy_btn.add_theme_font_size_override("font_size", 16)
	_buy_btn.pressed.connect(_on_buy_pressed)
	add_child(_buy_btn)

	# Disable if it's a pack (pack type shown differently)
	var s_type_str = service_data.get("type", "")
	if s_type_str == "buy_pack":
		var pack_type = service_data.get("pack_type", "")
		_desc_label.text = "%s Pack (%d cards)" % [pack_type.capitalize(), _get_pack_count(pack_type)]

func _get_rarity_color() -> Color:
	var s_type = service_data.get("type", "")
	match s_type:
		"buy_rare": return Color(0.9, 0.3, 0.9)      # purple
		"bless_card": return Color(0.3, 0.7, 1.0)    # blue
		"sell_from_deck": return Color(0.8, 0.5, 0.2) # orange
		"buy_modifier": return Color(0.5, 0.2, 0.8)  # purple
		"buy_mystery": return Color(1.0, 0.6, 0.2)   # orange
		"buy_pack": return Color(0.2, 0.8, 0.4)      # green
		_: return Color(0.7, 0.7, 0.7)               # gray

func _get_icon() -> String:
	var s_type = service_data.get("type", "")
	match s_type:
		"buy_card": return "🎴"
		"buy_rare": return "✨"
		"sell_from_deck": return "🗑️"
		"bless_card": return "🔮"
		"buy_modifier": return "🧪"
		"buy_mystery": return "❓"
		"buy_pack": return "📦"
		_: return "❔"

func _get_pack_count(pack_type: String) -> int:
	match pack_type:
		"basic": return 5
		"premium": return 5
		"modifier": return 3
		_: return 0

func _on_buy_pressed() -> void:
	emit_signal("service_selected", index)