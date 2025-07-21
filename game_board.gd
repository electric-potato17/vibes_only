# BoardScene.gd
extends Control

# Card arrays
var hand_cards: Array[Card] = []
var player_cards: Array[Card] = []
var enemy_cards: Array[Card] = []

var player_draw_limit: int = 2

# UI Elements
var player_area: Control
var enemy_area: Control
var play_button: Button
var attack_counter_label: Label

# Game state
var hand_center_x: float
var hand_y: float
var dragging_card: Card = null
var current_attack_total: int = 0
var enemy_attack_total: int = 0
var game_manager: GameManager

# Settings
var section_max_cards: int = 10
var card_overlap_spacing: int = 45

# Add these variables at the top with your other declarations:
var deck: Deck
var draw_button: Button
var deck_info_label: Label
var max_hand_size: int = 10

var opponent: Opponent
var opponent_info_label: Label

var is_turn_processing: bool = false
var original_play_button_color: Color
var original_hand_modulate: Color

var max_cards_per_turn: int = 3
var player_cards_played_this_turn: int = 0
var opponent_cards_played_this_turn: int = 0

# UI element to show remaining plays
var player_plays_label: Label

func _ready():
	# Initialize deck FIRST
	var farmer_deck: Array[String] = [
		"farmer", "farmer", "farmer", "farmer", "farmer",
		"fisher", "fisher", "fisher", "fertilizer", "tractor",
		"tractor", "dog", "cowboy", "appletree", 
		"gatherer","gatherer", "gatherer", 
		"glassplant", "glassplant", "glassplant"
	]
	deck = Deck.new()
	
	# Initialize opponent
	opponent = Opponent.new(self)
	
	# Initialize game manager
	game_manager = GameManager.new(self)
	
	# Set up hand position
	hand_center_x = get_viewport().get_visible_rect().size.x / 2
	hand_y = get_viewport().get_visible_rect().size.y - 10
	
	# Create play areas and UI
	setup_play_areas()
	setup_ui()
	
	# Create starting hand FROM DECK
	create_starting_hand()
	
	# Store original colors
	original_play_button_color = play_button.modulate
	original_hand_modulate = modulate  # Or Color.WHITE if you prefer

func reset():
	deck = Deck.new()
	
	# Initialize opponent
	opponent = Opponent.new(self)
	# Initialize game manager
	game_manager = GameManager.new(self)
	
	# Set up hand position
	destroy_all_cards()
	hand_center_x = get_viewport().get_visible_rect().size.x / 2
	hand_y = get_viewport().get_visible_rect().size.y - 10
	# Create play areas and UI
	setup_play_areas()
	setup_ui()
	
	# Create starting hand FROM DECK
	create_starting_hand()

func create_starting_hand():
	# Draw initial hand from deck instead of random selection
	var starting_hand_size = 6
	
	for i in range(starting_hand_size):
		if deck.can_draw():
			draw_card_to_hand()
		else:
			print("Not enough cards in deck for starting hand!")
			break
			
			
func draw_card_to_hand():
	"""Draw one card from deck to hand"""
	if hand_cards.size() >= max_hand_size:
		print("Hand is full! Cannot draw more cards.")
		return false
	
	if not deck.can_draw():
		print("Deck is empty! Cannot draw cards.")
		return false
	
	var card_key = deck.draw_card()
	if card_key != "":
		var card = Card.new(card_key)
		hand_cards.append(card)
		add_child(card)
		arrange_hand()
		update_deck_info()
		return true
	
	return false

func update_deck_info():
	"""Update the deck information display"""
	var info = deck.get_deck_info()
	deck_info_label.text = "Deck: " + str(info.remaining) + "/" + str(info.total_cards)

func _on_draw_button_pressed():
	print("DRAW button pressed!")
	var success = draw_card_to_hand()
	if not success:
		if hand_cards.size() >= max_hand_size:
			print("Hand is full!")
		elif not deck.can_draw():
			print("Deck is empty!")

func setup_ui():
	var screen_size = get_viewport().get_visible_rect().size
	
	# Play Button (bottom right)
	play_button = Button.new()
	play_button.text = "PLAY"
	play_button.size = Vector2(100, 50)
	play_button.position = Vector2(screen_size.x - 120, screen_size.y - 70)
	play_button.pressed.connect(_on_play_button_pressed)
	add_child(play_button)
	
	# Draw Button (next to play button)
	#draw_button = Button.new()
	#draw_button.text = "DRAW"
	#draw_button.size = Vector2(100, 50)
	#draw_button.position = Vector2(screen_size.x - 240, screen_size.y - 70)
	#draw_button.pressed.connect(_on_draw_button_pressed)
	#add_child(draw_button)
	
	# Attack Counter (bottom left)
	attack_counter_label = Label.new()
	attack_counter_label.text = "Attack: 0"
	attack_counter_label.position = Vector2(20, screen_size.y - 70)
	attack_counter_label.add_theme_font_size_override("font_size", 24)
	attack_counter_label.add_theme_color_override("font_color", Color.WHITE)
	add_child(attack_counter_label)
	
	# Deck Info (bottom left, below attack counter)
	deck_info_label = Label.new()
	deck_info_label.text = "Deck: 0/0"
	deck_info_label.position = Vector2(20, screen_size.y - 40)
	deck_info_label.add_theme_font_size_override("font_size", 18)
	deck_info_label.add_theme_color_override("font_color", Color.LIGHT_GRAY)
	add_child(deck_info_label)
	
	player_plays_label = Label.new()
	player_plays_label.text = "Plays: 3/3"
	player_plays_label.position = Vector2(screen_size.x / 2 - 50, screen_size.y - 50)
	player_plays_label.add_theme_font_size_override("font_size", 20)
	player_plays_label.add_theme_color_override("font_color", Color.WHITE)
	add_child(player_plays_label)
	
	# Update initially
	update_plays_display()
	
	# Update deck info initially
	update_deck_info()
	update_opponent_info()

func update_opponent_info():
	"""Update opponent information display"""
	var info = opponent.get_hand_info()
	#.text = "Opponent: " + str(info.hand_size) + " cards, Deck: " + str(info.deck_remaining)



func disable_player_input():
	"""Disable all player interactions during turn processing"""
	is_turn_processing = true
	
	# Gray out and disable play button
	play_button.disabled = true
	play_button.modulate = Color.GRAY
	
	# Gray out hand cards
	for card in hand_cards:
		card.modulate = Color.GRAY
		card.mouse_filter = Control.MOUSE_FILTER_IGNORE  # Prevent clicking
	
	# Gray out draw button if you have one
	if draw_button:
		draw_button.disabled = true
		draw_button.modulate = Color.GRAY
	
	print("Player input disabled")

func enable_player_input():
	"""Re-enable player interactions after turn processing"""
	is_turn_processing = false
	
	# Restore play button
	play_button.disabled = false
	play_button.modulate = original_play_button_color
	
	# Restore hand cards
	for card in hand_cards:
		card.modulate = Color.WHITE
		card.mouse_filter = Control.MOUSE_FILTER_PASS  # Allow clicking again
	
	# Restore draw button
	if draw_button:
		draw_button.disabled = false
		draw_button.modulate = Color.WHITE
	
	print("Player input enabled")

func _on_play_button_pressed():
	if is_turn_processing:
		print("Turn already processing!")
		return
	
	print("PLAY button pressed!")
	disable_player_input()

	print("PLAY button pressed!")
	await game_manager.execute_turn()
	await opponent.take_turn()
	update_opponent_info()
	enable_player_input()

func setup_play_areas():
	var screen_size = get_viewport().get_visible_rect().size
	var section_width = screen_size.x - 100  # Much wider for 10 cards
	var section_height = 140
	
	# Player area (bottom)
	var player_y = screen_size.y - 400
	player_area = create_play_area(Vector2(50, player_y), Vector2(section_width, section_height), Color(0.7, 0.9, 0.7, 0.8))
	
	# Enemy area (top) 
	var enemy_y = 80
	enemy_area = create_play_area(Vector2(50, enemy_y), Vector2(section_width, section_height), Color(0.9, 0.7, 0.7, 0.8))
	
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

# Add to BoardScene:
func remove_card_from_arrays(card: Card):
	"""Remove card from all managed arrays"""
	var removed_from_player = false
	var removed_from_enemy = false
	
	var player_index = player_cards.find(card)
	if player_index >= 0:
		player_cards.remove_at(player_index)
		removed_from_player = true
	
	var enemy_index = enemy_cards.find(card)
	if enemy_index >= 0:
		enemy_cards.remove_at(enemy_index)
		removed_from_enemy = true
	
	var hand_index = hand_cards.find(card)
	if hand_index >= 0:
		hand_cards.remove_at(hand_index)
		arrange_hand()
	
	# Rearrange affected sections
	if removed_from_player:
		arrange_section(player_cards, player_area)
	if removed_from_enemy:
		arrange_section(enemy_cards, enemy_area)

# DRAG AND DROP FUNCTIONS
func on_card_drag_start(card: Card):
	var board = get_parent()
	if board and board.has_method("is_turn_processing") and board.is_turn_processing:
		print("Cannot drag during turn processing")
		return
	dragging_card = card
	remove_card_from_current_location(card)

func remove_card_from_current_location(card: Card):
	var index = hand_cards.find(card)
	if index >= 0:
		hand_cards.remove_at(index)
		arrange_hand()
		return
	
	index = player_cards.find(card)
	if index >= 0:
		player_cards.remove_at(index)
		arrange_section(player_cards, player_area)
		player_cards_played_this_turn -=1
		print("cptt", player_cards_played_this_turn)

		return
		
func on_card_drag_end(card: Card):
	dragging_card = null
	var mouse_pos = get_global_mouse_position()
	
	if card.get_locked_section() != "":
		# For locked cards, normalize the release position to their locked section
		var normalized_pos: Vector2
		
		if card.get_locked_section() == "player":
			# Clamp to player section bounds
			var rect = Rect2(player_area.global_position, player_area.size)
			normalized_pos = Vector2(
				clamp(mouse_pos.x, rect.position.x, rect.position.x + rect.size.x),
				clamp(mouse_pos.y, rect.position.y, rect.position.y + rect.size.y)
			)
			# Treat as if dropped in player section
			add_card_to_section(card, player_cards, player_area)
			
		elif card.get_locked_section() == "enemy":
			# Clamp to enemy section bounds
			var enemy_rect = Rect2(enemy_area.global_position, enemy_area.size)
			normalized_pos = Vector2(
				clamp(mouse_pos.x, enemy_rect.position.x, enemy_rect.position.x + enemy_rect.size.x),
				clamp(mouse_pos.y, enemy_rect.position.y, enemy_rect.position.y + enemy_rect.size.y)
			)
			# Treat as if dropped in enemy section
			add_card_to_section(card, enemy_cards, enemy_area)
	else:
		# Normal unlocked card behavior
		var player_rect = Rect2(player_area.global_position, player_area.size)
		
		if player_rect.has_point(mouse_pos) and player_cards.size() < section_max_cards and can_player_play_card():
			if use_player_play():  # This increments the counter:
				add_card_to_section(card, player_cards, player_area)
			else:
				# Return to hand if we couldn't use a play
				hand_cards.append(card)
				arrange_hand()
				player_plays_label.modulate = Color.RED
				var tween = create_tween()
				tween.tween_property(player_plays_label, "modulate", Color.WHITE, 0.5)
		else:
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


func destroy_all_cards(animate: bool = true):
	"""Remove all cards from all positions"""
	print("Destroying all cards...")
	
	# Combine all card arrays
	var all_card_arrays = [
		player_cards,
		enemy_cards, 
	]
	
	for card_array in all_card_arrays:
		await destroy_cards_in_array(card_array, animate)

func destroy_cards_in_array(card_array: Array[Card], animate: bool = true):
	"""Destroy all cards in a specific array"""
	if card_array.size() == 0:
		return
	
	print("Destroying ", card_array.size(), " cards")
	
	# Loop through array backwards to avoid index issues
	for i in range(card_array.size() - 1, -1, -1):
		var card = card_array[i]
		if card and is_instance_valid(card):
			if animate:
				card.destroy_card()  # Animated removal
				await get_tree().create_timer(0.06).timeout  # Small delay between destroys
			else:
				card.banish_card()  # Instant removal
	
	# Clear the array
	card_array.clear()
	
	# Add these functions to your BoardScene

func can_player_play_card() -> bool:
	"""Check if player can play another card this turn"""
	return player_cards_played_this_turn < max_cards_per_turn

func can_opponent_play_card() -> bool:
	"""Check if opponent can play another card this turn"""
	return opponent_cards_played_this_turn < max_cards_per_turn

func use_player_play():
	"""Use one of the player's plays for this turn"""
	if can_player_play_card():
		player_cards_played_this_turn += 1
		update_plays_display()
		print("Player used play: ", player_cards_played_this_turn, "/", max_cards_per_turn)
		return true
	else:
		print("Player is out of plays this turn!")
		return false

func use_opponent_play():
	"""Use one of the opponent's plays for this turn"""
	if can_opponent_play_card():
		opponent_cards_played_this_turn += 1
		print("Opponent used play: ", opponent_cards_played_this_turn, "/", max_cards_per_turn)
		return true
	else:
		print("Opponent is out of plays this turn!")
		return false

func update_plays_display():
	"""Update the UI to show remaining plays"""
	var remaining = max_cards_per_turn - player_cards_played_this_turn

	player_plays_label.text = "Plays: " + str(remaining) + "/" + str(max_cards_per_turn)
	
	# Change color based on remaining plays
	if remaining <= 0:
		player_plays_label.add_theme_color_override("font_color", Color.RED)
	elif remaining == 1:
		player_plays_label.add_theme_color_override("font_color", Color.YELLOW)
	else:
		player_plays_label.add_theme_color_override("font_color", Color.WHITE)

func reset_turn_plays():
	"""Reset play counters for new turn"""
	player_cards_played_this_turn = 0

	opponent_cards_played_this_turn = 0
	update_plays_display()
	print("Play counters reset for new turn")

func increase_max_plays(amount: int = 1):
	"""Increase the maximum plays per turn (for upgrades/progression)"""
	max_cards_per_turn += amount
	update_plays_display()
	print("Max plays per turn increased to: ", max_cards_per_turn)
