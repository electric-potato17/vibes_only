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
