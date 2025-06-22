# Deck.gd
class_name Deck
extends RefCounted

var deck_config: Array[String] = []  # All cards in the deck
var remaining_cards: Array[String] = []  # Cards not yet drawn
var drawn_cards: Array[String] = []  # Cards already drawn

func _init(deck_list: Array[String] = []):
	if deck_list.size() > 0:
		deck_config = deck_list.duplicate()
	else:
		# Default deck if none provided
		deck_config = [
			"farmer", "fisher", "scientist", "meditator", "soldier", 
			"snakecharmer", "gatherer", "coolalien", "fertilizer", 
			"coalplant", "tractor", "school", "radioactiveguy", "pirate",
			"officer", "mechanic", "mayor", "gatherer", "foodplate",
			"fezsnake", "armory", "appletree", "baddie", "rocket_scientist",
			"chad", "child", "teacher", "genetic_scientist", "civil_engineer",
			"explorer"
		]
	
	# Initialize remaining cards and shuffle
	reset_deck()

func reset_deck():
	"""Reset the deck to full and shuffle"""
	remaining_cards = deck_config.duplicate()
	drawn_cards.clear()
	shuffle_deck()
	print("Deck reset and shuffled. ", remaining_cards.size(), " cards available.")

func shuffle_deck():
	"""Shuffle the remaining cards"""
	remaining_cards.shuffle()
	print("Deck shuffled!")

func draw_card() -> String:
	"""Draw a random card from remaining cards"""
	if remaining_cards.is_empty():
		print("No more cards to draw!")
		return ""
	
	# Pick a random card from remaining
	var random_index = randi() % remaining_cards.size()
	var drawn_card = remaining_cards[random_index]
	
	# Move card from remaining to drawn
	remaining_cards.remove_at(random_index)
	drawn_cards.append(drawn_card)
	
	print("Drew: ", drawn_card, " (", remaining_cards.size(), " cards left)")
	return drawn_card

func peek_next_cards(count: int = 3) -> Array[String]:
	"""Peek at the next few cards without drawing them"""
	var peek_count = min(count, remaining_cards.size())
	var peeked: Array[String] = []
	
	for i in range(peek_count):
		peeked.append(remaining_cards[i])
	
	return peeked

func get_deck_info() -> Dictionary:
	"""Get information about the deck state"""
	return {
		"total_cards": deck_config.size(),
		"remaining": remaining_cards.size(),
		"drawn": drawn_cards.size(),
		"remaining_cards": remaining_cards.duplicate(),
		"drawn_cards": drawn_cards.duplicate()
	}

func can_draw() -> bool:
	"""Check if there are cards left to draw"""
	return remaining_cards.size() > 0

func add_card_to_deck(card_key: String):
	"""Add a new card to the deck configuration"""
	deck_config.append(card_key)
	remaining_cards.append(card_key)
	shuffle_deck()

func remove_card_from_deck(card_key: String):
	"""Remove a card type from the deck entirely"""
	deck_config.erase(card_key)
	remaining_cards.erase(card_key)
	drawn_cards.erase(card_key)
