# EffectsManager.gd
class_name EffectsManager
extends RefCounted

var board_scene: Control
var effect_functions: Dictionary = {}
var queued_effects: Array[Callable] = []
var board_state: Dictionary = {}

func _init(board_ref: Control):
	board_scene = board_ref
	setup_effect_functions()

func setup_effect_functions():
	# Map effect names to function callables
	effect_functions["all_green_plus_one"] = Callable(self, "all_green_plus_one")
	effect_functions["heal_all_allies"] = Callable(self, "heal_all_allies")
	effect_functions["damage_enemy_random"] = Callable(self, "damage_enemy_random")
	effect_functions["turn_right_green"] = Callable(self, "effect_turn_right_green")
	effect_functions["score"] = Callable(self, "score")
	effect_functions["buff_left_green"] = Callable(self, "effect_buff_left_green")
	# Add more effects here as needed

func queue_card_effects(all_player_cards: Array[Card]):
	queued_effects.clear()
	
	print("Queueing effects for ", all_player_cards.size(), " cards:")
	
	for card in all_player_cards:
		animate_card(card, "", "scoring")
		await card.get_tree().create_timer(0.8).timeout
		var effects_list = card.card_data.get("data", {}).get("effects", [])
		var card_name = card.card_data.get("data", {}).get("name", "Unknown")
		
		if effects_list.size() > 0:
			print("  - ", card_name, " has effects: ", effects_list)
			
			for effect_name in effects_list:
				if effect_functions.has(effect_name):
					# Create a callable with the card as context
					var effect_callable = effect_functions[effect_name].bind(card)
					queued_effects.append(effect_callable)
					print("    Queued: ", effect_name)
				else:
					print("    ERROR: Unknown effect '", effect_name, "'")

func execute_queued_effects():
	print("Executing ", queued_effects.size(), " effects:")
	
	for i in range(queued_effects.size()):
		var effect = queued_effects[i]
		print("  Executing effect ", i + 1, "/", queued_effects.size())
		
		# Update board state before each effect
		update_board_state()
		
		# Execute the effect
		effect.call()

func update_board_state():
	# Create a comprehensive board state that effects can access
	board_state = {
		"player_left_cards": board_scene.player_left_cards,
		"player_right_cards": board_scene.player_right_cards,
		"enemy_left_cards": board_scene.enemy_left_cards,
		"enemy_right_cards": board_scene.enemy_right_cards,
		"all_player_cards": board_scene.player_left_cards + board_scene.player_right_cards,
		"all_enemy_cards": board_scene.enemy_left_cards + board_scene.enemy_right_cards,
		"current_attack_total": board_scene.current_attack_total,
		"board_scene": board_scene
	}

# EFFECT FUNCTIONS - Each takes the triggering card as parameter
func all_green_plus_one(triggering_card: Card):
	print("Executing all_green_plus_one effect from ", triggering_card.card_data.get("data", {}).get("name", "Unknown"))
	
	var affected_count = 0
	for card in board_state.all_player_cards:
		var card_color = card.card_data.get("data", {}).get("color", "")
		if card_color == "green":
			# Add temporary attack boost
			if not card.has_meta("tmp"):
				card.set_meta("tmp", 0)
			
			card.set_meta("tmp", card.get_meta("tmp") + 1)
			affected_count += 1
			
			var card_name = card.card_data.get("data", {}).get("name", "Unknown")
			print("  +1 attack to ", card_name, " (green card)")
	
	print("  Affected ", affected_count, " green cards")

func heal_all_allies(triggering_card: Card):
	print("Executing heal_all_allies effect from ", triggering_card.card_data.get("data", {}).get("name", "Unknown"))
	# Implement healing logic here
	pass

func damage_enemy_random(triggering_card: Card):
	print("Executing damage_enemy_random effect from ", triggering_card.card_data.get("data", {}).get("name", "Unknown"))
	# Implement random enemy damage here
	pass

func score(triggering_card: Card):
	board_scene.current_attack_total += triggering_card.metadata.get("attack", 1) + triggering_card.metadata.get("tmp", 0)
	pass


# Add these to your EffectsManager
func effect_turn_right_green(triggering_card: Card, board_state: Dictionary):
	"""Turn the card to the right green"""
	var cards_to_right = get_cards_to_right_of(triggering_card, 1)  # Just 1 card to the right
	
	if cards_to_right.size() > 0:
		var target_card = cards_to_right[0]
		var original_color = target_card.get_meta("color", "none")
		
		modify_card_attribute(target_card, "color", "green", "set")
		
		print("Turned ", target_card.card_data.get("data", {}).get("name", "Unknown"), " from ", original_color, " to green")
		
		# Nice visual effect
		animate_card(target_card, "glow_green")
	else:
		print("No card to the right to turn green")

func effect_buff_left_green(triggering_card: Card, board_state: Dictionary):
	"""Add +10 tmp to the card to the left if it's green"""
	var cards_to_left = get_cards_to_left_of(triggering_card, 1)  # Just 1 card to the left
	if cards_to_left.size() > 0:
		var target_card = cards_to_left[0]
		var card_color = target_card.get_meta("color", "")
		
		if card_color == "green":
			modify_card_attribute(target_card, "tmp", 10, "add")
			
			print("Added +10 tmp to green card: ", target_card.card_data.get("data", {}).get("name", "Unknown"))
			
			# Visual feedback for the buff
			animate_card(target_card, "glow_pulse")
		else:
			print("Card to the left is not green (it's ", card_color, "), no buff applied")
	else:
		print("No card to the left to buff")
# Add these helper functions to your EffectsManager or BoardScene

# BASIC PROPERTY FILTERING
func get_cards_with_property(cards: Array[Card], property_name: String, property_value = null) -> Array[Card]:
	"""Get all cards that have a specific property with optional value matching"""
	var matching_cards: Array[Card] = []
	
	for card in cards:
		if not card or not is_instance_valid(card):
			continue
		
		# Check if card has the property
		if card.has_meta(property_name):
			# If no specific value required, just having the property is enough
			if property_value == null:
				matching_cards.append(card)
			# If specific value required, check if it matches
			elif card.get_meta(property_name) == property_value:
				matching_cards.append(card)
	
	return matching_cards

# PLAYER CARD HELPERS
func get_player_cards_with_property(property_name: String, property_value = null) -> Array[Card]:
	"""Get all player cards (left + right sections) with specific property"""
	var all_player_cards = board_scene.player_left_cards + board_scene.player_right_cards
	return get_cards_with_property(all_player_cards, property_name, property_value)

func get_player_left_cards_with_property(property_name: String, property_value = null) -> Array[Card]:
	"""Get player left section cards with specific property"""
	return get_cards_with_property(board_scene.player_left_cards, property_name, property_value)

func get_player_right_cards_with_property(property_name: String, property_value = null) -> Array[Card]:
	"""Get player right section cards with specific property"""
	return get_cards_with_property(board_scene.player_right_cards, property_name, property_value)

# OPPONENT CARD HELPERS
func get_opponent_cards_with_property(property_name: String, property_value = null) -> Array[Card]:
	"""Get all opponent cards (left + right sections) with specific property"""
	var all_enemy_cards = board_scene.enemy_left_cards + board_scene.enemy_right_cards
	return get_cards_with_property(all_enemy_cards, property_name, property_value)

func get_opponent_left_cards_with_property(property_name: String, property_value = null) -> Array[Card]:
	"""Get opponent left section cards with specific property"""
	return get_cards_with_property(board_scene.enemy_left_cards, property_name, property_value)

func get_opponent_right_cards_with_property(property_name: String, property_value = null) -> Array[Card]:
	"""Get opponent right section cards with specific property"""
	return get_cards_with_property(board_scene.enemy_right_cards, property_name, property_value)

# ADVANCED FILTERING
func get_cards_with_multiple_properties(cards: Array[Card], properties: Dictionary) -> Array[Card]:
	"""Get cards that match multiple property requirements"""
	var matching_cards: Array[Card] = []
	
	for card in cards:
		if not card or not is_instance_valid(card):
			continue
		
		var matches_all = true
		for property_name in properties.keys():
			var required_value = properties[property_name]
			
			if not card.has_meta(property_name):
				matches_all = false
				break
			
			if required_value != null and card.get_meta(property_name) != required_value:
				matches_all = false
				break
		
		if matches_all:
			matching_cards.append(card)
	
	return matching_cards

# CONVENIENCE HELPERS FOR COMMON PROPERTIES
func get_player_cards_by_color(color: String) -> Array[Card]:
	"""Get all player cards of specific color"""
	return get_player_cards_with_property("color", color)

func get_opponent_cards_by_color(color: String) -> Array[Card]:
	"""Get all opponent cards of specific color"""
	return get_opponent_cards_with_property("color", color)

func get_player_cards_by_type(card_type: String) -> Array[Card]:
	"""Get all player cards of specific type"""
	return get_player_cards_with_property("type", card_type)

func get_opponent_cards_by_type(card_type: String) -> Array[Card]:
	"""Get all opponent cards of specific type"""
	return get_opponent_cards_with_property("type", card_type)


func get_player_cards_by_name(card_type: String) -> Array[Card]:
	"""Get all player cards of specific type"""
	return get_player_cards_with_property("name", card_type)

func get_opponent_cards_by_name(card_type: String) -> Array[Card]:
	"""Get all opponent cards of specific type"""
	return get_opponent_cards_with_property("name", card_type)

# STAT-BASED FILTERING
func get_player_cards_with_attack_greater_than(min_attack: int) -> Array[Card]:
	"""Get player cards with attack > specified value"""
	var all_player_cards = board_scene.player_left_cards + board_scene.player_right_cards
	var matching_cards: Array[Card] = []
	
	for card in all_player_cards:
		if card and card.has_meta("attack") and card.get_meta("attack") > min_attack:
			matching_cards.append(card)
	
	return matching_cards

func get_opponent_cards_with_health_less_than(max_health: int) -> Array[Card]:
	"""Get opponent cards with health < specified value"""
	var all_enemy_cards = board_scene.enemy_left_cards + board_scene.enemy_right_cards
	var matching_cards: Array[Card] = []
	
	for card in all_enemy_cards:
		if card and card.has_meta("health") and card.get_meta("health") < max_health:
			matching_cards.append(card)
	
	return matching_cards



func get_cards_to_left_of(target_card: Card, max_count: int = -1) -> Array[Card]:
	"""Get cards to the left of target card (same section)"""
	var cards_to_left: Array[Card] = []
	var target_array: Array[Card] = []
	var target_index = -1
	
	# Find which array the target card is in
	if target_card in board_scene.player_left_cards:
		target_array = board_scene.player_left_cards
		target_index = target_array.find(target_card)
	elif target_card in board_scene.player_right_cards:
		target_array = board_scene.player_right_cards
		target_index = target_array.find(target_card)
	elif target_card in board_scene.enemy_left_cards:
		target_array = board_scene.enemy_left_cards
		target_index = target_array.find(target_card)
	elif target_card in board_scene.enemy_right_cards:
		target_array = board_scene.enemy_right_cards
		target_index = target_array.find(target_card)
	
	if target_index > 0:  # If not the leftmost card
		var start_index = max(0, target_index - max_count) if max_count > 0 else 0
		for i in range(start_index, target_index):
			cards_to_left.append(target_array[i])
	
	return cards_to_left

func get_cards_to_right_of(target_card: Card, max_count: int = -1) -> Array[Card]:
	"""Get cards to the right of target card (same section)"""
	var cards_to_right: Array[Card] = []
	var target_array: Array[Card] = []
	var target_index = -1
	
	# Find which array the target card is in
	if target_card in board_scene.player_left_cards:
		target_array = board_scene.player_left_cards
		target_index = target_array.find(target_card)
	elif target_card in board_scene.player_right_cards:
		target_array = board_scene.player_right_cards
		target_index = target_array.find(target_card)
	elif target_card in board_scene.enemy_left_cards:
		target_array = board_scene.enemy_left_cards
		target_index = target_array.find(target_card)
	elif target_card in board_scene.enemy_right_cards:
		target_array = board_scene.enemy_right_cards
		target_index = target_array.find(target_card)
	
	if target_index >= 0 and target_index < target_array.size() - 1:  # If not the rightmost card
		var end_index = min(target_array.size(), target_index + 1 + max_count) if max_count > 0 else target_array.size()
		for i in range(target_index + 1, end_index):
			cards_to_right.append(target_array[i])
	
	return cards_to_right

func get_adjacent_cards(target_card: Card) -> Array[Card]:
	"""Get cards immediately adjacent (left and right) to target card"""
	var adjacent_cards: Array[Card] = []
	adjacent_cards.append_array(get_cards_to_left_of(target_card, 1))
	adjacent_cards.append_array(get_cards_to_right_of(target_card, 1))
	return adjacent_cards

func get_cards_in_range(target_card: Card, range_left: int, range_right: int) -> Array[Card]:
	"""Get cards within specified range of target card"""
	var cards_in_range: Array[Card] = []
	cards_in_range.append_array(get_cards_to_left_of(target_card, range_left))
	cards_in_range.append_array(get_cards_to_right_of(target_card, range_right))
	return cards_in_range

func get_cards_opposite_section(target_card: Card) -> Array[Card]:
	"""Get all cards in the section opposite to target card"""
	if target_card in board_scene.player_left_cards:
		return board_scene.enemy_left_cards.duplicate()
	elif target_card in board_scene.player_right_cards:
		return board_scene.enemy_right_cards.duplicate()
	elif target_card in board_scene.enemy_left_cards:
		return board_scene.player_left_cards.duplicate()
	elif target_card in board_scene.enemy_right_cards:
		return board_scene.player_right_cards.duplicate()
	
	return []

# METADATA MANIPULATION HELPERS

func modify_card_attribute(card: Card, attribute_name: String, modification_value, operation: String = "add"):
	"""Modify a specific attribute in card's metadata"""
	if not card or not is_instance_valid(card):
		return
	
	var current_value = card.get_meta(attribute_name, 0)
	var new_value
	
	match operation:
		"add":
			new_value = current_value + modification_value
		"subtract":
			new_value = current_value - modification_value
		"multiply":
			new_value = current_value * modification_value
		"divide":
			new_value = current_value / modification_value if modification_value != 0 else current_value
		"set":
			new_value = modification_value
		"max":
			new_value = max(current_value, modification_value)
		"min":
			new_value = min(current_value, modification_value)
		_:
			print("Unknown operation: ", operation)
			return
	
	card.set_meta(attribute_name, new_value)
	print("Modified ", card.card_data.get("data", {}).get("name", "Unknown"), "'s ", attribute_name, " from ", current_value, " to ", new_value)

func modify_multiple_cards_attribute(cards: Array[Card], attribute_name: String, modification_value, operation: String = "add"):
	"""Modify same attribute on multiple cards"""
	for card in cards:
		modify_card_attribute(card, attribute_name, modification_value, operation)

# EFFECT APPENDING HELPERS

func append_effect_to_card(target_card: Card, new_effect_name: String):
	"""Add a new effect to a card's effects list"""
	if not target_card or not is_instance_valid(target_card):
		return
	
	var current_effects = target_card.get_meta("effects", [])
	if current_effects is Array:
		current_effects.append(new_effect_name)
		target_card.set_meta("effects", current_effects)
		print("Added effect '", new_effect_name, "' to ", target_card.card_data.get("data", {}).get("name", "Unknown"))
	else:
		# Convert to array if it wasn't already
		target_card.set_meta("effects", [new_effect_name])

func remove_effect_from_card(target_card: Card, effect_name: String):
	"""Remove an effect from a card's effects list"""
	if not target_card or not is_instance_valid(target_card):
		return
	
	var current_effects = target_card.get_meta("effects", [])
	if current_effects is Array and effect_name in current_effects:
		current_effects.erase(effect_name)
		target_card.set_meta("effects", current_effects)
		print("Removed effect '", effect_name, "' from ", target_card.card_data.get("data", {}).get("name", "Unknown"))

func append_effect_to_multiple_cards(cards: Array[Card], new_effect_name: String):
	"""Add same effect to multiple cards"""
	for card in cards:
		append_effect_to_card(card, new_effect_name)

func replace_card_effect(target_card: Card, old_effect: String, new_effect: String):
	"""Replace one effect with another on a card"""
	remove_effect_from_card(target_card, old_effect)
	append_effect_to_card(target_card, new_effect)

# COMBINED HELPER FUNCTIONS

func buff_adjacent_allies(target_card: Card, stat_name: String, buff_amount: int):
	"""Buff adjacent allied cards"""
	var adjacent = get_adjacent_cards(target_card)
	var allied_adjacent: Array[Card] = []
	
	# Filter for allies only (same team as target card)
	var target_is_player = target_card in (board_scene.player_left_cards + board_scene.player_right_cards)
	
	for card in adjacent:
		var card_is_player = card in (board_scene.player_left_cards + board_scene.player_right_cards)
		if card_is_player == target_is_player:  # Same team
			allied_adjacent.append(card)
	
	modify_multiple_cards_attribute(allied_adjacent, stat_name, buff_amount, "add")

func spread_effect_in_range(origin_card: Card, effect_name: String, left_range: int, right_range: int):
	"""Give an effect to all cards within range"""
	var cards_in_range = get_cards_in_range(origin_card, left_range, right_range)
	append_effect_to_multiple_cards(cards_in_range, effect_name)
# Add this to your EffectsManager class

# Dictionary mapping animation names to their function names and default parameters
var animation_catalog = {
	"shake_card": {"func": "shake_card", "params": []},
	"glow_pulse": {"func": "glow_pulse", "params": []},
	"glow_gold": {"func": "glow_pulse", "params": [0.4, Color.GOLD]},
	"glow_red": {"func": "glow_pulse", "params": [0.4, Color.RED]},
	"glow_green": {"func": "glow_pulse", "params": [0.4, Color.GREEN]},
	"float_highlight": {"func": "float_highlight", "params": []},
	"spin_flip": {"func": "spin_flip", "params": []},
	"bounce_entrance": {"func": "bounce_entrance", "params": []},
	"wobbly_jelly": {"func": "wobbly_jelly", "params": []},
	"fade_ghost": {"func": "fade_ghost", "params": []},
	"electric_buzz": {"func": "electric_buzz", "params": []},
	"melt_away": {"func": "melt_away", "params": []},
	"explosion_burst": {"func": "explosion_burst", "params": []},
	"typewriter_reveal": {"func": "typewriter_reveal", "params": []},
	"pendulum_swing": {"func": "pendulum_swing", "params": []},
	"matrix_glitch": {"func": "matrix_glitch", "params": []},
	"rubber_band_snap": {"func": "rubber_band_snap", "params": []},
	"spiral_tornado": {"func": "spiral_tornado", "params": []},
	"bubble_pop": {"func": "bubble_pop", "params": []},
	"teleport_blink": {"func": "teleport_blink", "params": []},
	"liquid_wave": {"func": "liquid_wave", "params": []},
	"origami_fold": {"func": "origami_fold", "params": []},
	"heartbeat_pulse": {"func": "heartbeat_pulse", "params": []}
}

# Categorized animations for easy random selection
var animation_categories = {
	"scoring": ["shake_card", "glow_gold", "float_highlight", "heartbeat_pulse"],
	"destruction": ["melt_away", "explosion_burst", "fade_ghost", "bubble_pop"],
	"power": ["explosion_burst", "spiral_tornado", "electric_buzz", "matrix_glitch"],
	"magical": ["spiral_tornado", "teleport_blink", "origami_fold", "glow_pulse"],
	"gentle": ["wobbly_jelly", "float_highlight", "liquid_wave", "heartbeat_pulse"],
	"dramatic": ["spin_flip", "explosion_burst", "rubber_band_snap", "pendulum_swing"]
}

func animate_card(card: Card, animation_name: String = "", category: String = ""):
	"""Play animation on card using dynamic function calls"""
	if not card or not card.is_inside_tree():
		print("Invalid card for animation")
		return
	
	var chosen_animation = animation_name
	
	# Choose by category if specified
	if category != "" and category in animation_categories:
		var category_animations = animation_categories[category]
		chosen_animation = category_animations[randi() % category_animations.size()]
	
	# If no animation specified or invalid, pick random
	if chosen_animation == "" or not chosen_animation in animation_catalog:
		if chosen_animation != "":
			print("Animation '", chosen_animation, "' not found. Picking random.")
		var all_animations = animation_catalog.keys()
		chosen_animation = all_animations[randi() % all_animations.size()]
	
	# Get animation data
	var anim_data = animation_catalog[chosen_animation]
	var function_name = anim_data["func"]
	var params = anim_data["params"]
	
	print("Playing animation: ", chosen_animation, " (", function_name, ") on card: ", card)
	
	# Call the function dynamically
	if params.size() == 0:
		card.call(function_name)
	else:
		card.callv(function_name, params)

# Convenience functions using categories
func animate_scoring_card(card: Card):
	animate_card(card, "", "scoring")

func animate_destruction(card: Card):
	animate_card(card, "", "destruction")

func animate_power_effect(card: Card):
	animate_card(card, "", "power")

func animate_magical_effect(card: Card):
	animate_card(card, "", "magical")

# Get random animation from category
func get_random_animation(category: String = "") -> String:
	if category != "" and category in animation_categories:
		var category_animations = animation_categories[category]
		return category_animations[randi() % category_animations.size()]
	else:
		var all_animations = animation_catalog.keys()
		return all_animations[randi() % all_animations.size()]
