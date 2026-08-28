# Main menu — entry point for the v2 card game Godot client.
extends Control

const MerchantTscn = preload("res://merchant.tscn")
const BoardTscn = preload("res://board.tscn")
const CardData = preload("res://card_data.gd")
const ApiClientScript = preload("res://api_client.gd")

var server_url_input: LineEdit
var status_label: Label
var start_btn: Button
var merchant_btn: Button
var _api
var _diagnostic_label: Label
var _player_deck_id: String

func _ready() -> void:
	CardData.initialize()
	_build_ui()

func _build_ui() -> void:
	anchors_preset = PRESET_FULL_RECT

	var bg = ColorRect.new()
	bg.color = Color(0.04, 0.03, 0.07)
	bg.anchors_preset = PRESET_FULL_RECT
	add_child(bg)

	# Title
	var title = Label.new()
	title.text = "Card Game v2"
	title.add_theme_font_size_override("font_size", 72)
	title.add_theme_color_override("font_color", Color(0.5, 0.8, 0.5))
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title.position = Vector2(290, 60)
	title.size = Vector2(700, 100)
	add_child(title)

	# ── TEST MODE section ──
	var test_label = Label.new()
	test_label.text = "DESIGN TEST MODE"
	test_label.add_theme_font_size_override("font_size", 14)
	test_label.add_theme_color_override("font_color", Color(0.6, 0.6, 0.8))
	test_label.position = Vector2(440, 180)
	test_label.size = Vector2(200, 30)
	add_child(test_label)

	var test_merchant_btn = Button.new()
	test_merchant_btn.text = "🏪 Test Merchant"
	test_merchant_btn.position = Vector2(390, 210)
	test_merchant_btn.size = Vector2(250, 50)
	test_merchant_btn.add_theme_font_size_override("font_size", 20)
	test_merchant_btn.add_theme_color_override("font_color", Color(0.5, 1, 0.5))
	test_merchant_btn.pressed.connect(_on_test_merchant)
	add_child(test_merchant_btn)

	var test_board_btn = Button.new()
	test_board_btn.text = "🃏 Test Board"
	test_board_btn.position = Vector2(650, 210)
	test_board_btn.size = Vector2(250, 50)
	test_board_btn.add_theme_font_size_override("font_size", 20)
	test_board_btn.add_theme_color_override("font_color", Color(0.5, 1, 0.5))
	test_board_btn.pressed.connect(_on_test_board)
	add_child(test_board_btn)

	var test_hint = Label.new()
	test_hint.text = "Uses hardcoded data — no backend needed"
	test_hint.add_theme_font_size_override("font_size", 12)
	test_hint.add_theme_color_override("font_color", Color(0.5, 0.5, 0.5))
	test_hint.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	test_hint.position = Vector2(390, 265)
	test_hint.size = Vector2(510, 20)
	add_child(test_hint)

	# Separator
	var sep = ColorRect.new()
	sep.color = Color(0.3, 0.3, 0.3, 0.5)
	sep.position = Vector2(290, 300)
	sep.size = Vector2(700, 1)
	add_child(sep)

	# ── REAL GAME section ──
	var real_label = Label.new()
	real_label.text = "REAL GAME (requires server)"
	real_label.add_theme_font_size_override("font_size", 14)
	real_label.add_theme_color_override("font_color", Color(0.6, 0.6, 0.8))
	real_label.position = Vector2(440, 310)
	real_label.size = Vector2(250, 30)
	add_child(real_label)

	# Server URL input
	var url_label = Label.new()
	url_label.text = "Server URL:"
	url_label.add_theme_font_size_override("font_size", 16)
	url_label.position = Vector2(390, 345)
	url_label.size = Vector2(100, 30)
	add_child(url_label)

	server_url_input = LineEdit.new()
	server_url_input.text = "http://localhost:8080"
	server_url_input.position = Vector2(490, 345)
	server_url_input.size = Vector2(400, 30)
	add_child(server_url_input)

	# Diagnostic label
	_diagnostic_label = Label.new()
	_diagnostic_label.text = ""
	_diagnostic_label.add_theme_font_size_override("font_size", 11)
	_diagnostic_label.add_theme_color_override("font_color", Color(0.5, 0.5, 0.5))
	_diagnostic_label.position = Vector2(290, 460)
	_diagnostic_label.size = Vector2(700, 60)
	_diagnostic_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	add_child(_diagnostic_label)

	# Status label
	status_label = Label.new()
	status_label.text = ""
	status_label.add_theme_font_size_override("font_size", 14)
	status_label.add_theme_color_override("font_color", Color(1, 0.8, 0))
	status_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	status_label.position = Vector2(390, 380)
	status_label.size = Vector2(500, 30)
	add_child(status_label)

	# Start button
	start_btn = Button.new()
	start_btn.text = "Start Game"
	start_btn.position = Vector2(440, 410)
	start_btn.size = Vector2(200, 50)
	start_btn.add_theme_font_size_override("font_size", 24)
	start_btn.pressed.connect(_on_start_game)
	add_child(start_btn)

	# Merchant button
	merchant_btn = Button.new()
	merchant_btn.text = "🏪 Visit Merchant"
	merchant_btn.position = Vector2(650, 410)
	merchant_btn.size = Vector2(200, 50)
	merchant_btn.add_theme_font_size_override("font_size", 20)
	merchant_btn.pressed.connect(_on_visit_merchant)
	merchant_btn.disabled = true
	add_child(merchant_btn)

	# Instructions
	var inst = Label.new()
	inst.text = "1. Start the v2 Go server: cd v2 && go run .\n2. Enter server URL (default: http://localhost:8080)\n3. Click Start Game"
	inst.add_theme_font_size_override("font_size", 14)
	inst.add_theme_color_override("font_color", Color(0.6, 0.6, 0.6))
	inst.position = Vector2(290, 510)
	inst.size = Vector2(700, 100)
	inst.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	add_child(inst)

	# Load saved server URL
	var saved_url = _load_setting("server_url")
	if saved_url != "":
		server_url_input.text = saved_url

# ── Test mode handlers (hardcoded data) ──

func _on_test_merchant() -> void:
	var merchant = MerchantTscn.instantiate()
	add_child(merchant)
	# No API client → scene auto-loads hardcoded test data
	merchant.setup()
	merchant.closed.connect(_on_subscene_closed.bind(merchant))
	visible = false

func _on_test_board() -> void:
	var board = BoardTscn.instantiate()
	add_child(board)
	# No API client → scene auto-loads hardcoded test state
	board.setup()
	board.closed.connect(_on_subscene_closed.bind(board))
	visible = false

func _on_subscene_closed(subscene) -> void:
	visible = true

# ── Real game handlers ──

func _on_start_game() -> void:
	start_btn.disabled = true
	status_label.text = "Connecting..."

	var server_url = server_url_input.text.strip_edges()
	if server_url.is_empty():
		server_url = "http://localhost:8080"
		server_url_input.text = server_url

	_save_setting("server_url", server_url)

	_api = ApiClientScript.new(server_url)
	_api.setup(self)

	status_label.text = "Creating game via POST /api/quickstart..."
	_diagnostic_label.text = "POST " + server_url + "/api/quickstart"
	var result = await _quickstart(server_url)

	if result == null:
		status_label.text = "Error: no response from server"
		_diagnostic_label.text = "Connection failed — is the server running at " + server_url + " ?"
		start_btn.disabled = false
		return

	if result.has("error"):
		status_label.text = "Server error: " + result.get("error", "unknown")
		_diagnostic_label.text = "Check server logs for details"
		start_btn.disabled = false
		return

	var game_id = result.get("game_id", "")
	if game_id.is_empty():
		status_label.text = "Error: empty game_id"
		_diagnostic_label.text = "Server returned: " + str(result)
		start_btn.disabled = false
		return

	_diagnostic_label.text = "Game ID: " + game_id
	status_label.text = "Loading game..."
	var deck_ids = result.get("deck_ids", [])
	if deck_ids.size() > 0:
		_player_deck_id = deck_ids[0]
		_diagnostic_label.text = "Game ID: " + game_id + " | Deck: " + _player_deck_id
	await get_tree().create_timer(0.1).timeout
	_start_board(game_id, 0)
	merchant_btn.disabled = false

func _on_visit_merchant() -> void:
	if not _api:
		status_label.text = "No API connection"
		return

	if _player_deck_id.is_empty():
		status_label.text = "No deck available — start a game first"
		return

	var merchant = MerchantTscn.instantiate()
	add_child(merchant)
	merchant.setup(_api, _player_deck_id)
	merchant.closed.connect(_on_merchant_closed)
	visible = false

func _quickstart(server_url: String):
	var http = HTTPRequest.new()
	add_child(http)
	http.timeout = 10.0
	var err = http.request(server_url + "/api/quickstart", ["Content-Type: application/json"], HTTPClient.METHOD_POST, "{}")
	if err != OK:
		_diagnostic_label.text = "http.request() returned error: " + str(err)
		http.queue_free()
		return null

	var resp = await http.request_completed
	http.queue_free()

	var result_code = resp[0]
	var status_code = resp[1]
	var body = resp[3].get_string_from_utf8()

	_diagnostic_label.text = "HTTP " + str(status_code) + " | result=" + str(result_code) + " | body=" + body.left(200)

	if result_code != OK:
		var err_msg = _http_error_string(result_code)
		status_label.text = "HTTP error: " + err_msg
		return null

	if status_code != 201:
		status_label.text = "Server returned HTTP " + str(status_code)
		return null

	var json = JSON.new()
	var parse_err = json.parse(body)
	if parse_err != OK:
		_diagnostic_label.text = "JSON parse error: " + json.error_string
		return null

	return json.data

func _http_error_string(code: int) -> String:
	match code:
		HTTPRequest.RESULT_SUCCESS: return "OK"
		HTTPRequest.RESULT_CANT_CONNECT: return "Cannot connect"
		HTTPRequest.RESULT_CANT_RESOLVE: return "Cannot resolve hostname"
		HTTPRequest.RESULT_CONNECTION_ERROR: return "Connection error"
		HTTPRequest.RESULT_NO_RESPONSE: return "No response (timeout)"
		HTTPRequest.RESULT_REQUEST_FAILED: return "Request failed"
		HTTPRequest.RESULT_BODY_SIZE_LIMIT_EXCEEDED: return "Body too large"
		_: return "Error " + str(code)

func _start_board(game_id: String, player_idx: int) -> void:
	var board_scene = load("res://board.tscn")
	var board = board_scene.instantiate()
	add_child(board)
	board.setup(_api, game_id, player_idx)
	visible = false

func _on_merchant_closed() -> void:
	visible = true
	status_label.text = ""

func _load_setting(key: String) -> String:
	var path = "user://godot_client_settings.cfg"
	var config = ConfigFile.new()
	if config.load(path) != OK:
		return ""
	return config.get_value("settings", key, "")

func _save_setting(key: String, value: String) -> void:
	var path = "user://godot_client_settings.cfg"
	var config = ConfigFile.new()
	config.load(path)
	config.set_value("settings", key, value)
	config.save(path)