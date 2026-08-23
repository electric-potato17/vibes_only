# Board scene — main game view for the v2 card game.
# Manages the game loop: API → state → animations → user input → API.
# UI built entirely from code — no .tscn layout needed.
class_name Board
extends Control

# Preload scripts for type access
const ApiClientScript = preload("res://api_client.gd")
const GameStateScript = preload("res://game_state.gd")
const CardDataScript = preload("res://card_data.gd")
const CardNodeScene = preload("res://card_node.gd")

# ── State machine ──
enum State { ANIMATING, WAITING_INPUT, SUBMITTING }

var _state: int = State.SUBMITTING
var _player_idx: int = 0
var _game_id: String = ""
var _api
var _game_state = null
var _last_seq: int = 0

# ── UI references (set in _build_ui) ──
var turn_label: Label
var phase_label: Label
var status_label: Label
var opponent_score_label: Label
var opponent_board: HBoxContainer
var opponent_ghost_label: Label
var player_board: HBoxContainer
var hand_container: Control
var score_label: Label
var deck_label: Label
var discard_label: Label
var plays_label: Label
var play_btn: Button
var end_turn_btn: Button
var game_over_overlay: Control
var game_over_label: Label
var winner_label: Label
var final_score_label: Label
var play_area: Control
var _play_again_btn: Button
var _main_menu_btn: Button

# ── Card node tracking ──
var _hand_card_nodes: Array = []
var _player_board_nodes: Array = []
var _opponent_board_nodes: Array = []
var _discard_card_nodes: Array = []

# ── Selected hand indices ──
var _selected_indices: Array = []

signal closed

# ── Initialisation ───────────────────────────────────────────────────────────

func _ready() -> void:
	_build_ui()
	setup()

func _build_ui() -> void:
	anchors_preset = PRESET_FULL_RECT

	# ── Top bar ──
	var top_bar = HBoxContainer.new()
	top_bar.position = Vector2(10, 5)
	top_bar.size = Vector2(1260, 30)
	add_child(top_bar)

	turn_label = Label.new()
	turn_label.text = "Turn 1"
	turn_label.add_theme_font_size_override("font_size", 18)
	top_bar.add_child(turn_label)

	phase_label = Label.new()
	phase_label.text = "Planning"
	phase_label.add_theme_font_size_override("font_size", 14)
	phase_label.add_theme_constant_override("margin_left", 12)
	top_bar.add_child(phase_label)

	status_label = Label.new()
	status_label.text = "Your turn"
	status_label.add_theme_font_size_override("font_size", 14)
	status_label.add_theme_constant_override("margin_left", 12)
	top_bar.add_child(status_label)

	# ── Game area ──
	var game_area = Control.new()
	game_area.position = Vector2(0, 40)
	game_area.size = Vector2(1280, 640)
	add_child(game_area)

	# Opponent area
	var opp_area = Control.new()
	opp_area.position = Vector2(50, 10)
	opp_area.size = Vector2(1180, 140)
	game_area.add_child(opp_area)

	opponent_score_label = Label.new()
	opponent_score_label.text = "Opponent: 0"
	opponent_score_label.add_theme_font_size_override("font_size", 16)
	opponent_score_label.add_theme_color_override("font_color", Color(1, 0.7, 0.7))
	opponent_score_label.position = Vector2(0, 0)
	opponent_score_label.size = Vector2(200, 30)
	opp_area.add_child(opponent_score_label)

	opponent_board = HBoxContainer.new()
	opponent_board.position = Vector2(0, 30)
	opponent_board.size = Vector2(1180, 110)
	opp_area.add_child(opponent_board)

	opponent_ghost_label = Label.new()
	opponent_ghost_label.text = ""
	opponent_ghost_label.add_theme_font_size_override("font_size", 11)
	opponent_ghost_label.add_theme_color_override("font_color", Color(0.5, 0.5, 1))
	opponent_ghost_label.position = Vector2(0, 140)
	opponent_ghost_label.size = Vector2(400, 30)
	opp_area.add_child(opponent_ghost_label)

	# Play area (center zone)
	play_area = Control.new()
	play_area.position = Vector2(50, 180)
	play_area.size = Vector2(1180, 100)
	game_area.add_child(play_area)

	var play_placeholder = Label.new()
	play_placeholder.text = "⋮"
	play_placeholder.add_theme_font_size_override("font_size", 32)
	play_placeholder.add_theme_color_override("font_color", Color(0.3, 0.3, 0.3))
	play_placeholder.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	play_placeholder.position = Vector2(440, 20)
	play_placeholder.size = Vector2(300, 50)
	play_area.add_child(play_placeholder)

	# Player board row
	player_board = HBoxContainer.new()
	player_board.position = Vector2(50, 300)
	player_board.size = Vector2(1180, 110)
	game_area.add_child(player_board)

	var board_label = Label.new()
	board_label.text = "Board:"
	board_label.add_theme_font_size_override("font_size", 12)
	board_label.add_theme_color_override("font_color", Color(0.7, 1, 0.7))
	player_board.add_child(board_label)

	# Hand area
	hand_container = Control.new()
	hand_container.position = Vector2(50, 420)
	hand_container.size = Vector2(1180, 190)
	game_area.add_child(hand_container)

	# ── Bottom bar ──
	var bottom_bar = HBoxContainer.new()
	bottom_bar.position = Vector2(10, 620)
	bottom_bar.size = Vector2(1260, 30)
	add_child(bottom_bar)

	score_label = Label.new()
	score_label.text = "Score: 0"
	score_label.add_theme_font_size_override("font_size", 18)
	score_label.add_theme_color_override("font_color", Color(0.7, 1, 0.7))
	bottom_bar.add_child(score_label)

	deck_label = Label.new()
	deck_label.text = "Deck: 0/0"
	deck_label.add_theme_font_size_override("font_size", 14)
	deck_label.add_theme_color_override("font_color", Color(0.7, 0.7, 0.7))
	deck_label.add_theme_constant_override("margin_left", 12)
	bottom_bar.add_child(deck_label)

	discard_label = Label.new()
	discard_label.text = "Discard: 0"
	discard_label.add_theme_font_size_override("font_size", 14)
	discard_label.add_theme_color_override("font_color", Color(0.7, 0.7, 0.7))
	discard_label.add_theme_constant_override("margin_left", 12)
	bottom_bar.add_child(discard_label)

	plays_label = Label.new()
	plays_label.text = "Plays: 0/5"
	plays_label.add_theme_font_size_override("font_size", 14)
	plays_label.add_theme_color_override("font_color", Color(1, 1, 0.7))
	plays_label.add_theme_constant_override("margin_left", 12)
	bottom_bar.add_child(plays_label)

	# ── Action buttons ──
	var action_bar = HBoxContainer.new()
	action_bar.position = Vector2(850, 670)
	action_bar.size = Vector2(420, 40)
	add_child(action_bar)

	play_btn = Button.new()
	play_btn.text = "Play Selected"
	play_btn.disabled = true
	play_btn.size_flags_horizontal = 4
	play_btn.add_theme_font_size_override("font_size", 16)
	action_bar.add_child(play_btn)

	end_turn_btn = Button.new()
	end_turn_btn.text = "End Turn"
	end_turn_btn.size_flags_horizontal = 4
	end_turn_btn.add_theme_font_size_override("font_size", 16)
	action_bar.add_child(end_turn_btn)

	# ── Game Over Overlay ──
	game_over_overlay = Control.new()
	game_over_overlay.anchors_preset = PRESET_FULL_RECT
	game_over_overlay.mouse_filter = MOUSE_FILTER_STOP
	game_over_overlay.visible = false
	add_child(game_over_overlay)

	var go_bg = ColorRect.new()
	go_bg.color = Color(0, 0, 0, 0.7)
	go_bg.anchors_preset = PRESET_FULL_RECT
	game_over_overlay.add_child(go_bg)

	game_over_label = Label.new()
	game_over_label.text = "Game Over!"
	game_over_label.add_theme_font_size_override("font_size", 48)
	game_over_label.add_theme_color_override("font_color", Color(1, 0.8, 0))
	game_over_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	game_over_label.position = Vector2(440, 250)
	game_over_label.size = Vector2(400, 60)
	game_over_overlay.add_child(game_over_label)

	winner_label = Label.new()
	winner_label.text = "Player 0 wins!"
	winner_label.add_theme_font_size_override("font_size", 28)
	winner_label.add_theme_color_override("font_color", Color.WHITE)
	winner_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	winner_label.position = Vector2(440, 320)
	winner_label.size = Vector2(400, 50)
	game_over_overlay.add_child(winner_label)

	final_score_label = Label.new()
	final_score_label.text = "Final: 0 - 0"
	final_score_label.add_theme_font_size_override("font_size", 20)
	final_score_label.add_theme_color_override("font_color", Color(0.7, 0.7, 0.7))
	final_score_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	final_score_label.position = Vector2(440, 380)
	final_score_label.size = Vector2(400, 40)
	game_over_overlay.add_child(final_score_label)

	_play_again_btn = Button.new()
	_play_again_btn.text = "Play Again"
	_play_again_btn.position = Vector2(540, 450)
	_play_again_btn.size = Vector2(200, 50)
	_play_again_btn.add_theme_font_size_override("font_size", 18)
	game_over_overlay.add_child(_play_again_btn)

	_main_menu_btn = Button.new()
	_main_menu_btn.text = "Main Menu"
	_main_menu_btn.position = Vector2(540, 510)
	_main_menu_btn.size = Vector2(200, 50)
	_main_menu_btn.add_theme_font_size_override("font_size", 18)
	game_over_overlay.add_child(_main_menu_btn)

	# Connect signals
	play_btn.pressed.connect(_on_play_selected)
	end_turn_btn.pressed.connect(_on_end_turn)
	_play_again_btn.pressed.connect(_on_play_again)
	_main_menu_btn.pressed.connect(_on_main_menu)

func setup(api = null, game_id: String = "", player_idx: int = 0) -> void:
	_api = api
	_game_id = game_id
	_player_idx = player_idx

	if api == null:
		_load_test_state()
	else:
		_refresh_state()

# ── State refresh ────────────────────────────────────────────────────────────

func _refresh_state() -> void:
	_set_state(State.SUBMITTING)
	var resp = await _api.get_state(_game_id)
	if resp == null:
		status_label.text = "Error: API unreachable"
		return
	_apply_response(resp)

func _load_test_state() -> void:
	_set_state(State.SUBMITTING)
	var state = _make_test_state()
	var resp = {"state": state, "events": [], "seq": 1}
	_apply_response(resp)

func _make_test_state() -> Dictionary:
	return {
		"turn": 4,
		"phase": "play",
		"player": [
			{
				"score": 12,
				"hand": [
					{"key": "farmer", "id": "c_f1", "duration": 1, "color": "green"},
					{"key": "knight", "id": "c_k1", "duration": 1, "color": "red"},
					{"key": "salvager", "id": "c_s1", "duration": 1, "color": "blue"},
					{"key": "coach", "id": "c_co1", "duration": 1, "color": "blue"},
					{"key": "gardener", "id": "c_g1", "duration": 3, "color": "green"},
					{"key": "veteran", "id": "c_v1", "duration": 1, "color": "red"},
					{"key": "farmer_lord", "id": "c_fl1", "duration": 3, "color": "green"},
					{"key": "red_ally", "id": "c_ra1", "duration": 1, "color": "red"},
				],
				"board": [
					{"key": "gardener", "id": "c_ga", "duration": 2, "color": "green"},
				],
			},
			{
				"score": 8,
				"hand": [
					{"key": "farmer", "id": "opp_f1", "duration": 1, "color": "green"},
					{"key": "knight", "id": "opp_k1", "duration": 1, "color": "red"},
				],
				"board": [
					{"key": "farmer_lord", "id": "opp_fl1", "duration": 2, "color": "green"},
				],
			},
		],
		"current_turn": 0,
		"deck_remaining": 12,
		"deck_total": 30,
		"discard": ["farmer", "knight"],
		"ghosts": [
			{"card_key": "gardener", "turns_left": 2, "player": 0},
		],
		"winner": -1,
		"game_over": false,
	}

func _apply_response(resp) -> void:
	_game_state = GameStateScript.new(resp.state)
	_last_seq = resp.seq

	_update_labels()

	var has_events = resp.events.size() > 0
	if has_events:
		_set_state(State.ANIMATING)
		await _play_animation_events(resp.events)

	_sync_card_nodes()
	_after_sync()

func _after_sync() -> void:
	if _game_state.is_game_over():
		_show_game_over()
		return

	if _game_state.is_my_turn(_player_idx):
		_set_state(State.WAITING_INPUT)
		status_label.text = "Your turn"
	else:
		_set_state(State.WAITING_INPUT)
		status_label.text = "Opponent's turn... (waiting)"

# ── State machine ────────────────────────────────────────────────────────────

func _set_state(s: int) -> void:
	_state = s
	match s:
		State.ANIMATING:
			play_btn.disabled = true
			end_turn_btn.disabled = true
			_disable_hand_input()
		State.WAITING_INPUT:
			if _game_state and _game_state.is_my_turn(_player_idx):
				play_btn.disabled = true
				end_turn_btn.disabled = false
				_enable_hand_input()
				_update_play_button()
			else:
				play_btn.disabled = true
				end_turn_btn.disabled = true
				_disable_hand_input()
		State.SUBMITTING:
			play_btn.disabled = true
			end_turn_btn.disabled = true
			_disable_hand_input()

func _enable_hand_input() -> void:
	for node in _hand_card_nodes:
		if is_instance_valid(node):
			node.mouse_filter = Control.MOUSE_FILTER_PASS

func _disable_hand_input() -> void:
	for node in _hand_card_nodes:
		if is_instance_valid(node):
			node.mouse_filter = Control.MOUSE_FILTER_IGNORE

# ── UI update ────────────────────────────────────────────────────────────────

func _update_labels() -> void:
	if _game_state == null:
		return
	turn_label.text = "Turn " + str(_game_state.turn)
	phase_label.text = _game_state.phase.capitalize()

	score_label.text = "Score: " + str(_game_state.get_score(_player_idx))
	opponent_score_label.text = "Opponent: " + str(_game_state.get_score(1 - _player_idx))
	deck_label.text = "Deck: " + str(_game_state.deck_remaining) + "/" + str(_game_state.deck_total)
	discard_label.text = "Discard: " + str(_game_state.discard.size())

	if _game_state.ghosts.size() > 0:
		var ghost_texts: Array = []
		for g in _game_state.ghosts:
			var who = "You" if g.player == _player_idx else "Opponent"
			ghost_texts.append(who + ": " + g.card_key + " (" + str(g.turns_left) + "t)")
		opponent_ghost_label.text = "Ghosts: " + ", ".join(ghost_texts)
	else:
		opponent_ghost_label.text = ""

func _update_play_button() -> void:
	var selected = _selected_indices.size()
	play_btn.disabled = selected == 0
	plays_label.text = "Plays: " + str(selected) + "/5"

# ── Card sync ────────────────────────────────────────────────────────────────

func _sync_card_nodes() -> void:
	if _game_state == null:
		return

	_clear_card_nodes()

	# Create hand cards
	var hand = _game_state.get_hand(_player_idx)
	_hand_card_nodes = []
	_selected_indices = []
	for i in range(hand.size()):
		var ci = hand[i]
		var card = CardNodeScene.new()
		card.setup(ci.key, ci.id, ci.duration, ci.color)
		card.mouse_filter = Control.MOUSE_FILTER_IGNORE
		card.card_selected.connect(_on_card_selected)
		card.card_deselected.connect(_on_card_deselected)
		hand_container.add_child(card)
		_hand_card_nodes.append(card)
	_arrange_hand()

	# Create player board cards
	var board_cards = _game_state.get_board(_player_idx)
	_player_board_nodes = []
	for child in player_board.get_children():
		if child is CardNodeScene:
			child.queue_free()
	for i in range(board_cards.size()):
		var ci = board_cards[i]
		var card = CardNodeScene.new()
		card.setup(ci.key, ci.id, ci.duration, ci.color)
		card.set_ghost_mode(ci.duration > 0)
		card.mouse_filter = Control.MOUSE_FILTER_IGNORE
		player_board.add_child(card)
		_player_board_nodes.append(card)

	# Create opponent board cards
	var opp_board = _game_state.get_board(1 - _player_idx)
	_opponent_board_nodes = []
	for child in opponent_board.get_children():
		if child is CardNodeScene:
			child.queue_free()
	for i in range(opp_board.size()):
		var ci = opp_board[i]
		var card = CardNodeScene.new()
		card.setup(ci.key, ci.id, ci.duration, ci.color)
		card.set_face_down(true)
		card.set_ghost_mode(ci.duration > 0)
		card.mouse_filter = Control.MOUSE_FILTER_IGNORE
		opponent_board.add_child(card)
		_opponent_board_nodes.append(card)

func _clear_card_nodes() -> void:
	for node in _hand_card_nodes:
		if is_instance_valid(node):
			node.queue_free()
	_hand_card_nodes.clear()
	_selected_indices.clear()

	for node in _player_board_nodes:
		if is_instance_valid(node):
			node.queue_free()
	_player_board_nodes.clear()

	for node in _opponent_board_nodes:
		if is_instance_valid(node):
			node.queue_free()
	_opponent_board_nodes.clear()

func _arrange_hand() -> void:
	var count = _hand_card_nodes.size()
	if count == 0:
		return

	const CARD_W = 100
	const CARD_H = 140
	var card_spacing = 60
	var max_angle = 9
	var arc_height = 20
	var total_width = (count - 1) * card_spacing
	var start_x = hand_container.size.x / 2 - total_width / 2
	var hand_y = hand_container.size.y / 2 + CARD_H / 2

	for i in range(count):
		var card = _hand_card_nodes[i]
		if not is_instance_valid(card):
			continue
		var x = start_x + i * card_spacing
		var y = hand_y
		var center_offset = float(i) - float(count - 1) / 2.0
		var norm = center_offset / max(float(count - 1), 1.0) * 2.0
		y -= arc_height * (1.0 - abs(norm))
		var angle_per = max_angle * 2.0 / max(count - 1, 1)
		var rotation_deg = -max_angle + i * angle_per
		card.position = Vector2(x - CARD_W / 2, y - CARD_H)
		card.pivot_offset = Vector2(CARD_W / 2, CARD_H)
		card.rotation_degrees = rotation_deg
		card.z_index = i

# ── Card selection ───────────────────────────────────────────────────────────

func _on_card_selected(card) -> void:
	var idx = _hand_card_nodes.find(card)
	if idx < 0:
		return
	if _selected_indices.size() >= 5:
		card.set_selected(false)
		return
	_selected_indices.append(idx)
	_update_play_button()

func _on_card_deselected(card) -> void:
	var idx = _hand_card_nodes.find(card)
	if idx < 0:
		return
	_selected_indices.erase(idx)
	_update_play_button()

# ── Actions ──────────────────────────────────────────────────────────────────

func _on_play_selected() -> void:
	if _state != State.WAITING_INPUT:
		return
	if _selected_indices.size() == 0:
		return

	_set_state(State.SUBMITTING)
	status_label.text = "Playing..."

	var indices: Array = []
	for idx in _selected_indices:
		indices.append(idx)

	var resp = await _api.post_action(_game_id, _player_idx, "play_hand", {"hand_indices": indices})
	if resp == null:
		status_label.text = "Error: action failed"
		_set_state(State.WAITING_INPUT)
		return

	_apply_response(resp)

func _on_end_turn() -> void:
	if _state != State.WAITING_INPUT:
		return

	_set_state(State.SUBMITTING)
	status_label.text = "Ending turn..."

	var resp = await _api.post_action(_game_id, _player_idx, "end_turn", {})
	if resp == null:
		status_label.text = "Error: action failed"
		_set_state(State.WAITING_INPUT)
		return

	_apply_response(resp)

# ── Animation events ─────────────────────────────────────────────────────────

func _play_animation_events(events: Array) -> void:
	status_label.text = "Animating..."
	for ev in events:
		var ev_type = ev.get("type", "")
		var ev_player = ev.get("player", -1)
		var card_id = ev.get("card_id", "")
		var detail = ev.get("detail", "")

		match ev_type:
			"card_played":
				await _animate_card_played(card_id, ev_player)
			"card_discarded":
				await _animate_card_discarded(card_id, ev_player, detail)
			"card_drawn":
				await _animate_card_drawn(card_id, ev_player, detail)
			"card_expired":
				await _animate_card_expired(card_id, ev_player)
			"score_update":
				_animate_score_update(ev_player, detail)
			"game_over":
				pass
			"deck_exhausted":
				status_label.text = "Deck reshuffled!"
				await get_tree().create_timer(0.5).timeout
			"hand_reordered":
				pass
			"score_gained":
				await _animate_score_gained(ev_player, ev.get("payload", {}))
			"modifier_applied":
				await _animate_modifier_applied(ev.get("payload", {}))
			_:
				pass

	_update_labels()
	status_label.text = ""

# Animation helpers

func _find_card_by_id(card_id: String, nodes: Array):
	for node in nodes:
		if is_instance_valid(node) and node.card_id == card_id:
			return node
	return null

func _animate_card_played(card_id: String, _player: int) -> void:
	var card = _find_card_by_id(card_id, _hand_card_nodes)
	if card != null:
		var center = Vector2(play_area.size.x / 2 - 50, play_area.size.y / 2 - 70)
		var discard_pos = Vector2(1200, 650)
		await card.play_played_animation(center, discard_pos)
		return

	status_label.text = "Card played!"
	await get_tree().create_timer(0.3).timeout

func _animate_card_discarded(card_id: String, _player: int, _detail: String) -> void:
	var card = _find_card_by_id(card_id, _hand_card_nodes)
	if card != null:
		var discard_pos = Vector2(1200, 650)
		await card.play_discard(discard_pos)
		_hand_card_nodes.erase(card)
		_selected_indices.clear()
		card.queue_free()
		return

	card = _find_card_by_id(card_id, _player_board_nodes)
	if card != null:
		var discard_pos = Vector2(1200, 650)
		await card.play_discard(discard_pos)
		_player_board_nodes.erase(card)
		card.queue_free()
		return

	card = _find_card_by_id(card_id, _opponent_board_nodes)
	if card != null:
		var discard_pos = Vector2(1200, 650)
		await card.play_discard(discard_pos)
		_opponent_board_nodes.erase(card)
		card.queue_free()
		return

	await get_tree().create_timer(0.2).timeout

func _animate_card_drawn(card_id: String, _player: int, _detail: String) -> void:
	if _player != _player_idx:
		await get_tree().create_timer(0.2).timeout
		return

	# Find the card data from the game state
	var hand = _game_state.get_hand(_player_idx)
	var ci = null
	for c in hand:
		if c.id == card_id:
			ci = c
			break
	if ci == null:
		await get_tree().create_timer(0.2).timeout
		return

	var card = CardNodeScene.new()
	card.setup(ci.key, ci.id, ci.duration, ci.color)
	card.mouse_filter = Control.MOUSE_FILTER_IGNORE
	hand_container.add_child(card)

	var deck_pos = Vector2(50, 620)
	var target_pos = Vector2(hand_container.size.x / 2, 50)
	await card.play_draw_animation(deck_pos, target_pos)

	card.queue_free()

func _animate_card_expired(card_id: String, _player: int) -> void:
	var card = _find_card_by_id(card_id, _player_board_nodes)
	if card != null:
		await card.play_expire()
		card.queue_free()
		_player_board_nodes.erase(card)
		return

	card = _find_card_by_id(card_id, _opponent_board_nodes)
	if card != null:
		await card.play_expire()
		card.queue_free()
		_opponent_board_nodes.erase(card)
		return

	await get_tree().create_timer(0.3).timeout

func _animate_score_update(player: int, detail: String) -> void:
	var new_score = int(detail)
	if player == _player_idx:
		score_label.text = "Score: " + str(new_score)
		score_label.add_theme_color_override("font_color", Color(1, 1, 0.5))
		await get_tree().create_timer(0.3).timeout
		score_label.add_theme_color_override("font_color", Color(0.7, 1, 0.7))
	else:
		opponent_score_label.text = "Opponent: " + str(new_score)

func _animate_score_gained(player: int, payload: Dictionary) -> void:
	var amount = payload.get("amount", 0)
	if player == _player_idx and amount > 0:
		var label = Label.new()
		label.text = "+" + str(amount)
		label.add_theme_font_size_override("font_size", 24)
		label.add_theme_color_override("font_color", Color(1, 1, 0))
		label.position = score_label.position + Vector2(80, -20)
		add_child(label)
		var tween = create_tween()
		tween.tween_property(label, "position", label.position + Vector2(0, -40), 0.8).set_ease(Tween.EASE_OUT)
		tween.tween_property(label, "modulate", Color(1, 1, 0, 0), 0.8)
		await tween.finished
		label.queue_free()

func _animate_modifier_applied(_payload: Dictionary) -> void:
	status_label.text = "Modifier applied!"
	await get_tree().create_timer(0.5).timeout
	status_label.text = ""

# ── Game over ────────────────────────────────────────────────────────────────

func _show_game_over() -> void:
	game_over_overlay.visible = true
	var winner = _game_state.winner
	if winner == _player_idx:
		winner_label.text = "You win!"
	elif winner == 1 - _player_idx:
		winner_label.text = "Opponent wins!"
	else:
		winner_label.text = "Draw!"
	final_score_label.text = "Final: " + str(_game_state.get_score(0)) + " - " + str(_game_state.get_score(1))

func _on_play_again() -> void:
	get_tree().reload_current_scene()

func _on_main_menu() -> void:
	emit_signal("closed")
	queue_free()