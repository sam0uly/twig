/* WGSL /* nested */ shader */
struct Uniforms {
    mvp: mat4x4f,
};

@group(0) @binding(0) var<uniform> uniforms: Uniforms;

@vertex
fn vs_main(@location(0) pos: vec3f) -> @builtin(position) vec4f {
    let w: f32 = 1.0f;
    return uniforms.mvp * vec4f(pos, w);
}
