# nodes/card.gd
extends Control
class_name Card

var card_data: Dictionary
static var metadata: Dictionary
var dialogue_box: Control = null
var is_dragging: bool = false
var drag_offset: Vector2
var original_position: Vector2
var original_rotation: float
var original_z_index: int

func _init(card_key: String = ""):
	custom_minimum_size = Vector2(80, 120)
	
	# Load metadata if not already loaded
	if metadata.is_empty():
		load_card_metadata()
	
	# Load specific card data
	if card_key != "" and card_key in metadata:
		card_data = metadata[card_key]
		setup_card()
	else:
		setup_default_card()

func load_card_metadata():
	var file = FileAccess.open("res://card_data.json", FileAccess.READ)
	if file:
		var json_string = file.get_as_text()
		file.close()
		
		var json = JSON.new()
		var parse_result = json.parse(json_string)
		if parse_result == OK:
			metadata = json.data
		else:
			print("Error parsing JSON: ", json.error_string)

func setup_card():
	# Create background
	var bg = ColorRect.new()
	bg.color = Color.WHITE
	bg.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	add_child(bg)
	
	# Load and display the sprite
	var sprite_path = card_data.get("sprite_path", "")
	if sprite_path != "":
		var texture = load(sprite_path)
		if texture:
			var texture_rect = TextureRect.new()
			texture_rect.texture = texture
			texture_rect.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
			texture_rect.expand_mode = TextureRect.EXPAND_FIT_WIDTH_PROPORTIONAL
			add_child(texture_rect)

func setup_default_card():
	# Fallback white rectangle
	var bg = ColorRect.new()
	bg.color = Color.WHITE
	bg.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	add_child(bg)

func _gui_input(event):
	if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
		if event.pressed:
			# Mouse button pressed - show dialogue and potentially start drag
			show_dialogue()
			start_drag()
		else:
			# Mouse button released - hide dialogue and stop drag
			hide_dialogue()
			if is_dragging:
				stop_drag()
		
		
func stop_drag():
	is_dragging = false
	
	# Tell the board the drag ended
	var board = get_parent()
	if board.has_method("on_card_drag_end"):
		board.on_card_drag_end(self)
	
	# Reset z_index
	z_index = original_z_index

func return_to_hand():
	# Animate back to original position
	var tween = create_tween()
	tween.parallel().tween_property(self, "position", original_position, 0.3)
	tween.parallel().tween_property(self, "rotation", original_rotation, 0.3)
	
func start_drag():
	is_dragging = true
	
	# Store original state
	original_position = position
	original_rotation = rotation
	original_z_index = z_index
	
	# Calculate offset from mouse to card center
	drag_offset = get_global_mouse_position() - (global_position + size / 2)
	
	# Bring card to front and straighten it
	z_index = 1000
	rotation = 0
	
	# Tell the board this specific card instance is being dragged
	var board = get_parent()
	if board.has_method("on_card_drag_start"):
		board.on_card_drag_start(self)

func _process(delta):
	if is_dragging:
		# Follow mouse
		var mouse_pos = get_global_mouse_position()
		global_position = mouse_pos - drag_offset - size / 2


func show_dialogue():
	if dialogue_box:
		return  # Already showing
	
	var dialogue_text = card_data.get("data", {}).get("dialogue", "...")
	
	# Create dialogue box
	dialogue_box = Control.new()
	dialogue_box.custom_minimum_size = Vector2(200, 80)
	dialogue_box.position = Vector2(0, -90)  # Above the card
	
	# Background
	var bg = ColorRect.new()
	bg.color = Color(0.2, 0.2, 0.2, 0.9)
	bg.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	dialogue_box.add_child(bg)
	
	# Text
	var label = Label.new()
	label.text = dialogue_text
	label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	label.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	label.add_theme_color_override("font_color", Color.WHITE)
	dialogue_box.add_child(label)
	
	add_child(dialogue_box)

func _unhandled_input(event):
	if dialogue_box and event is InputEventMouseButton and event.pressed:
		# Check if click was outside the dialogue box
		var global_mouse_pos = get_global_mouse_position()
		var dialogue_rect = Rect2(dialogue_box.global_position, dialogue_box.size)
		var card_rect = Rect2(global_position, size)
		
		if not dialogue_rect.has_point(global_mouse_pos) and not card_rect.has_point(global_mouse_pos):
			hide_dialogue()
			get_viewport().set_input_as_handled()

func set_locked_section(section: String):
	set_meta("locked_section", section)
	
# Helper to get locked section:
func get_locked_section() -> String:
	return get_meta("locked_section", "")

func is_card_locked() -> bool:
	return get_locked_section() != ""

func hide_dialogue():
	if dialogue_box:
		dialogue_box.queue_free()
		dialogue_box = null

func _on_global_input(event):
	if event is InputEventMouseButton and event.pressed:
		hide_dialogue()
