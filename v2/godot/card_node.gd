# CardNode — visual card displayed on the board.
# Created programmatically — no .tscn needed.
# Has sprite, name label, duration label, color tint, selection highlight, ghost overlay.
class_name CardNode
extends Control

# Preload CardData for card definitions
const CardData = preload("res://card_data.gd")

# ── Card data ──
var card_id: String = ""
var card_key: String = ""

# ── Visual elements ──
var _bg: ColorRect
var _sprite: TextureRect
var _name_label: Label
var _duration_label: Label
var _selection_highlight: ColorRect
var _ghost_overlay: ColorRect
var _score_label: Label

# ── State ──
var _selected: bool = false
var _ghost_mode: bool = false
var _face_down: bool = false

# Signals
signal card_selected(card_node)
signal card_deselected(card_node)
signal card_drag_started(card_node, drag_offset: Vector2)

# Constants
const CARD_SIZE := Vector2(100, 140)
const CARD_SPRITE_SIZE := Vector2(80, 80)

func _init():
	custom_minimum_size = CARD_SIZE
	size = CARD_SIZE
	mouse_filter = Control.MOUSE_FILTER_PASS
	mouse_default_cursor_shape = CURSOR_POINTING_HAND

func setup(key: String, cid: String, dur: int, col: String) -> void:
	card_key = key
	card_id = cid
	_build_ui(key, dur, col)

func _build_ui(key: String, dur: int, col: String) -> void:
	_bg = ColorRect.new()
	_bg.color = CardData.get_color(key)
	_bg.size = CARD_SIZE
	_bg.position = Vector2.ZERO
	_bg.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(_bg)

	var darken = ColorRect.new()
	darken.color = Color(0, 0, 0, 0.2)
	darken.size = CARD_SIZE
	darken.position = Vector2.ZERO
	darken.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(darken)

	var sprite_path = "res://assets/" + key + ".png"
	_sprite = TextureRect.new()
	_sprite.size = CARD_SPRITE_SIZE
	_sprite.position = Vector2((CARD_SIZE.x - CARD_SPRITE_SIZE.x) / 2, 10)
	_sprite.expand_mode = TextureRect.EXPAND_FIT_WIDTH_PROPORTIONAL
	_sprite.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	_sprite.mouse_filter = Control.MOUSE_FILTER_IGNORE
	if ResourceLoader.exists(sprite_path):
		_sprite.texture = load(sprite_path)
	else:
		_sprite.modulate = Color(1, 1, 1, 0.3)
	add_child(_sprite)

	_name_label = Label.new()
	_name_label.text = CardData.get_name(key)
	_name_label.size = Vector2(CARD_SIZE.x - 8, 24)
	_name_label.position = Vector2(4, CARD_SIZE.y - 44)
	_name_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_name_label.vertical_alignment = VERTICAL_ALIGNMENT_BOTTOM
	_name_label.add_theme_color_override("font_color", Color.WHITE)
	_name_label.add_theme_constant_override("shadow_offset_x", 1)
	_name_label.add_theme_constant_override("shadow_offset_y", 1)
	_name_label.add_theme_color_override("font_shadow_color", Color(0, 0, 0, 0.8))
	_name_label.add_theme_font_size_override("font_size", 10)
	_name_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(_name_label)

	var score = CardData.get_score(key)
	if score > 0:
		_score_label = Label.new()
		_score_label.text = "+" + str(score)
		_score_label.size = Vector2(30, 20)
		_score_label.position = Vector2(CARD_SIZE.x - 34, 4)
		_score_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		_score_label.add_theme_color_override("font_color", Color.YELLOW)
		_score_label.add_theme_font_size_override("font_size", 14)
		_score_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(_score_label)

	if dur > 0:
		_duration_label = Label.new()
		_duration_label.text = "♾" if dur >= 999 else str(dur)
		_duration_label.size = Vector2(24, 18)
		_duration_label.position = Vector2(4, 4)
		_duration_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		_duration_label.add_theme_color_override("font_color", Color.CYAN)
		_duration_label.add_theme_font_size_override("font_size", 12)
		_duration_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(_duration_label)

	_selection_highlight = ColorRect.new()
	_selection_highlight.color = Color(1, 1, 0, 0.3)
	_selection_highlight.size = CARD_SIZE + Vector2(4, 4)
	_selection_highlight.position = Vector2(-2, -2)
	_selection_highlight.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_selection_highlight.hide()
	add_child(_selection_highlight)

	_ghost_overlay = ColorRect.new()
	_ghost_overlay.color = Color(0.5, 0.5, 1, 0.15)
	_ghost_overlay.size = CARD_SIZE
	_ghost_overlay.position = Vector2.ZERO
	_ghost_overlay.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_ghost_overlay.hide()
	add_child(_ghost_overlay)

# ── Selection ────────────────────────────────────────────────────────────────

func set_selected(on: bool) -> void:
	_selected = on
	if on:
		_selection_highlight.show()
		z_index = 10
	else:
		_selection_highlight.hide()
		z_index = 0

func is_selected() -> bool:
	return _selected

func toggle_selected() -> void:
	set_selected(not _selected)

# ── Ghost mode ───────────────────────────────────────────────────────────────

func set_ghost_mode(on: bool) -> void:
	_ghost_mode = on
	if on:
		_ghost_overlay.show()
		modulate = Color(1, 1, 1, 0.7)
	else:
		_ghost_overlay.hide()
		modulate = Color.WHITE

func is_ghost() -> bool:
	return _ghost_mode

# ── Face down ────────────────────────────────────────────────────────────────

func set_face_down(on: bool) -> void:
	_face_down = on
	_sprite.visible = not on
	_name_label.visible = not on
	if _score_label:
		_score_label.visible = not on
	if on:
		_bg.color = Color(0.3, 0.2, 0.5)

# ── Input ────────────────────────────────────────────────────────────────────

var _is_dragging: bool = false
var _drag_offset: Vector2 = Vector2.ZERO
var _original_position: Vector2 = Vector2.ZERO

func _gui_input(event: InputEvent) -> void:
	if event is InputEventMouseButton:
		var mb = event as InputEventMouseButton
		if mb.button_index == MOUSE_BUTTON_LEFT:
			if mb.pressed:
				_drag_offset = get_global_mouse_position() - global_position
				_original_position = position
				_is_dragging = false
				accept_event()
			else:
				if not _is_dragging:
					toggle_selected()
					if _selected:
						emit_signal("card_selected", self)
					else:
						emit_signal("card_deselected", self)
				_is_dragging = false
				accept_event()

func _process(_delta: float) -> void:
	if _is_dragging:
		var mouse_pos = get_global_mouse_position()
		global_position = mouse_pos - _drag_offset

# ── Animations ───────────────────────────────────────────────────────────────

func play_entrance(target_pos: Vector2) -> void:
	position = target_pos + Vector2(0, -100)
	scale = Vector2(0.5, 0.5)
	modulate = Color(1, 1, 1, 0)
	var tween = create_tween()
	tween.set_parallel(true)
	tween.tween_property(self, "position", target_pos, 0.3).set_ease(Tween.EASE_OUT).set_trans(Tween.TRANS_BOUNCE)
	tween.tween_property(self, "scale", Vector2.ONE, 0.3).set_ease(Tween.EASE_OUT)
	tween.tween_property(self, "modulate", Color.WHITE, 0.2)
	await tween.finished

func play_discard(target_pos: Vector2) -> void:
	var tween = create_tween()
	tween.set_parallel(true)
	tween.tween_property(self, "position", target_pos, 0.4).set_ease(Tween.EASE_IN)
	tween.tween_property(self, "scale", Vector2(0.3, 0.3), 0.4)
	tween.tween_property(self, "modulate", Color(1, 1, 1, 0), 0.4)
	await tween.finished

func play_draw_animation(start_pos: Vector2, target_pos: Vector2) -> void:
	position = start_pos
	scale = Vector2(0.3, 0.3)
	modulate = Color(1, 1, 1, 0)
	var tween = create_tween()
	tween.set_parallel(true)
	tween.tween_property(self, "position", target_pos, 0.3).set_ease(Tween.EASE_OUT)
	tween.tween_property(self, "scale", Vector2.ONE, 0.3).set_ease(Tween.EASE_OUT)
	tween.tween_property(self, "modulate", Color.WHITE, 0.15).set_delay(0.15)
	await tween.finished

func play_played_animation(center_pos: Vector2, discard_target: Vector2) -> void:
	z_index = 100
	var tween = create_tween()
	tween.set_parallel(true)
	tween.tween_property(self, "position", center_pos - CARD_SIZE / 2, 0.2).set_ease(Tween.EASE_OUT)
	tween.tween_property(self, "scale", Vector2(1.2, 1.2), 0.2)
	await tween.finished

	var pulse = create_tween()
	pulse.tween_property(self, "scale", Vector2.ONE, 0.1).set_ease(Tween.EASE_OUT)
	await pulse.finished

	await play_discard(discard_target)

func play_score_pulse() -> void:
	var tween = create_tween()
	tween.set_parallel(true)
	tween.tween_property(self, "scale", Vector2(1.15, 1.15), 0.15)
	tween.tween_property(self, "modulate", Color(1, 1, 0.5, 1), 0.15)
	await tween.finished
	var tween2 = create_tween()
	tween2.set_parallel(true)
	tween2.tween_property(self, "scale", Vector2.ONE, 0.15)
	tween2.tween_property(self, "modulate", Color.WHITE, 0.15)
	await tween2.finished

func play_expire() -> void:
	var tween = create_tween()
	tween.tween_property(self, "modulate", Color(0.5, 0.5, 1, 0.3), 0.5)
	tween.tween_property(self, "scale", Vector2(0.8, 0.8), 0.5)
	await tween.finished

func play_floating_text(text: String, color: Color) -> void:
	var label = Label.new()
	label.text = text
	label.add_theme_font_size_override("font_size", 20)
	label.add_theme_color_override("font_color", color)
	label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	label.position = Vector2(-20, -30)
	label.size = Vector2(CARD_SIZE.x + 40, 30)
	add_child(label)
	var tween = create_tween()
	tween.tween_property(label, "position", Vector2(-20, -60), 0.8).set_ease(Tween.EASE_OUT)
	tween.tween_property(label, "modulate", Color(1, 1, 1, 0), 0.8)
	await tween.finished
	label.queue_free()