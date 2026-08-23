# BlesserAnimation — sparkle → reveal blessed card + modifier
class_name BlesserAnimation
extends Control

const CardData = preload("res://card_data.gd")

var card_key: String
var modifier_key: String
var on_complete: Callable

func _ready() -> void:
	# Full-screen dim
	var dim = ColorRect.new()
	dim.color = Color(0, 0, 0, 0.8)
	dim.size = get_viewport_rect().size
	dim.anchors_preset = PRESET_FULL_RECT
	dim.mouse_filter = MOUSE_FILTER_STOP
	add_child(dim)

	# Center container
	var center = Control.new()
	center.anchors_preset = PRESET_CENTER
	center.size = Vector2(400, 500)
	add_child(center)

	# Title
	var title = Label.new()
	title.text = "🔮 Blessing Ritual"
	title.add_theme_font_size_override("font_size", 32)
	title.add_theme_color_override("font_color", Color(0.5, 0.3, 1.0))
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title.position = Vector2(0, -220)
	title.size = Vector2(400, 50)
	center.add_child(title)

	# Card display area
	var card_bg = ColorRect.new()
	card_bg.name = "CardBg"
	card_bg.color = Color(0.15, 0.1, 0.25)
	card_bg.size = Vector2(300, 400)
	card_bg.position = Vector2(50, -180)
	center.add_child(card_bg)

	# Card sprite
	var sprite = TextureRect.new()
	sprite.name = "CardSprite"
	sprite.size = Vector2(200, 200)
	sprite.position = Vector2(100, -160)
	sprite.expand_mode = TextureRect.EXPAND_FIT_WIDTH_PROPORTIONAL
	sprite.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	center.add_child(sprite)

	# Card name
	var name_label = Label.new()
	name_label.name = "CardName"
	name_label.text = ""
	name_label.add_theme_font_size_override("font_size", 24)
	name_label.add_theme_color_override("font_color", Color(1, 0.9, 1))
	name_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	name_label.position = Vector2(0, 60)
	name_label.size = Vector2(400, 40)
	center.add_child(name_label)

	# Modifier reveal area
	var mod_bg = ColorRect.new()
	mod_bg.name = "ModBg"
	mod_bg.color = Color(0.2, 0.1, 0.35)
	mod_bg.size = Vector2(300, 100)
	mod_bg.position = Vector2(50, 120)
	mod_bg.modulate = Color(1, 1, 1, 0)  # Hidden initially
	center.add_child(mod_bg)

	var mod_label = Label.new()
	mod_label.name = "ModLabel"
	mod_label.text = ""
	mod_label.add_theme_font_size_override("font_size", 20)
	mod_label.add_theme_color_override("font_color", Color(1, 0.5, 1))
	mod_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	mod_label.position = Vector2(0, 140)
	mod_label.size = Vector2(400, 50)
	center.add_child(mod_label)

	var mod_name_label = Label.new()
	mod_name_label.name = "ModNameLabel"
	mod_name_label.text = ""
	mod_name_label.add_theme_font_size_override("font_size", 14)
	mod_name_label.add_theme_color_override("font_color", Color(0.9, 0.7, 0.9))
	mod_name_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	mod_name_label.position = Vector2(0, 180)
	mod_name_label.size = Vector2(400, 30)
	center.add_child(mod_name_label)

	# Close button
	var close_btn = Button.new()
	close_btn.name = "CloseBtn"
	close_btn.text = "CONTINUE"
	close_btn.position = Vector2(150, 230)
	close_btn.size = Vector2(100, 40)
	close_btn.add_theme_font_size_override("font_size", 16)
	close_btn.disabled = true
	close_btn.pressed.connect(queue_free)
	center.add_child(close_btn)

	# Start sequence
	call_deferred("_run_sequence")

func _run_sequence() -> void:
	# Phase 1: Sparkles
	_play_sparkles()
	await get_tree().create_timer(0.8).timeout

	# Phase 2: Card reveal
	_reveal_card()
	await get_tree().create_timer(0.5).timeout

	# Phase 3: Modifier reveal
	_reveal_modifier()
	await get_tree().create_timer(0.5).timeout

	# Phase 4: Enable close
	get_node("CloseBtn").disabled = false

func _play_sparkles() -> void:
	for i in range(12):
		var sparkle = Label.new()
		sparkle.text = ["✨", "⭐", "💫", "🌟"][randi() % 4]
		sparkle.add_theme_font_size_override("font_size", randi() % 16 + 20)
		sparkle.add_theme_color_override("font_color", Color(1, 0.8, 1, 0.9))
		sparkle.position = Vector2(randi() % 400 - 200, randi() % 200 - 150)
		add_child(sparkle)

		var tween = create_tween()
		tween.tween_property(sparkle, "position", sparkle.position + Vector2(randi() % 60 - 30, -80), 1.2).set_ease(Tween.EASE_OUT)
		tween.tween_property(sparkle, "modulate", Color(1, 1, 1, 0), 1.2)
		tween.finished.connect(sparkle.queue_free)

func _reveal_card() -> void:
	var sprite = get_node("CardSprite")
	var name_label = get_node("CardName")

	var tex = load("res://assets/%s.png" % card_key)
	if tex:
		sprite.texture = tex
	else:
		sprite.modulate = Color(1, 1, 1, 0.2)

	name_label.text = CardData.get_name(card_key)

	# Pop-in animation
	sprite.scale = Vector2(0.5, 0.5)
	sprite.modulate = Color(1, 1, 1, 0)
	var tween = create_tween()
	tween.set_parallel(true)
	tween.tween_property(sprite, "scale", Vector2(1, 1), 0.4).set_ease(Tween.EASE_OUT).set_trans(Tween.TRANS_BOUNCE)
	tween.tween_property(sprite, "modulate", Color(1, 1, 1, 1), 0.3)

	# Glow pulse
	var glow_tween = create_tween()
	glow_tween.tween_property(sprite, "modulate", Color(1, 0.5, 1, 1), 0.2).set_delay(0.4)
	glow_tween.tween_property(sprite, "modulate", Color(1, 1, 1, 1), 0.2).set_delay(0.6)

func _reveal_modifier() -> void:
	var mod_bg = get_node("ModBg")
	var mod_label = get_node("ModLabel")
	var mod_name_label = get_node("ModNameLabel")

	mod_label.text = "BLESSED WITH"
	mod_name_label.text = "%s" % CardData.get_modifier_desc(modifier_key)

	mod_bg.modulate = Color(1, 1, 1, 0)
	mod_bg.size = Vector2(300, 100)

	var tween = create_tween()
	tween.set_parallel(true)
	tween.tween_property(mod_bg, "modulate", Color(1, 1, 1, 1), 0.5).set_ease(Tween.EASE_OUT)
	tween.tween_property(mod_bg, "size", Vector2(300, 120), 0.5).set_ease(Tween.EASE_OUT).set_trans(Tween.TRANS_BOUNCE)

	# Pulse the modifier
	var pulse = create_tween()
	pulse.tween_property(mod_bg, "modulate", Color(1, 0.3, 1, 1), 0.3).set_delay(0.5)
	pulse.tween_property(mod_bg, "modulate", Color(0.2, 0.1, 0.35, 1), 0.3).set_delay(0.8)