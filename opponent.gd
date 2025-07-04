# Opponent.gd
class_name Opponent
extends RefCounted

var deck: Deck
var hand_cards: Array[String] = []  # Store card keys, not Card objects
var board_scene: Control
var max_hand_size: int = 10

func _init(board_ref: Control):
	board_scene = board_ref
	# Create opponent's deck (could be different from player's)
	deck = Deck.new()
	
	# Give opponent a starting hand
	draw_starting_hand()

func draw_starting_hand():
	"""Draw initial hand for opponent"""
	var starting_size = 6
	for i in range(starting_size):
		if deck.can_draw() and hand_cards.size() < max_hand_size:
			var card_key = deck.draw_card()
			hand_cards.append(card_key)
	
	print("Opponent drew starting hand of ", hand_cards.size(), " cards")

func take_turn():
	"""Opponent's turn logic - play a card, then draw a card"""
	print("=== OPPONENT TURN ===")
	
	# Step 1: Play a random card from hand
	play_random_card()
	
	# Step 2: Draw a new card
	draw_card()
	
	print("Opponent hand size: ", hand_cards.size())
	print("=== OPPONENT TURN COMPLETE ===")

func play_random_card():
	"""Play a random card from hand to enemy section"""
	if hand_cards.size() == 0:
		print("Opponent has no cards to play!")
		return
	
	# Check if opponent can play another card
	if not board_scene.can_opponent_play_card():
		print("Opponent is out of plays this turn!")
		return
	
	# Check if section is full
	if board_scene.enemy_cards.size() >= board_scene.section_max_cards:
		print("Opponent section is full!")
		return
	
	# Use opponent's play
	if not board_scene.use_opponent_play():
		return
	
	# Pick random card and play it
	var random_index = randi() % hand_cards.size()
	var card_key = hand_cards[random_index]
	hand_cards.remove_at(random_index)
	
	play_card_to_section(card_key, "enemy")

func play_card_to_section(card_key: String, section: String):
	var card = Card.new(card_key)
	board_scene.add_child(card)
	
	board_scene.enemy_cards.append(card)
	card.set_locked_section("enemy")
	board_scene.arrange_section(board_scene.enemy_cards, board_scene.enemy_area)
	print("Opponent played ", card_key)

func draw_card():
	"""Draw a card from deck to hand"""
	if hand_cards.size() >= max_hand_size:
		print("Opponent hand is full!")
		return false
	
	if not deck.can_draw():
		print("Opponent deck is empty!")
		return false
	
	var card_key = deck.draw_card()
	hand_cards.append(card_key)
	print("Opponent drew: ", card_key)
	return true

func get_hand_info() -> Dictionary:
	"""Get info about opponent's current state"""
	return {
		"hand_size": hand_cards.size(),
		"deck_remaining": deck.get_deck_info().remaining,
		"hand_cards": hand_cards.duplicate()  # For debugging
	}

func set_hand_state(new_hand: Array[String]):
	"""Manually set opponent's hand (for testing/input)"""
	hand_cards = new_hand.duplicate()
	print("Opponent hand set to: ", hand_cards)
