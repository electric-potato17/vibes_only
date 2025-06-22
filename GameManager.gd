# GameManager.gd
class_name GameManager
extends RefCounted

var board_scene: Control
var effects_manager: EffectsManager

func _init(board_ref: Control):
	board_scene = board_ref
	effects_manager = EffectsManager.new(board_ref)

func execute_turn():
	print("=== EXECUTING TURN ===")
	
	var all_player_cards = board_scene.player_left_cards + board_scene.player_right_cards
	
	# Lock all played cards and remember their sections
	for card in board_scene.player_left_cards:
		card.set_locked_section("left")
	
	for card in board_scene.player_right_cards:
		card.set_locked_section("right")
	
	effects_manager.queue_card_effects(all_player_cards)
	effects_manager.execute_queued_effects()
	
	print("=== TURN COMPLETE ===")

func calculate_attack_total():
	board_scene.current_attack_total = 0
	
	# Combine left and right cards in order (left section first, then right section)
	var all_player_cards = board_scene.player_left_cards + board_scene.player_right_cards
	
	print("Calculating attack for ", all_player_cards.size(), " cards:")
	
	for card in all_player_cards:
		var base_attack = card.card_data.get("data", {}).get("attack", 0)
		var temp_bonus = card.get_meta("temp_attack_bonus", 0)
		var total_attack = base_attack + temp_bonus
		
		board_scene.current_attack_total += total_attack
		var card_name = card.card_data.get("data", {}).get("name", "Unknown")
		
		if temp_bonus > 0:
			print("  - ", card_name, ": ", base_attack, " + ", temp_bonus, " = ", total_attack, " attack")
		else:
			print("  - ", card_name, ": ", total_attack, " attack")
	
	print("Total Attack: ", board_scene.current_attack_total)
	
	# Update the counter display
	board_scene.attack_counter_label.text = "Attack: " + str(board_scene.current_attack_total)
