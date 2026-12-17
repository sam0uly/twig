## Player controller script.
class_name Player
extends CharacterBody2D

@export var speed: float = 200.0
@onready var sprite: Sprite2D = $Sprite2D

func _physics_process(delta: float) -> void:
	var dir := Vector2.ZERO
	if speed > 0.0 and is_on_floor():
		move_and_slide()
	var doc := """multi
line"""
