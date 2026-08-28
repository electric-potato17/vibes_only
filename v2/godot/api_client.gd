# HTTP API client for the v2 card game server.
# All methods are async — they use HTTPRequest internally and await responses.
# Usage: var client = ApiClient.new("http://localhost:8080")
extends RefCounted
class_name ApiClient

var base_url: String
var _http: HTTPRequest
var _parent: Node  # parent node for creating temp HTTPRequest children

# Response from state/action/replay endpoints
class ApiResponse:
	var state: Dictionary  # parsed GameState
	var events: Array      # animation events
	var seq: int           # event sequence number

func _init(url: String = "http://localhost:8080"):
	base_url = url

# Attach an HTTPRequest node from the scene tree so we can make requests.
# Call this once before using the client.
func setup(parent_node: Node) -> void:
	_parent = parent_node
	_http = HTTPRequest.new()
	parent_node.add_child(_http)

# ── API Calls ───────────────────────────────────────────────────────────────

# POST /api/games — create a game from two deck IDs
# Returns: game_id string
func create_game(deck_id_0: String, deck_id_1: String) -> String:
	var body = {"deck_ids": [deck_id_0, deck_id_1]}
	var resp = await _post("/api/games", body)
	if resp.error != OK:
		push_error("ApiClient.create_game error: ", resp.error_string)
		return ""
	var data = _parse_json(resp.body)
	if data == null:
		return ""
	return data.get("game_id", "")

# GET /api/games/{game_id}/state — get current state + all animation events
func get_state(game_id: String) -> ApiResponse:
	var resp = await _http_get("/api/games/" + game_id + "/state")
	if resp.error != OK:
		push_error("ApiClient.get_state error: ", resp.error_string)
		return null
	return _parse_response(resp.body)

# GET /api/games/{game_id}/replay?from=N — get events since seq N
func get_replay(game_id: String, from: int) -> ApiResponse:
	var resp = await _http_get("/api/games/" + game_id + "/replay?from=" + str(from))
	if resp.error != OK:
		push_error("ApiClient.get_replay error: ", resp.error_string)
		return null
	return _parse_response(resp.body)

# POST /api/games/{game_id}/action — submit a player action
# type: "play_hand" | "end_turn" | "discard_hand_card"
# payload: {"hand_indices": [0, 2]} or {"hand_index": 3} etc.
func post_action(game_id: String, player: int, action_type: String, payload: Dictionary) -> ApiResponse:
	var body = {
		"player": player,
		"type": action_type,
		"payload": payload,
	}
	var resp = await _post("/api/games/" + game_id + "/action", body)
	if resp.error != OK:
		push_error("ApiClient.post_action error: ", resp.error_string, " body: ", body)
		return null
	return _parse_response(resp.body)

# ── Internal HTTP helpers ───────────────────────────────────────────────────

func _http_get(path: String) -> Dictionary:
	var url = base_url + path
	_http.request(url)
	var resp = await _http.request_completed
	return {
		"error": resp[0],
		"response_code": resp[1],
		"headers": resp[2],
		"body": resp[3].get_string_from_utf8(),
		"error_string": _error_string(resp[0]),
	}

func _post(path: String, body_dict: Dictionary) -> Dictionary:
	var url = base_url + path
	var json_body = JSON.stringify(body_dict)
	var headers = ["Content-Type: application/json"]
	_http.request(url, headers, HTTPClient.METHOD_POST, json_body)
	var resp = await _http.request_completed
	return {
		"error": resp[0],
		"response_code": resp[1],
		"headers": resp[2],
		"body": resp[3].get_string_from_utf8(),
		"error_string": _error_string(resp[0]),
	}

func _error_string(code: int) -> String:
	match code:
		HTTPRequest.RESULT_SUCCESS: return "OK"
		HTTPRequest.RESULT_CHUNKED_BODY_SIZE_MISMATCH: return "Chunked body size mismatch"
		HTTPRequest.RESULT_CANT_CONNECT: return "Cannot connect — is the server running?"
		HTTPRequest.RESULT_CANT_RESOLVE: return "Cannot resolve host"
		HTTPRequest.RESULT_CONNECTION_ERROR: return "Connection error"
		HTTPRequest.RESULT_NO_RESPONSE: return "No response"
		HTTPRequest.RESULT_BODY_SIZE_LIMIT_EXCEEDED: return "Body size limit exceeded"
		HTTPRequest.RESULT_REQUEST_FAILED: return "Request failed"
		HTTPRequest.RESULT_DOWNLOAD_FILE_CANT_OPEN: return "Cannot open download file"
		HTTPRequest.RESULT_DOWNLOAD_FILE_WRITE_ERROR: return "Download file write error"
		_ : return "Unknown error " + str(code)

func _parse_json(body: String):
	var json = JSON.new()
	var err = json.parse(body)
	if err != OK:
		push_error("ApiClient: JSON parse error: ", json.error_string)
		return null
	return json.data

func _parse_response(body: String) -> ApiResponse:
	var data = _parse_json(body)
	if data == null:
		return null
	var resp = ApiResponse.new()
	resp.state = data.get("state", {})
	resp.events = data.get("events", [])
	resp.seq = data.get("seq", 0)
	return resp

# GET /api/decks/{id}/currency — get current coins
func get_coins(deck_id: String) -> Dictionary:
	var url = base_url + "/api/decks/" + deck_id + "/currency"
	var http = HTTPRequest.new()
	_parent.add_child(http)
	http.request(url)
	var resp = await http.request_completed
	http.queue_free()

	if resp[0] != OK or resp[1] != 200:
		return {}

	var json = JSON.new()
	var err = json.parse(resp[3].get_string_from_utf8())
	if err != OK:
		return {}
	return json.data

# ─── Street Merchant API ─────────────────────────────────────────────────────

func get_merchant(deck_id: String) -> Dictionary:
	"""GET /api/decks/{id}/merchant"""
	var url = base_url + "/api/decks/" + deck_id + "/merchant"
	var http = HTTPRequest.new()
	_parent.add_child(http)
	http.request(url)
	var resp = await http.request_completed
	http.queue_free()

	if resp[0] != OK or resp[1] != 200:
		return {}

	var json = JSON.new()
	var err = json.parse(resp[3].get_string_from_utf8())
	if err != OK:
		return {}
	return json.data

func execute_merchant_service(deck_id: String, service_index: int) -> Dictionary:
	"""POST /api/decks/{id}/merchant/service"""
	var url = base_url + "/api/decks/" + deck_id + "/merchant/service"
	var body = {"service_index": service_index}
	var json_body = JSON.stringify(body)
	var http = HTTPRequest.new()
	_parent.add_child(http)
	http.request(url, ["Content-Type: application/json"], HTTPClient.METHOD_POST, json_body)
	var resp = await http.request_completed
	http.queue_free()

	if resp[0] != OK or resp[1] != 200:
		return {}

	var json = JSON.new()
	var err = json.parse(resp[3].get_string_from_utf8())
	if err != OK:
		return {}
	return json.data

func get_contacts(deck_id: String) -> Array:
	"""GET /api/decks/{id}/contacts"""
	var url = base_url + "/api/decks/" + deck_id + "/contacts"
	var http = HTTPRequest.new()
	_parent.add_child(http)
	http.request(url)
	var resp = await http.request_completed
	http.queue_free()

	if resp[0] != OK or resp[1] != 200:
		return []

	var json = JSON.new()
	var err = json.parse(resp[3].get_string_from_utf8())
	if err != OK:
		return []
	return json.data.get("contacts", [])

func buy_contact(deck_id: String, contact_id: String) -> Dictionary:
	"""POST /api/decks/{id}/contacts"""
	var url = base_url + "/api/decks/" + deck_id + "/contacts"
	var body = {"contact_id": contact_id}
	var json_body = JSON.stringify(body)
	var http = HTTPRequest.new()
	_parent.add_child(http)
	http.request(url, ["Content-Type: application/json"], HTTPClient.METHOD_POST, json_body)
	var resp = await http.request_completed
	http.queue_free()

	if resp[0] != OK or resp[1] != 200:
		return {}

	var json = JSON.new()
	var err = json.parse(resp[3].get_string_from_utf8())
	if err != OK:
		return {}
	return json.data