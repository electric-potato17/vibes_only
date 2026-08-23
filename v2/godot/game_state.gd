# Parsed game state for the v2 card game.
# Created from the JSON response from the API.
extends RefCounted
class_name GameState

# Card instance — one card in hand or board
class CardInst:
	var id: String
	var key: String
	var duration: int
	var tmp_score: int
	var color: String

	func _init(data: Dictionary):
		id = data.get("id", "")
		key = data.get("key", "")
		duration = data.get("duration", 0)
		tmp_score = data.get("tmp_score", 0)
		color = data.get("color", "")

# Side state — one player's hand, board, score
class Side:
	var hand: Array  # of CardInst
	var board: Array # of CardInst
	var score: int

	func _init(data: Dictionary):
		hand = _parse_card_list(data.get("hand", []))
		board = _parse_card_list(data.get("board", []))
		score = data.get("score", 0)

	static func _parse_card_list(arr: Array) -> Array:
		var result: Array = []
		for item in arr:
			if typeof(item) == TYPE_DICTIONARY:
				result.append(CardInst.new(item))
		return result

# Ghost entry — lingering card effect
class GhostEntry:
	var card_key: String
	var player: int
	var event_type: String
	var turns_left: int

	func _init(data: Dictionary):
		card_key = data.get("card_key", "")
		player = data.get("player", 0)
		event_type = data.get("event_type", "")
		turns_left = data.get("turns_left", 0)

# ── GameState fields ────────────────────────────────────────────────────────

var phase: String         # "planning" | "executing" | "game_over"
var turn: int             # global turn counter
var current_turn: int     # 0 or 1 — whose turn it is
var player: Array         # [Side, Side]
var deck_remaining: int
var deck_total: int
var discard: Array        # array of card keys (strings)
var ghosts: Array         # array of GhostEntry
var winner: int           # -1 = none, 0 or 1

# Construct from a raw JSON dictionary
func _init(data: Dictionary = {}):
	if data.is_empty():
		# Empty state for initialisation
		phase = "planning"
		turn = 1
		current_turn = 0
		player = [Side.new({"hand": [], "board": [], "score": 0}), Side.new({"hand": [], "board": [], "score": 0})]
		deck_remaining = 0
		deck_total = 0
		discard = []
		ghosts = []
		winner = -1
		return

	phase = data.get("phase", "planning")
	turn = data.get("turn", 1)
	current_turn = data.get("current_turn", 0)
	deck_remaining = data.get("deck_remaining", 0)
	deck_total = data.get("deck_total", 0)
	winner = data.get("winner", -1)

	# Parse players
	var players_data = data.get("player", [])
	player = []
	for i in range(2):
		if i < players_data.size():
			player.append(Side.new(players_data[i]))
		else:
			player.append(Side.new({"hand": [], "board": [], "score": 0}))

	# Parse discard
	discard = []
	var discard_data = data.get("discard", []); if discard_data == null: discard_data = []
	for item in discard_data:
		discard.append(str(item))

	# Parse ghosts
	ghosts = []
	var ghost_data = data.get("ghosts", []); if ghost_data == null: ghost_data = []
	for item in ghost_data:
		if typeof(item) == TYPE_DICTIONARY:
			ghosts.append(GhostEntry.new(item))

# ── Helpers ─────────────────────────────────────────────────────────────────

func is_game_over() -> bool:
	return phase == "game_over"

func is_my_turn(player_idx: int) -> bool:
	return current_turn == player_idx and not is_game_over()

func get_hand(player_idx: int) -> Array:
	if player_idx >= 0 and player_idx < player.size():
		return player[player_idx].hand
	return []

func get_board(player_idx: int) -> Array:
	if player_idx >= 0 and player_idx < player.size():
		return player[player_idx].board
	return []

func get_score(player_idx: int) -> int:
	if player_idx >= 0 and player_idx < player.size():
		return player[player_idx].score
	return 0

func get_hand_size(player_idx: int) -> int:
	return get_hand(player_idx).size()

func get_board_size(player_idx: int) -> int:
	return get_board(player_idx).size()