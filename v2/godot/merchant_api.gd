# Merchant API client extensions
# Add to api_client.gd

func get_merchant(deck_id: String) -> Dictionary:
	"""GET /api/decks/{id}/merchant"""
	var url = base_url + "/api/decks/" + deck_id + "/merchant"
	var http = HTTPRequest.new()
	add_child(http)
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
	add_child(http)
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
	add_child(http)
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
	add_child(http)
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