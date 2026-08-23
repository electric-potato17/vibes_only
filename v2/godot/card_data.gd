# Card Data loader for v2 card game.
# Loads card_data.json and provides card definitions.
# Falls back to a minimal set if the file can't be loaded.
extends RefCounted
class_name CardData

# Internal cache: key → {name, score, duration, color, description}
static var _cards: Dictionary = {}
static var _loaded: bool = false

# Fallback sell values for cards
static var _sell_values: Dictionary = {
	"farmer": 3, "knight": 5, "red_ally": 4, "salvager": 6,
	"gardener": 8, "veteran": 10, "coach": 7, "farmer_lord": 12,
}

# Modifier definitions
static var _modifiers: Dictionary = {
	"mod_plus1": {"name": "Polished", "desc": "+1 Score"},
	"mod_delete": {"name": "Disposed", "desc": "Remove Card"},
	"mod_copy": {"name": "Duplicated", "desc": "Duplicate Card"},
	"mod_reroll": {"name": "Transformed", "desc": "Random Transform"},
}

# Color mapping: string → Color
static var color_map: Dictionary = {
	"green": Color("#4CAF50"),
	"red": Color("#E53935"),
	"blue": Color("#1E88E5"),
	"purple": Color("#8E24AA"),
	"yellow": Color("#FDD835"),
	"": Color.WHITE,
}

# Short description of what each card does, for tooltips
static var card_tooltips: Dictionary = {
	"farmer": "Score 2",
	"knight": "Score 3",
	"red_ally": "When any card played, +1 score",
	"red_ally_score": "When any score gained, +1 more",
	"salvager": "When card discarded, draw 1",
	"gardener": "Turn end: +1 per farmer in discard (3 turns)",
	"veteran": "When played: +1 per 2 knights in discard",
	"coach": "When played: draw 1 card",
	"farmer_lord": "Turn end: if 3+ farmers in discard, +3 score (3 turns)",
	"modifier_magnet": "When modifier applied, +2 score",
}

static func initialize() -> void:
	if _loaded:
		return
	_loaded = true

	var file = FileAccess.open("res://card_data.json", FileAccess.READ)
	if file == null:
		push_warning("CardData: could not open card_data.json, using fallback")
		_load_fallback()
		return

	var text = file.get_as_text()
	file.close()

	var json = JSON.new()
	var err = json.parse(text)
	if err != OK:
		push_warning("CardData: JSON parse error: " + json.error_string)
		_load_fallback()
		return

	var data = json.data
	if typeof(data) != TYPE_DICTIONARY:
		push_warning("CardData: expected dict, got " + str(typeof(data)))
		_load_fallback()
		return

	for key in data:
		var entry = data[key]
		if typeof(entry) != TYPE_DICTIONARY:
			continue
		_cards[key] = {
			"name": entry.get("name", key),
			"score": entry.get("score", 0),
			"duration": entry.get("duration", 1),
			"color": entry.get("color", ""),
			"description": entry.get("description", ""),
		}


static func _load_fallback() -> void:
	_cards = {
		"farmer": {"name": "Farmer", "score": 2, "duration": 1, "color": "green", "description": "A humble farmer"},
		"knight": {"name": "Knight", "score": 3, "duration": 1, "color": "red", "description": "A brave warrior"},
		"gardener": {"name": "Gardener", "score": 1, "duration": 3, "color": "green", "description": "Turn end: +1 per farmer"},
		"veteran": {"name": "Veteran", "score": 2, "duration": 1, "color": "red", "description": "+1 per 2 knights in discard"},
		"coach": {"name": "Coach", "score": 1, "duration": 1, "color": "blue", "description": "Draw 1 card"},
		"farmer_lord": {"name": "Farmer Lord", "score": 1, "duration": 3, "color": "green", "description": "3+ farmers = +3 score"},
		"red_ally": {"name": "Red Ally", "score": 0, "duration": 1, "color": "red", "description": "+1 per card played"},
		"salvager": {"name": "Salvager", "score": 0, "duration": 1, "color": "blue", "description": "Draw on discard"},
	}


static func get_card(key: String) -> Dictionary:
	if not _loaded:
		initialize()
	return _cards.get(key, {"name": key, "score": 0, "duration": 1, "color": "", "description": ""})


static func get_name(key: String) -> String:
	return get_card(key).get("name", key)


static func get_score(key: String) -> int:
	return get_card(key).get("score", 0)


static func get_color(key: String) -> Color:
	var color_str = get_card(key).get("color", "")
	return color_map.get(color_str, Color.WHITE)


static func get_duration(key: String) -> int:
	return get_card(key).get("duration", 1)


static func get_description(key: String) -> String:
	return get_card(key).get("description", "")


static func get_tooltip(key: String) -> String:
	return card_tooltips.get(key, get_description(key))


static func get_all_keys() -> Array:
	if not _loaded:
		initialize()
	return _cards.keys()

static func get_sell_value(key: String) -> int:
	return _sell_values.get(key, 2)

static func get_modifier_name(key: String) -> String:
	return _modifiers.get(key, {}).get("name", key)

static func get_modifier_desc(key: String) -> String:
	return _modifiers.get(key, {}).get("desc", "")