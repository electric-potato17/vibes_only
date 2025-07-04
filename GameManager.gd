# GameManager.gd
class_name GameManager
extends RefCounted

var board_scene: Control
var effects_manager: EffectsManager
var is_game_over: bool = false
var game_over_overlay: Control

func _init(board_ref: Control):
	board_scene = board_ref
	effects_manager = EffectsManager.new(board_ref)

func execute_turn():
	print("=== EXECUTING TURN ===")
	
	# Lock all played cards
	for card in board_scene.player_cards:
		card.set_locked_section("player")
	
	for card in board_scene.enemy_cards:
		card.set_locked_section("enemy")
	
	print("GO INTO Q WITH ",board_scene.player_cards )
	await effects_manager.queue_card_effects(board_scene.player_cards)
	await effects_manager.execute_queued_effects()
	
	print("=== TURN COMPLETE ===")
	print("GO INTO Q WITH ",board_scene.enemy_cards )

	await effects_manager.queue_card_effects(board_scene.enemy_cards)
	await effects_manager.execute_queued_effects()
	
	print("GO INTO EXP WITH ",board_scene.enemy_cards )

	effects_manager.expire_cards(board_scene.enemy_cards)
	print("GO INTO EXP WITH ",board_scene.player_cards )

	effects_manager.expire_cards(board_scene.player_cards)

	board_scene.reset_turn_plays()

	print("=== TURN COMPLETE ===")
	if board_scene.current_attack_total > 20:
		trigger_game_over()
	elif board_scene.enemy_attack_total > 20:
		trigger_game_over()
	else:
		for i in board_scene.player_draw_limit:
			var success = board_scene.draw_card_to_hand()
		  
			if not success:
				if board_scene.hand_cards.size() >= board_scene.max_hand_size:
					print("Hand is full!")
				elif not board_scene.deck.can_draw():
					print("Deck is empty!")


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

# Alternative: Simple overlay approach

func trigger_game_over():
	"""Handle game over with simple overlay and buttons"""
	is_game_over = true
	
	# Randomly decide victory or defeat
	var is_victory = randi() % 2 == 0  # 50/50 chance
	var result_text = "VICTORY!" if is_victory else "DEFEAT!"
	var final_score = board_scene.current_attack_total if board_scene else 0
	
	print("Game Over! Result: ", result_text, " Score: ", final_score)
	
	# Create dark overlay background
	var overlay = ColorRect.new()
	overlay.color = Color(0, 0, 0, 0.8)  # Dark semi-transparent
	overlay.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	overlay.name = "GameOverOverlay"
	
	# Create main container for centering
	var center_container = CenterContainer.new()
	center_container.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	
	# Create content panel
	var panel = VBoxContainer.new()
	panel.add_theme_constant_override("separation", 30)
	
	# Game over title
	var title_label = Label.new()
	title_label.text = "GAME OVER"
	title_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title_label.add_theme_font_size_override("font_size", 48)
	title_label.add_theme_color_override("font_color", Color.WHITE)
	
	# Result label
	var result_label = Label.new()
	result_label.text = result_text
	result_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	result_label.add_theme_font_size_override("font_size", 36)
	if is_victory:
		result_label.add_theme_color_override("font_color", Color.GOLD)
	else:
		result_label.add_theme_color_override("font_color", Color.CRIMSON)
	
	# Score label
	var score_label = Label.new()
	score_label.text = "Final Score: " + str(final_score)
	score_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	score_label.add_theme_font_size_override("font_size", 24)
	score_label.add_theme_color_override("font_color", Color.WHITE)
	
	# Button container
	var button_container = HBoxContainer.new()
	button_container.alignment = BoxContainer.ALIGNMENT_CENTER
	button_container.add_theme_constant_override("separation", 40)
	
	# Play Again button
	var play_again_btn = Button.new()
	play_again_btn.text = "Play Again"
	play_again_btn.custom_minimum_size = Vector2(150, 50)
	play_again_btn.add_theme_font_size_override("font_size", 20)
	play_again_btn.pressed.connect(play_again)
	
	# Main Menu button
	var main_menu_btn = Button.new()
	main_menu_btn.text = "Main Menu"
	main_menu_btn.custom_minimum_size = Vector2(150, 50)
	main_menu_btn.add_theme_font_size_override("font_size", 20)
	main_menu_btn.pressed.connect(main_menu)
	
	# Add buttons to container
	button_container.add_child(play_again_btn)
	button_container.add_child(main_menu_btn)
	
	# Add everything to panel
	panel.add_child(title_label)
	panel.add_child(result_label)
	panel.add_child(score_label)
	panel.add_child(button_container)
	
	# Add to containers
	center_container.add_child(panel)
	overlay.add_child(center_container)
	
	# Add overlay to scene
	board_scene.add_child(overlay)
	game_over_overlay = overlay

func _input(event):
	"""Handle input during game over"""
	if is_game_over and game_over_overlay:
		if event.is_action_pressed("ui_accept"):  # SPACE key
			play_again()
		elif event.is_action_pressed("ui_cancel"):  # ESC key
			main_menu()

func play_again():
	"""Reset and start new game"""
	print("Player chose to play again")
	
	# Remove overlay
	if game_over_overlay:
		game_over_overlay.queue_free()
		game_over_overlay = null
	
	# Reset game state
	is_game_over = false
	
	# Reset your game board
	if board_scene:
		print("PLAY AGAIN!")
		board_scene.reset()  # Your new reset function!
	
	print("New game started!")

func main_menu():
	"""Handle main menu (placeholder)"""
	print("Player chose main menu (not implemented yet)")
	
	# Remove overlay
	if game_over_overlay:
		game_over_overlay.queue_free()
		game_over_overlay = null
	
	is_game_over = false
	
