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
