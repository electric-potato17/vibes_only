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
signal card_removed(card)  # Signal to notify when card is removed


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
	#print("LOADING "+sprite_path)
	if sprite_path != "":
		var texture = load(sprite_path)
		if texture:
			var texture_rect = TextureRect.new()
			texture_rect.texture = texture
			texture_rect.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
			texture_rect.expand_mode = TextureRect.EXPAND_FIT_WIDTH_PROPORTIONAL
			add_child(texture_rect)
		else:
			print("FAILED LOADING CARD " + sprite_path)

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




### Removal + animations 


func remove_card(animate: bool = true, animation_type: String = "fade"):
	if not is_inside_tree():
		print("Card already removed or not in scene")
		return
	
	print("Removing card: ", card_data.get("data", {}).get("name", "Unknown"))
	
	# Remove from board scene arrays automatically
	var board = get_parent()
	if board and board.has_method("remove_card_from_arrays"):
		board.remove_card_from_arrays(self)
	
	# Emit signal before removal
	card_removed.emit(self)
	
	if animate:
		await play_removal_animation(animation_type)
		queue_free()
	else:
		queue_free()

func play_removal_animation(animation_type: String) -> Tween:
	"""Play animation before card removal"""
	var tween = create_tween()
	
	match animation_type:
		"fade":
			tween.tween_property(self, "modulate", Color(1, 1, 1, 0), 0.3)
		
		"shrink":
			tween.parallel().tween_property(self, "scale", Vector2.ZERO, 0.4)
			tween.parallel().tween_property(self, "rotation_degrees", 180, 0.4)
		
		"dissolve":
			# Fade and shrink combo
			tween.parallel().tween_property(self, "modulate", Color(1, 1, 1, 0), 0.5)
			tween.parallel().tween_property(self, "scale", Vector2(0.2, 0.2), 0.5)
			tween.parallel().tween_property(self, "rotation_degrees", 360, 0.5)
		
		"poof":
			# Quick scale up then disappear
			tween.tween_property(self, "scale", Vector2(1.3, 1.3), 0.1)
			tween.tween_property(self, "scale", Vector2.ZERO, 0.2)
			tween.parallel().tween_property(self, "modulate", Color(1, 1, 1, 0), 0.2)
		
		"melt":
			# Use your existing melt_away animation
			await melt_away()
			return tween  # Return early since melt_away handles the tween
		
		_:
			# Default fade
			tween.tween_property(self, "modulate", Color(1, 1, 1, 0), 0.3)
	
	return tween

# Convenience functions for specific removal types
func destroy_card():
	"""Remove card with destruction animation"""
	remove_card(true, "poof")

func sacrifice_card():
	"""Remove card with sacrifice animation"""
	remove_card(true, "dissolve")

func discard_card():
	"""Remove card with simple fade"""
	remove_card(true, "fade")

func banish_card():
	"""Remove card immediately (no animation)"""
	remove_card(false)

#### ANimations

func destroy_card_animation():
	explosion_burst(0.1)
	await get_tree().create_timer(0.2).timeout
	melt_away(0.3)

func card_spawn_animation():
	typewriter_reveal()
	await get_tree().create_timer(0.1).timeout
	glow_pulse(0.4, Color.GOLD)

func damage_animation():
	rubber_band_snap()
	electric_buzz()


# Simpler shake function for Card class
func shake_card(duration: float = 0.2, strength: float = 4.0):
	"""Simple shake animation for scoring emphasis"""
	var original_pos = position
	var tween = create_tween()
	
	# Set up the shake sequence
	var shake_count = 6
	var shake_duration = duration / shake_count
	
	for i in range(shake_count):
		var offset_x = randf_range(-strength, strength)
		var offset_y = randf_range(-strength/2, strength/2)
		var shake_pos = original_pos + Vector2(offset_x, offset_y)
		
		tween.tween_property(self, "position", shake_pos, shake_duration / 2)
		tween.tween_property(self, "position", original_pos, shake_duration / 2)
	
	# Ensure we end at original position
	tween.tween_property(self, "position", original_pos, 0.1)


# Add this to your Card class (card.gd)

func glow_pulse(duration: float = 0.4, glow_color: Color = Color.YELLOW):
	"""Cool glow pulse animation for special effects"""
	if not is_inside_tree():
		return
	
	# Create a glow effect using modulate
	var original_modulate = modulate
	var original_scale = scale
	
	var tween = create_tween()
	tween.set_parallel(true)  # Allow multiple animations at once
	
	# Pulse the glow color
	tween.tween_property(self, "modulate", glow_color, duration / 4)
	tween.tween_property(self, "modulate", original_modulate, duration / 4).set_delay(duration / 4)
	tween.tween_property(self, "modulate", glow_color, duration / 4).set_delay(duration / 2)
	tween.tween_property(self, "modulate", original_modulate, duration / 4).set_delay(3 * duration / 4)
	
	# Scale pulse for extra emphasis
	tween.tween_property(self, "scale", original_scale * 1.1, duration / 4)
	tween.tween_property(self, "scale", original_scale, duration / 4).set_delay(duration / 4)
	tween.tween_property(self, "scale", original_scale * 1.05, duration / 4).set_delay(duration / 2)
	tween.tween_property(self, "scale", original_scale, duration / 4).set_delay(3 * duration / 4)

# Add this to your Card class (card.gd)

func float_highlight(duration: float = 0.4):
	"""Float up and gently bob to highlight the card"""
	if not is_inside_tree():
		return
	
	var original_pos = position
	var original_rotation = rotation_degrees
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# Float up
	var float_height = -15.0
	tween.tween_property(self, "position", original_pos + Vector2(0, float_height), duration / 3)
	
	# Gentle bob
	tween.tween_property(self, "position", original_pos + Vector2(0, float_height - 5), duration / 6).set_delay(duration / 3)
	tween.tween_property(self, "position", original_pos + Vector2(0, float_height), duration / 6).set_delay(duration / 2)
	
	# Float back down
	tween.tween_property(self, "position", original_pos, duration / 3).set_delay(2 * duration / 3)
	
	# Subtle rotation wiggle
	tween.tween_property(self, "rotation_degrees", original_rotation + 2, duration / 4)
	tween.tween_property(self, "rotation_degrees", original_rotation - 2, duration / 4).set_delay(duration / 4)
	tween.tween_property(self, "rotation_degrees", original_rotation, duration / 2).set_delay(duration / 2)

# Add these to your Card class (card.gd)

func spin_flip(duration: float = 0.5):
	"""Dramatic spin and flip animation"""
	if not is_inside_tree():
		return
	
	var original_rotation = rotation_degrees
	var original_scale = scale
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# Full 360 spin
	tween.tween_property(self, "rotation_degrees", original_rotation + 360, duration)
	
	# Scale down and back up for flip effect
	tween.tween_property(self, "scale", Vector2(original_scale.x * 0.1, original_scale.y), duration / 2)
	tween.tween_property(self, "scale", original_scale, duration / 2).set_delay(duration / 2)

func bounce_entrance(duration: float = 0.6):
	"""Bouncy entrance animation like the card is dropping in"""
	if not is_inside_tree():
		return
	
	var original_pos = position
	var original_scale = scale
	
	# Start from above and smaller
	position.y -= 50
	scale = Vector2.ZERO
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# Bounce down with overshoot
	tween.tween_property(self, "position", original_pos + Vector2(0, 10), duration / 2).set_ease(Tween.EASE_OUT).set_trans(Tween.TRANS_BOUNCE)
	tween.tween_property(self, "position", original_pos, duration / 2).set_delay(duration / 2)
	
	# Scale up with bounce
	tween.tween_property(self, "scale", original_scale * 1.2, duration / 3).set_ease(Tween.EASE_OUT)
	tween.tween_property(self, "scale", original_scale, duration / 3).set_delay(duration / 3)

func wobbly_jelly(duration: float = 0.4):
	"""Jelly-like wobble animation"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	
	var tween = create_tween()
	
	# Squish and stretch like jelly
	tween.tween_property(self, "scale", Vector2(original_scale.x * 1.3, original_scale.y * 0.7), duration / 6)
	tween.tween_property(self, "scale", Vector2(original_scale.x * 0.8, original_scale.y * 1.2), duration / 6)
	tween.tween_property(self, "scale", Vector2(original_scale.x * 1.1, original_scale.y * 0.9), duration / 6)
	tween.tween_property(self, "scale", Vector2(original_scale.x * 0.95, original_scale.y * 1.05), duration / 6)
	tween.tween_property(self, "scale", Vector2(original_scale.x * 1.02, original_scale.y * 0.98), duration / 6)
	tween.tween_property(self, "scale", original_scale, duration / 6)

func fade_ghost(duration: float = 0.5):
	"""Fade in and out like a ghost"""
	if not is_inside_tree():
		return
	
	var original_modulate = modulate
	
	var tween = create_tween()
	
	# Fade to transparent and back
	tween.tween_property(self, "modulate", Color(1, 1, 1, 0.3), duration / 3)
	tween.tween_property(self, "modulate", Color(1, 1, 1, 0.1), duration / 3)
	tween.tween_property(self, "modulate", original_modulate, duration / 3)

func electric_buzz(duration: float = 0.3):
	"""Rapid small movements like electric shock"""
	if not is_inside_tree():
		return
	
	var original_pos = position
	var tween = create_tween()
	
	# Rapid tiny movements
	for i in range(12):
		var buzz_x = randf_range(-2.0, 2.0)
		var buzz_y = randf_range(-2.0, 2.0)
		var buzz_pos = original_pos + Vector2(buzz_x, buzz_y)
		tween.tween_property(self, "position", buzz_pos, duration / 12)
	
	# Return to original
	tween.tween_property(self, "position", original_pos, 0.05)

# Add these to your Card class (card.gd)

func melt_away(duration: float = 0.6):
	"""Card melts downward like it's dissolving"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	var original_pos = position
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# Stretch down and squish horizontally
	tween.tween_property(self, "scale", Vector2(original_scale.x * 1.4, original_scale.y * 0.1), duration)
	tween.tween_property(self, "position", original_pos + Vector2(0, 30), duration)
	tween.tween_property(self, "modulate", Color(1, 1, 1, 0), duration * 0.8)
	
	# Snap back to normal
	await tween.finished
	scale = original_scale
	position = original_pos
	modulate = Color(1, 1, 1, 1)

func explosion_burst(duration: float = 0.4):
	"""Explosive burst outward then snap back"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	var original_rotation = rotation_degrees
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# Explode outward
	tween.tween_property(self, "scale", original_scale * 2.5, duration / 3).set_ease(Tween.EASE_OUT)
	tween.tween_property(self, "rotation_degrees", original_rotation + 180, duration / 3)
	tween.tween_property(self, "modulate", Color(1.5, 1.5, 1.5, 0.7), duration / 3)
	
	# Snap back with overshoot
	tween.tween_property(self, "scale", original_scale * 0.8, duration / 6).set_delay(duration / 3)
	tween.tween_property(self, "scale", original_scale, duration / 6).set_delay(duration / 2)
	tween.tween_property(self, "rotation_degrees", original_rotation, duration / 3).set_delay(duration / 3)
	tween.tween_property(self, "modulate", Color(1, 1, 1, 1), duration / 3).set_delay(duration / 3)

func typewriter_reveal(duration: float = 0.5):
	"""Reveal like text being typed, left to right"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	
	# Start invisible and squished horizontally
	scale = Vector2(0, original_scale.y)
	
	var tween = create_tween()
	
	# Expand horizontally like typing
	tween.tween_property(self, "scale", Vector2(original_scale.x * 1.1, original_scale.y), duration * 0.8).set_ease(Tween.EASE_OUT)
	tween.tween_property(self, "scale", original_scale, duration * 0.2)

func pendulum_swing(duration: float = 0.6):
	"""Swing back and forth like a pendulum"""
	if not is_inside_tree():
		return
	
	var original_rotation = rotation_degrees
	
	var tween = create_tween()
	
	# Big swing left
	tween.tween_property(self, "rotation_degrees", original_rotation - 25, duration / 6).set_ease(Tween.EASE_OUT)
	# Swing right
	tween.tween_property(self, "rotation_degrees", original_rotation + 20, duration / 3).set_ease(Tween.EASE_IN_OUT)
	# Smaller swing left
	tween.tween_property(self, "rotation_degrees", original_rotation - 10, duration / 4).set_ease(Tween.EASE_IN_OUT)
	# Final settle
	tween.tween_property(self, "rotation_degrees", original_rotation, duration / 4).set_ease(Tween.EASE_OUT)

func matrix_glitch(duration: float = 0.4):
	"""Digital glitch effect with rapid position/scale changes"""
	if not is_inside_tree():
		return
	
	var original_pos = position
	var original_scale = scale
	var original_modulate = modulate
	
	var tween = create_tween()
	
	# Rapid glitch movements
	for i in range(8):
		var glitch_delay = float(i) * (duration / 8)
		
		# Random glitch position
		var glitch_x = randf_range(-8, 8)
		var glitch_y = randf_range(-8, 8)
		var glitch_scale = randf_range(0.9, 1.1)
		var glitch_color = Color(randf_range(0.8, 1.2), randf_range(0.8, 1.2), randf_range(0.8, 1.2))
		
		tween.tween_callback(_apply_glitch.bind(
			original_pos + Vector2(glitch_x, glitch_y),
			original_scale * glitch_scale,
			glitch_color
		)).set_delay(glitch_delay)
	
	# Return to normal
	tween.tween_callback(_apply_glitch.bind(original_pos, original_scale, original_modulate)).set_delay(duration)

func _apply_glitch(pos: Vector2, scale_val: Vector2, color: Color):
	position = pos
	scale = scale_val
	modulate = color

func rubber_band_snap(duration: float = 0.5):
	"""Stretch like rubber band then snap back"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	var original_pos = position
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# Stretch horizontally and move
	tween.tween_property(self, "scale", Vector2(original_scale.x * 2.0, original_scale.y * 0.6), duration / 2).set_ease(Tween.EASE_OUT)
	tween.tween_property(self, "position", original_pos + Vector2(15, 0), duration / 2)
	
	# Snap back with overshoot
	tween.tween_property(self, "scale", Vector2(original_scale.x * 0.7, original_scale.y * 1.3), duration / 4).set_delay(duration / 2)
	tween.tween_property(self, "scale", original_scale, duration / 4).set_delay(3 * duration / 4)
	tween.tween_property(self, "position", original_pos, duration / 2).set_delay(duration / 2).set_ease(Tween.EASE_IN)

# Add these to your Card class (card.gd)

func spiral_tornado(duration: float = 0.5):
	"""Card spins in a spiral getting smaller then bigger"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	var original_rotation = rotation_degrees
	var original_pos = position
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# Spiral inward while spinning
	tween.tween_method(_spiral_step, 0.0, 1.0, duration / 2)
	tween.tween_property(self, "rotation_degrees", original_rotation + 720, duration / 2)
	
	# Spiral back out
	tween.tween_method(_spiral_step, 1.0, 0.0, duration / 2).set_delay(duration / 2)
	tween.tween_property(self, "rotation_degrees", original_rotation + 1080, duration / 2).set_delay(duration / 2)

func _spiral_step(progress: float):
	var original_scale = Vector2(1, 1)  # Assuming default scale
	var spiral_scale = original_scale * (1.0 - progress * 0.8)
	scale = spiral_scale

func bubble_pop(duration: float = 0.3):
	"""Inflate like a bubble then pop with particles effect"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	var original_modulate = modulate
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# Inflate like bubble
	tween.tween_property(self, "scale", original_scale * 1.5, duration * 0.7).set_ease(Tween.EASE_OUT)
	tween.tween_property(self, "modulate", Color(1, 1, 1, 0.8), duration * 0.7)
	
	# Pop!
	tween.tween_property(self, "scale", original_scale * 2.2, duration * 0.15).set_delay(duration * 0.7)
	tween.tween_property(self, "modulate", Color(1, 1, 1, 0.3), duration * 0.15).set_delay(duration * 0.7)
	
	# Reset
	tween.tween_callback(_reset_to_normal.bind(original_scale, original_modulate)).set_delay(duration * 0.85)

func _reset_to_normal(orig_scale: Vector2, orig_modulate: Color):
	scale = orig_scale
	modulate = orig_modulate

func teleport_blink(duration: float = 0.4):
	"""Blink out of existence then back in at slightly different position"""
	if not is_inside_tree():
		return
	
	var original_pos = position
	var original_scale = scale
	
	var tween = create_tween()
	
	# Shrink and fade out
	tween.tween_property(self, "scale", Vector2.ZERO, duration / 3)
	tween.tween_property(self, "modulate", Color(1, 1, 1, 0), duration / 3)
	
	# Pause in void
	tween.tween_callback(_teleport_jump.bind(original_pos)).set_delay(duration / 3)
	
	# Reappear
	tween.tween_property(self, "scale", original_scale * 1.2, duration / 4).set_delay(duration / 2)
	tween.tween_property(self, "modulate", Color(1, 1, 1, 1), duration / 4).set_delay(duration / 2)
	tween.tween_property(self, "scale", original_scale, duration / 6).set_delay(3 * duration / 4)

func _teleport_jump(original_pos: Vector2):
	# Slight position change during teleport
	var offset = Vector2(randf_range(-10, 10), randf_range(-5, 5))
	position = original_pos + offset

func liquid_wave(duration: float = 0.6):
	"""Ripple effect like dropping stone in water"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	
	var tween = create_tween()
	
	# Multiple ripple waves
	for i in range(3):
		var delay = float(i) * (duration / 5)
		var wave_duration = duration / 3
		
		tween.tween_property(self, "scale", Vector2(original_scale.x * (1.2 + i * 0.1), original_scale.y * (0.8 - i * 0.1)), wave_duration / 2).set_delay(delay)
		tween.tween_property(self, "scale", original_scale, wave_duration / 2).set_delay(delay + wave_duration / 2)

func origami_fold(duration: float = 0.5):
	"""Fold like origami paper"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	var original_rotation = rotation_degrees
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# Fold horizontally
	tween.tween_property(self, "scale", Vector2(0, original_scale.y), duration / 4)
	tween.tween_property(self, "rotation_degrees", original_rotation + 90, duration / 4)
	
	# Fold vertically  
	tween.tween_property(self, "scale", Vector2(0, 0), duration / 4).set_delay(duration / 4)
	tween.tween_property(self, "rotation_degrees", original_rotation + 180, duration / 4).set_delay(duration / 4)
	
	# Unfold
	tween.tween_property(self, "scale", Vector2(0, original_scale.y), duration / 4).set_delay(duration / 2)
	tween.tween_property(self, "rotation_degrees", original_rotation + 90, duration / 4).set_delay(duration / 2)
	
	# Final unfold
	tween.tween_property(self, "scale", original_scale, duration / 4).set_delay(3 * duration / 4)
	tween.tween_property(self, "rotation_degrees", original_rotation, duration / 4).set_delay(3 * duration / 4)

func heartbeat_pulse(duration: float = 0.6):
	"""Double pulse like a heartbeat"""
	if not is_inside_tree():
		return
	
	var original_scale = scale
	var beat_color = Color(1.2, 0.8, 0.8)  # Slightly red tint
	
	var tween = create_tween()
	tween.set_parallel(true)
	
	# First beat
	tween.tween_property(self, "scale", original_scale * 1.15, duration / 8)
	tween.tween_property(self, "modulate", beat_color, duration / 8)
	tween.tween_property(self, "scale", original_scale, duration / 8).set_delay(duration / 8)
	tween.tween_property(self, "modulate", Color.WHITE, duration / 8).set_delay(duration / 8)
	
	# Second beat (stronger)
	tween.tween_property(self, "scale", original_scale * 1.25, duration / 6).set_delay(duration / 3)
	tween.tween_property(self, "modulate", beat_color, duration / 6).set_delay(duration / 3)
	tween.tween_property(self, "scale", original_scale, duration / 3).set_delay(duration / 2)
	tween.tween_property(self, "modulate", Color.WHITE, duration / 3).set_delay(duration / 2)
