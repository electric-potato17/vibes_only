# Main merchant scene — portrait, dialogue, service row
class_name MerchantScene
extends Control

const ServiceCard = preload("res://service_card.gd")
const ScavengerDrawModal = preload("res://scavenger_draw.gd")
const BlesserAnimation = preload("res://blesser_anim.gd")
const CardData = preload("res://card_data.gd")

var deck_id: String
var api
var visit_data: Dictionary
var _service_cards: Array = []
var _portrait: TextureRect
var _name_label: Label
var _dialogue_label: Label
var _coins_label: Label
var _services_container: HBoxContainer

signal closed

func setup(api_client = null, d_id: String = "") -> void:
	api = api_client
	deck_id = d_id
	_build_ui()
	if api == null:
		_load_test_data()
	else:
		_load_merchant()

func _build_ui() -> void:
	anchors_preset = PRESET_FULL_RECT

	# Background
	var bg = ColorRect.new()
	bg.color = Color(0.05, 0.04, 0.08)
	add_child(bg)

	# Decorative top bar
	var top_bar = ColorRect.new()
	top_bar.color = Color(0.12, 0.08, 0.18)
	top_bar.size = Vector2(0, 80)
	top_bar.anchors_preset = PRESET_TOP_WIDE
	add_child(top_bar)

	# Title
	var title = Label.new()
	title.text = "🏪 STREET MERCHANT"
	title.add_theme_font_size_override("font_size", 28)
	title.add_theme_color_override("font_color", Color(0.9, 0.8, 0.5))
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title.position = Vector2(0, 15)
	title.size = Vector2(1280, 50)
	top_bar.add_child(title)

	# Coins display
	_coins_label = Label.new()
	_coins_label.name = "CoinsLabel"
	_coins_label.text = "💰 0"
	_coins_label.add_theme_font_size_override("font_size", 22)
	_coins_label.add_theme_color_override("font_color", Color(1, 0.85, 0.2))
	_coins_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_coins_label.position = Vector2(1080, 15)
	_coins_label.size = Vector2(180, 50)
	top_bar.add_child(_coins_label)

	# Portrait area (left)
	var portrait_bg = ColorRect.new()
	portrait_bg.color = Color(0.1, 0.07, 0.15)
	portrait_bg.size = Vector2(280, 400)
	portrait_bg.position = Vector2(40, 120)
	add_child(portrait_bg)

	_portrait = TextureRect.new()
	_portrait.name = "Portrait"
	_portrait.size = Vector2(240, 320)
	_portrait.position = Vector2(60, 160)
	_portrait.expand_mode = TextureRect.EXPAND_FIT_WIDTH_PROPORTIONAL
	_portrait.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	add_child(_portrait)

	# Name
	_name_label = Label.new()
	_name_label.name = "NameLabel"
	_name_label.text = ""
	_name_label.add_theme_font_size_override("font_size", 24)
	_name_label.add_theme_color_override("font_color", Color(0.9, 0.8, 0.5))
	_name_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_name_label.position = Vector2(40, 500)
	_name_label.size = Vector2(280, 30)
	add_child(_name_label)

	# Dialogue box
	var dialogue_bg = ColorRect.new()
	dialogue_bg.color = Color(0.08, 0.06, 0.12, 0.9)
	dialogue_bg.size = Vector2(280, 120)
	dialogue_bg.position = Vector2(40, 540)
	add_child(dialogue_bg)

	_dialogue_label = Label.new()
	_dialogue_label.name = "DialogueLabel"
	_dialogue_label.text = ""
	_dialogue_label.add_theme_font_size_override("font_size", 14)
	_dialogue_label.add_theme_color_override("font_color", Color(0.85, 0.85, 0.85))
	_dialogue_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_dialogue_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_dialogue_label.position = Vector2(60, 550)
	_dialogue_label.size = Vector2(240, 100)
	add_child(_dialogue_label)

	# Services area (right)
	var services_bg = ColorRect.new()
	services_bg.color = Color(0.07, 0.05, 0.12)
	services_bg.size = Vector2(880, 520)
	services_bg.position = Vector2(360, 120)
	add_child(services_bg)

	# Services label
	var svc_label = Label.new()
	svc_label.text = "SERVICES"
	svc_label.add_theme_font_size_override("font_size", 18)
	svc_label.add_theme_color_override("font_color", Color(0.7, 0.6, 0.8))
	svc_label.position = Vector2(380, 130)
	svc_label.size = Vector2(200, 30)
	add_child(svc_label)

	# Scrollable service row
	var scroll = ScrollContainer.new()
	scroll.name = "ServicesScroll"
	scroll.size = Vector2(840, 450)
	scroll.position = Vector2(380, 170)
	scroll.horizontal_scroll_mode = 2
	scroll.vertical_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	add_child(scroll)

	_services_container = HBoxContainer.new()
	_services_container.name = "ServicesContainer"
	_services_container.add_theme_constant_override("separation", 20)
	_services_container.size = Vector2(840, 430)
	scroll.add_child(_services_container)

	# Close button
	var close_btn = Button.new()
	close_btn.text = "✕ LEAVE"
	close_btn.position = Vector2(570, 700)
	close_btn.size = Vector2(140, 50)
	close_btn.add_theme_font_size_override("font_size", 18)
	close_btn.pressed.connect(_on_close)
	add_child(close_btn)

	# Contacts button
	var contacts_btn = Button.new()
	contacts_btn.text = "👥 CONTACTS"
	contacts_btn.position = Vector2(400, 700)
	contacts_btn.size = Vector2(150, 50)
	contacts_btn.add_theme_font_size_override("font_size", 16)
	contacts_btn.pressed.connect(_on_contacts)
	add_child(contacts_btn)

func _load_merchant() -> void:
	# Fetch merchant visit
	var visit = api.get_merchant(deck_id)
	if visit.is_empty():
		_show_error("Failed to load merchant")
		return

	visit_data = visit
	_display_merchant(visit)

	# Update coins
	var coins = await api.get_coins(deck_id)
	_update_coins(coins)

func _load_test_data() -> void:
	visit_data = {
		"type": "peddler", "name": "Old Pete",
		"dialogue": "Cards for coin, friend! Got a fresh batch from the valley.",
		"services": [
			{"type": "buy_card", "cost": 12, "description": "Random unit card from my collection"},
			{"type": "buy_pack", "cost": 30, "description": "Basic Pack (5 cards)", "pack_type": "basic"},
			{"type": "buy_card", "cost": 20, "description": "Premium card — guaranteed uncommon or better"},
		],
		"seed": 12345,
	}
	_update_coins({"coins": 250})
	_display_merchant(visit_data)

func _display_merchant(visit: Dictionary) -> void:
	var m_type = visit.get("type", "")
	var name = visit.get("name", "")
	var dialogue = visit.get("dialogue", "")
	var services = visit.get("services", [])

	# Portrait - use type-specific image
	var portrait_path = "res://assets/merchant_%s.png" % m_type
	if ResourceLoader.exists(portrait_path):
		_portrait.texture = load(portrait_path)
		_portrait.modulate = Color(1, 1, 1, 1)
	else:
		_portrait.modulate = Color(1, 1, 1, 0.3)
		_portrait.texture = null
		var icon = Label.new()
		icon.text = _get_portrait_icon(m_type)
		icon.add_theme_font_size_override("font_size", 96)
		icon.add_theme_color_override("font_color", Color(0.5, 0.3, 0.7))
		icon.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		icon.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		icon.size = _portrait.size
		icon.position = _portrait.position
		add_child(icon)

	_name_label.text = name
	_dialogue_label.text = "\"%s\"" % dialogue

	# Clear old service cards
	for child in _services_container.get_children():
		child.queue_free()

	# Create service cards
	var svc_data = services
	for i in range(svc_data.size()):
		var svc = svc_data[i]
		var card = _make_service_card(svc, i)
		_services_container.add_child(card)

	# Entrance animation
	_portrait.scale = Vector2(0.8, 0.8)
	_portrait.modulate = Color(1, 1, 1, 0)
	var tween = create_tween()
	tween.set_parallel(true)
	tween.tween_property(_portrait, "scale", Vector2(1, 1), 0.5).set_ease(Tween.EASE_OUT).set_trans(Tween.TRANS_BOUNCE)
	tween.tween_property(_portrait, "modulate", Color(1, 1, 1, 1), 0.4)

func _make_service_card(svc: Dictionary, index: int):
	var card = ServiceCard.new()
	card.setup(svc, index)
	card.service_selected.connect(_on_service_selected.bind(index))
	return card

func _on_service_selected(index: int) -> void:
	var svc = visit_data.get("services", [])[index]
	var s_type = svc.get("type", "")

	match s_type:
		"sell_from_deck":
			_show_scavenger_modal()
		"bless_card":
			_show_blesser_anim(svc)
		"buy_pack":
			_buy_pack(svc)
		_:
			_buy_simple_service(svc, index)

func _show_scavenger_modal() -> void:
	var modal = load("res://scavenger_draw.gd").new()
	modal.sell_confirmed.connect(_on_scavenger_sell.bind(modal))
	add_child(modal)

func _on_scavenger_sell(modal, card_key: String, sell_val: int, net_change: int) -> void:
	# Execute service via API
	var svc_index = _find_service_index("sell_from_deck")
	var result = api.execute_merchant_service(deck_id, svc_index)
	if not result.is_empty():
		_refresh_after_service(result)

func _show_blesser_anim(svc: Dictionary) -> void:
	var anim = load("res://blesser_anim.gd").new()
	anim.card_key = _pick_random_owned_card()
	anim.modifier_key = svc.get("bless_pool", [])[randi() % svc.get("bless_pool", []).size()]
	add_child(anim)

	# After animation, call API
	await get_tree().create_timer(2.0).timeout
	var svc_index = _find_service_index("bless_card")
	var result = api.execute_merchant_service(deck_id, svc_index)
	if not result.is_empty():
		_refresh_after_service(result)

func _buy_simple_service(svc: Dictionary, index: int) -> void:
	var result = api.execute_merchant_service(deck_id, index)
	if not result.is_empty():
		_refresh_after_service(result)

func _buy_pack(svc: Dictionary) -> void:
	var result = api.execute_merchant_service(deck_id, _find_service_index("buy_pack"))
	if not result.is_empty():
		_refresh_after_service(result)

func _find_service_index(s_type: String) -> int:
	var services = visit_data.get("services", [])
	for i in range(services.size()):
		if services[i].get("type", "") == s_type:
			return i
	return 0

func _refresh_after_service(result: Dictionary) -> void:
	# Update coins
	var coins_data = await api.get_coins(deck_id)
	_update_coins(coins_data)

	# Refresh merchant
	_load_merchant()

func _update_coins(coins_data: Dictionary) -> void:
	var coins = coins_data.get("coins", 0)
	_coins_label.text = "💰 %d" % coins

func _on_close() -> void:
	emit_signal("closed")
	queue_free()

func _on_contacts() -> void:
	# Show contacts dialog
	var contacts = api.get_contacts(deck_id)
	_show_contacts_dialog(contacts)

func _show_contacts_dialog(contacts: Array) -> void:
	var dialog = Control.new()
	dialog.anchors_preset = PRESET_CENTER
	dialog.size = Vector2(500, 500)
	dialog.mouse_filter = MOUSE_FILTER_STOP
	add_child(dialog)

	var bg = ColorRect.new()
	bg.color = Color(0.1, 0.08, 0.15, 0.98)
	bg.size = Vector2(500, 500)
	bg.anchors_preset = PRESET_FULL_RECT
	dialog.add_child(bg)

	var title = Label.new()
	title.text = "👥 YOUR CONTACTS"
	title.add_theme_font_size_override("font_size", 24)
	title.add_theme_color_override("font_color", Color(0.8, 0.7, 0.9))
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title.position = Vector2(0, 20)
	title.size = Vector2(500, 40)
	dialog.add_child(title)

	var contact_list = VBoxContainer.new()
	contact_list.position = Vector2(30, 80)
	contact_list.size = Vector2(440, 360)
	dialog.add_child(contact_list)

	# Owned contacts
	if contacts.size() > 0:
		var owned_label = Label.new()
		owned_label.text = "OWNED"
		owned_label.add_theme_font_size_override("font_size", 16)
		owned_label.add_theme_color_override("font_color", Color(0.5, 0.8, 0.5))
		owned_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_LEFT
		contact_list.add_child(owned_label)

		for c_id in contacts:
			var c_data = _get_contact_data(c_id)
			var item = _make_contact_item(c_data, true)
			contact_list.add_child(item)

	# Available contacts
	var all_contacts = _get_all_contacts()
	var available_label = Label.new()
	available_label.text = "AVAILABLE"
	available_label.add_theme_font_size_override("font_size", 16)
	available_label.add_theme_color_override("font_color", Color(0.8, 0.6, 0.9))
	available_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_LEFT
	contact_list.add_child(available_label)

	for c_data in all_contacts:
		if c_data.get("id", "") in contacts:
			continue
		var item = _make_contact_item(c_data, false)
		contact_list.add_child(item)

	# Close button
	var close_btn = Button.new()
	close_btn.text = "CLOSE"
	close_btn.add_theme_font_size_override("font_size", 16)
	close_btn.pressed.connect(dialog.queue_free)
	close_btn.position = Vector2(180, 450)
	close_btn.size = Vector2(140, 40)
	dialog.add_child(close_btn)

	add_child(dialog)

func _make_contact_item(c_data: Dictionary, owned: bool) -> Control:
	var item = HBoxContainer.new()
	item.custom_minimum_size = Vector2(0, 50)

	var name_label = Label.new()
	name_label.text = c_data.get("name", "")
	name_label.add_theme_font_size_override("font_size", 16)
	name_label.size = Vector2(200, 30)
	item.add_child(name_label)

	var cost_label = Label.new()
	cost_label.text = "%d💰" % c_data.get("cost", 0)
	cost_label.add_theme_font_size_override("font_size", 14)
	cost_label.add_theme_color_override("font_color", Color(1, 0.85, 0.2))
	cost_label.size = Vector2(80, 30)
	item.add_child(cost_label)

	var desc_label = Label.new()
	desc_label.text = c_data.get("description", "")
	desc_label.add_theme_font_size_override("font_size", 12)
	desc_label.add_theme_color_override("font_color", Color(0.7, 0.7, 0.7))
	desc_label.size = Vector2(200, 30)
	item.add_child(desc_label)

	if not owned:
		var buy_btn = Button.new()
		buy_btn.text = "BUY"
		buy_btn.add_theme_font_size_override("font_size", 14)
		buy_btn.size = Vector2(80, 30)
		buy_btn.pressed.connect(_buy_contact.bind(c_data.get("id", "")))
		item.add_child(buy_btn)
	else:
		var owned_label = Label.new()
		owned_label.text = "✓ OWNED"
		owned_label.add_theme_font_size_override("font_size", 14)
		owned_label.add_theme_color_override("font_color", Color(0.5, 0.8, 0.5))
		owned_label.size = Vector2(100, 30)
		item.add_child(owned_label)

	return item

func _buy_contact(contact_id: String) -> void:
	var result = api.buy_contact(deck_id, contact_id)
	if not result.is_empty():
		# Refresh contacts dialog
		queue_free()
		_on_contacts()

func _get_contact_data(c_id: String) -> Dictionary:
	for c in _get_all_contacts():
		if c.get("id", "") == c_id:
			return c
	return {}

func _get_all_contacts() -> Array:
	return [
		{"id": "contact_fence", "name": "Fence Connection", "cost": 200, "description": "The Fence visits twice as often."},
		{"id": "contact_blesser", "name": "Blesser Connection", "cost": 200, "description": "The Blesser visits twice as often."},
		{"id": "contact_scavenger", "name": "Scavenger Connection", "cost": 150, "description": "The Scavenger visits twice as often."},
		{"id": "discount_all", "name": "Merchant's Guild", "cost": 300, "description": "All merchant prices reduced by 20%."},
		{"id": "extra_service", "name": "Extended Wares", "cost": 250, "description": "Merchants offer one additional service."},
		{"id": "blessing_control", "name": "Guided Blessing", "cost": 300, "description": "Blesser lets you choose which card to bless."},
	]

func _pick_random_owned_card() -> String:
	# In real implementation, fetch from API
	# For now, return a common card
	var common = ["farmer", "knight", "red_ally", "salvager"]
	return common[randi() % common.size()]

func _get_portrait_icon(m_type: String) -> String:
	match m_type:
		"peddler": return "🛒"
		"scavenger": return "🗑️"
		"blesser": return "🔮"
		"fence": return "⛓️"
		"curio": return "🔍"
		"gambler": return "🎲"
		_: return "🧑"

func _get_modifier_desc(mod: String) -> String:
	match mod:
		"mod_plus1": return "+1 Score"
		"mod_delete": return "Remove Card"
		"mod_copy": return "Duplicate Card"
		"mod_reroll": return "Random Transform"
		_: return ""

func _show_error(msg: String) -> void:
	var label = Label.new()
	label.text = msg
	label.add_theme_font_size_override("font_size", 24)
	label.add_theme_color_override("font_color", Color(1, 0.4, 0.4))
	label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	label.position = Vector2(300, 350)
	label.size = Vector2(680, 50)
	add_child(label)
	await get_tree().create_timer(2.0).timeout
	queue_free()