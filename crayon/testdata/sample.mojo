# Mojo SIMD kernel
@value
struct Vec2:
    var x: Float32
    var y: Float32

fn scale(borrowed v: Vec2, factor: Float32) raises -> Vec2:
    alias TWO = 2
    var msg = f"scaling {v.x:.2f} by %d"
    return Vec2(v.x * factor, v.y * factor)
