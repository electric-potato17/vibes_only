# ScavengerDrawModal — animated "draw 3 from deck, pick 1 to sell" modal
class_name ScavengerDrawModal
extends Control

const CardData = preload("res://card_data.gd")

var drawn_cards: Array = []
var selected_card: String = ""
var on_complete: Callable

signal sell_confirmed(card_key: String, sell_value: int, net_change: int)

func _ready() -> void:
	# Full-screen dim
	var dim = ColorRect.new()
	dim.color = Color(0, 0, 0, 0.7)
	dim.size = get_viewport_rect().size
	dim.anchors_preset = PRESET_FULL_RECT
	dim.mouse_filter = MOUSE_FILTER_STOP
	add_child(dim)

	# Modal panel
	var panel = ColorRect.new()
	panel.color = Color(0.1, 0.08, 0.15, 0.98)
	panel.size = Vector2(600, 400)
	panel.position = (get_viewport_rect().size - panel.size) / 2
	add_child(panel)

	# Title
	var title = Label.new()
	title.text = "🗑️ Scavenger's Pick"
	title.add_theme_font_size_override("font_size", 28)
	title.add_theme_color_override("font_color", Color(0.9, 0.7, 0.3))
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title.position = Vector2(0, 20)
	title.size = Vector2(600, 40)
	panel.add_child(title)

	# Instruction
	var inst = Label.new()
	inst.text = "Three cards drawn from your deck. Choose ONE to sell."
	inst.add_theme_font_size_override("font_size", 16)
	inst.add_theme_color_override("font_color", Color(0.8, 0.8, 0.8))
	inst.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	inst.position = Vector2(50, 70)
	inst.size = Vector2(500, 30)
	panel.add_child(inst)

	# Card slots (3 horizontal)
	var card_container = HBoxContainer.new()
	card_container.position = Vector2(50, 120)
	card_container.size = Vector2(500, 200)
	card_container.add_theme_constant_override("separation", 30)
	panel.add_child(card_container)

	for i in 3:
		var slot = _make_card_slot(i)
		card_container.add_child(slot)

	# Net value display
	var net_label = Label.new()
	net_label.name = "NetLabel"
	net_label.text = ""
	net_label.add_theme_font_size_override("font_size", 18)
	net_label.add_theme_color_override("font_color", Color(1, 0.85, 0.2))
	net_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	net_label.position = Vector2(0, 330)
	net_label.size = Vector2(600, 30)
	panel.add_child(net_label)

	# Confirm button
	var confirm_btn = Button.new()
	confirm_btn.name = "ConfirmBtn"
	confirm_btn.text = "SELL SELECTED"
	confirm_btn.position = Vector2(225, 365)
	confirm_btn.size = Vector2(150, 45)
	confirm_btn.add_theme_font_size_override("font_size", 18)
	confirm_btn.disabled = true
	confirm_btn.pressed.connect(_on_confirm)
	panel.add_child(confirm_btn)

	# Cancel button
	var cancel_btn = Button.new()
	cancel_btn.text = "CANCEL"
	cancel_btn.position = Vector2(50, 365)
	cancel_btn.size = Vector2(150, 45)
	cancel_btn.add_theme_font_size_override("font_size", 16)
	cancel_btn.pressed.connect(queue_free)
	panel.add_child(cancel_btn)

	# Start animation after a frame
	call_deferred("_animate_draw")

func _make_card_slot(index: int) -> Control:
	var slot = Control.new()
	slot.custom_minimum_size = Vector2(160, 180)
	slot.size = Vector2(160, 180)

	# Card background
	var bg = ColorRect.new()
	bg.name = "CardBg"
	bg.color = Color(0.2, 0.15, 0.25)
	bg.size = Vector2(150, 170)
	bg.position = Vector2(5, 5)
	bg.mouse_filter = MOUSE_FILTER_STOP
	slot.add_child(bg)

	# Selection highlight (hidden initially)
	var highlight = ColorRect.new()
	highlight.name = "Highlight"
	highlight.color = Color(1, 0.85, 0.2, 0.3)
	highlight.size = Vector2(154, 174)
	highlight.position = Vector2(3, 3)
	highlight.hide()
	slot.add_child(highlight)

	# Card sprite area
	var sprite_area = TextureRect.new()
	sprite_area.name = "Sprite"
	sprite_area.size = Vector2(100, 100)
	sprite_area.position = Vector2(25, 15)
	sprite_area.expand_mode = TextureRect.EXPAND_FIT_WIDTH_PROPORTIONAL
	sprite_area.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	sprite_area.mouse_filter = MOUSE_FILTER_IGNORE
	slot.add_child(sprite_area)

	# Name label
	var name_label = Label.new()
	name_label.name = "NameLabel"
	name_label.text = ""
	name_label.add_theme_font_size_override("font_size", 14)
	name_label.add_theme_color_override("font_color", Color.WHITE)
	name_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	name_label.position = Vector2(0, 125)
	name_label.size = Vector2(160, 25)
	slot.add_child(name_label)

	# Sell value
	var value_label = Label.new()
	value_label.name = "ValueLabel"
	value_label.text = ""
	value_label.add_theme_font_size_override("font_size", 12)
	value_label.add_theme_color_override("font_color", Color(1, 0.85, 0.2))
	value_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	value_label.position = Vector2(0, 150)
	value_label.size = Vector2(160, 20)
	slot.add_child(value_label)

	# Click handling
	slot.gui_input.connect(_on_slot_gui_input.bind(index))
	slot.mouse_filter = MOUSE_FILTER_PASS

	return slot

func _animate_draw() -> void:
	var slots = get_node("CardContainer").get_children()
	var card_pool = _get_deck_cards()

	for i in range(3):
		var slot = slots[i]
		var card_key = ""
		if card_pool.size() > 0:
			var rng = RandomNumberGenerator.new()
			rng.randomize()
			card_key = card_pool[rng.randi_range(0, card_pool.size() - 1)]
			card_pool.erase(card_key)

		drawn_cards.append(card_key)
		_populate_slot(slot, card_key)
		_animate_card_entrance(slot)
		await get_tree().create_timer(0.15).timeout

	# Enable selection after all drawn
	call_deferred("_enable_selection")

func _get_deck_cards() -> Array:
	# In real implementation, fetch from API
	# For now, return common deck cards
	return ["farmer", "farmer", "farmer", "knight", "knight", "red_ally", "salvager", "gardener", "veteran", "coach"]

func _populate_slot(slot: Control, card_key: String) -> void:
	var sprite = slot.get_node("Sprite")
	var name_label = slot.get_node("NameLabel")
	var value_label = slot.get_node("ValueLabel")

	var tex = load("res://assets/%s.png" % card_key)
	if tex:
		sprite.texture = tex
	else:
		sprite.modulate = Color(1, 1, 1, 0.2)

	name_label.text = CardData.get_name(card_key)
	var sell_val = CardData.get_sell_value(card_key)
	value_label.text = "Sell: %d💰" % sell_val

	slot.set_meta("card_key", card_key)
	slot.set_meta("sell_value", sell_val)

func _animate_card_entrance(slot: Control) -> void:
	slot.scale = Vector2(0.5, 0.5)
	slot.modulate = Color(1, 1, 1, 0)
	var tween = create_tween()
	tween.set_parallel(true)
	tween.tween_property(slot, "scale", Vector2(1, 1), 0.3).set_ease(Tween.EASE_OUT).set_trans(Tween.TRANS_BOUNCE)
	tween.tween_property(slot, "modulate", Color(1, 1, 1, 1), 0.2)
	await tween.finished

func _enable_selection() -> void:
	# Enable click on slots
	var slots = get_node("CardContainer").get_children()
	for slot in slots:
		slot.mouse_filter = MOUSE_FILTER_PASS

func _on_slot_gui_input(event: InputEvent, index: int) -> void:
	if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
		var slots = get_node("CardContainer").get_children()
		var slot = slots[index]

		# Deselect others
		for s in slots:
			s.get_node("Highlight").hide()

		# Select this
		slot.get_node("Highlight").show()
		selected_card = slot.get_meta("card_key")
		var sell_val = slot.get_meta("sell_value")
		var net_label = get_node("NetLabel")
		var cost = 15  # Scavenger cost
		var net = sell_val - cost
		var color = Color(1, 0.85, 0.2) if net >= 0 else Color(1, 0.4, 0.4)
		net_label.add_theme_color_override("font_color", color)
		net_label.text = "Cost: 15💰 | Sell: %d💰 | Net: %+d💰" % [sell_val, net]

		# Enable confirm
		get_node("ConfirmBtn").disabled = false

func _on_confirm() -> void:
	if selected_card.is_empty():
		return
	var sell_val = CardData.get_sell_value(selected_card)
	var net = sell_val - 15
	emit_signal("sell_confirmed", selected_card, sell_val, net)
	queue_free()