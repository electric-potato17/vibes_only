# BoardScene.gd
extends Control

# Card arrays
var hand_cards: Array[Card] = []
var player_left_cards: Array[Card] = []
var player_right_cards: Array[Card] = []
var enemy_left_cards: Array[Card] = []
var enemy_right_cards: Array[Card] = []

# UI Elements
var player_left_area: Control
var player_right_area: Control
var enemy_left_area: Control
var enemy_right_area: Control
var play_button: Button
var attack_counter_label: Label

# Game state
var hand_center_x: float
var hand_y: float
var dragging_card: Card = null
var current_attack_total: int = 0
var game_manager: GameManager

# Settings
var section_max_cards: int = 7
var card_overlap_spacing: int = 45

func _ready():
	# Initialize game manager
	game_manager = GameManager.new(self)
	
	# Set up hand position
	hand_center_x = get_viewport().get_visible_rect().size.x / 2
	hand_y = get_viewport().get_visible_rect().size.y - 10
	
	# Create play areas and UI
	setup_play_areas()
	setup_ui()
	
	# Create starting hand
	create_starting_hand()

func create_starting_hand():
	var card_keys = ["farmer", 
	"fisher", "scientist", "meditator", "soldier", "snakecharmer", "gatherer", 
	"coolalien", "fertilizer", "coalplant", "tractor", "school", "radioactiveguy","pirate",
	"officer", "mechanic", "mayor", "gatherer", "foodplate","fezsnake","armory","appletree"]
	
	for i in range(6):
		var random_int = randi_range(0, len(card_keys))
		var card = Card.new(card_keys[random_int % card_keys.size()])
		hand_cards.append(card)
		add_child(card)
	
	arrange_hand()

func setup_ui():
	var screen_size = get_viewport().get_visible_rect().size
	
	# Play Button (bottom right)
	play_button = Button.new()
	play_button.text = "PLAY"
	play_button.size = Vector2(100, 50)
	play_button.position = Vector2(screen_size.x - 120, screen_size.y - 70)
	play_button.pressed.connect(_on_play_button_pressed)
	add_child(play_button)
	
	# Attack Counter (bottom left)
	attack_counter_label = Label.new()
	attack_counter_label.text = "Attack: 0"
	attack_counter_label.position = Vector2(20, screen_size.y - 50)
	attack_counter_label.add_theme_font_size_override("font_size", 24)
	attack_counter_label.add_theme_color_override("font_color", Color.WHITE)
	add_child(attack_counter_label)

func _on_play_button_pressed():
	print("PLAY button pressed!")
	game_manager.execute_turn()

func setup_play_areas():
	var screen_size = get_viewport().get_visible_rect().size
	var section_width = (screen_size.x - 150) / 2
	var section_height = 140
	
	# Player sections (bottom)
	var player_y = screen_size.y - 400
	
	player_left_area = create_play_area(Vector2(50, player_y), Vector2(section_width, section_height), Color(0.7, 0.9, 0.7, 0.8))
	player_right_area = create_play_area(Vector2(75 + section_width, player_y), Vector2(section_width, section_height), Color(0.7, 0.9, 0.7, 0.8))
	
	# Enemy sections (top)
	var enemy_y = 80
	
	enemy_left_area = create_play_area(Vector2(50, enemy_y), Vector2(section_width, section_height), Color(0.9, 0.7, 0.7, 0.8))
	enemy_right_area = create_play_area(Vector2(75 + section_width, enemy_y), Vector2(section_width, section_height), Color(0.9, 0.7, 0.7, 0.8))

func create_play_area(pos: Vector2, size: Vector2, color: Color) -> Control:
	var area = Control.new()
	area.position = pos
	area.size = size
	
	var bg = ColorRect.new()
	bg.color = color
	bg.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	area.add_child(bg)
	
	add_child(area)
	return area

# CARD ARRANGEMENT FUNCTIONS
func arrange_hand():
	var num_cards = hand_cards.size()
	if num_cards == 0:
		return
	
	# Fan settings
	var card_spacing = 60
	var max_angle = 9
	var arc_height = 20
	
	# Calculate positions
	var total_width = (num_cards - 1) * card_spacing
	var start_x = hand_center_x - total_width / 2
	
	for i in range(num_cards):
		var card = hand_cards[i]
		
		# Calculate position
		var x = start_x + i * card_spacing
		var y = hand_y
		
		# Add arc effect
		var center_offset = float(i) - float(num_cards - 1) / 2.0
		var normalized_offset = center_offset / max(float(num_cards - 1), 1.0) * 2.0
		y -= arc_height * (1.0 - abs(normalized_offset))
		
		# Calculate rotation
		var angle_per_card = max_angle * 2.0 / max(num_cards - 1, 1)
		var rotation_degrees = -max_angle + i * angle_per_card
		
		# Apply transforms
		card.position = Vector2(x - card.size.x / 2, y - card.size.y)
		card.rotation_degrees = rotation_degrees
		card.z_index = i

func arrange_section(card_array: Array[Card], play_area: Control):
	var num_cards = card_array.size()
	if num_cards == 0:
		return
	
	# Determine spacing
	var card_width = 80
	var available_width = play_area.size.x - 20
	var ideal_spacing = card_width + 10
	var actual_spacing = ideal_spacing
	
	# Use overlap if too many cards
	if num_cards * ideal_spacing > available_width:
		actual_spacing = max(card_overlap_spacing, available_width / max(num_cards, 1))
	
	# Calculate starting position
	var total_width = (num_cards - 1) * actual_spacing
	var start_x = (play_area.size.x - total_width) / 2
	
	for i in range(num_cards):
		var card = card_array[i]
		var x = play_area.position.x + start_x + i * actual_spacing
		var y = play_area.position.y + play_area.size.y / 2 - card.size.y / 2
		
		card.position = Vector2(x, y)
		card.rotation = 0
		card.z_index = i

# DRAG AND DROP FUNCTIONS
func on_card_drag_start(card: Card):
	dragging_card = card
	remove_card_from_current_location(card)

func remove_card_from_current_location(card: Card):
	var index = hand_cards.find(card)
	if index >= 0:
		hand_cards.remove_at(index)
		arrange_hand()
		return
	
	index = player_left_cards.find(card)
	if index >= 0:
		player_left_cards.remove_at(index)
		arrange_section(player_left_cards, player_left_area)
		return
		
	index = player_right_cards.find(card)
	if index >= 0:
		player_right_cards.remove_at(index)
		arrange_section(player_right_cards, player_right_area)
		return

func on_card_drag_end(card: Card):
	dragging_card = null
	var mouse_pos = get_global_mouse_position()
	
	# Check drop zones
	var player_left_rect = Rect2(player_left_area.global_position, player_left_area.size)
	var player_right_rect = Rect2(player_right_area.global_position, player_right_area.size)
	
	if player_left_rect.has_point(mouse_pos) and player_left_cards.size() < section_max_cards:
		add_card_to_section(card, player_left_cards, player_left_area)
	elif player_right_rect.has_point(mouse_pos) and player_right_cards.size() < section_max_cards:
		add_card_to_section(card, player_right_cards, player_right_area)
	else:
		# Return to hand
		hand_cards.append(card)
		arrange_hand()

func add_card_to_section(card: Card, card_array: Array[Card], play_area: Control):
	card_array.append(card)
	arrange_section(card_array, play_area)

# UTILITY FUNCTIONS
func add_card_to_hand(card_key: String):
	var card = Card.new(card_key)
	hand_cards.append(card)
	add_child(card)
	arrange_hand()

func remove_card_from_hand(card: Card):
	var index = hand_cards.find(card)
	if index >= 0:
		hand_cards.remove_at(index)
		card.queue_free()
		arrange_hand()

func _unhandled_input(event):
	if event is InputEventMouseButton and event.pressed:
		for card in hand_cards:
			if card.dialogue_box:
				card.hide_dialogue()
