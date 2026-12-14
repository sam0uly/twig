#version 450 core
layout(location = 0) in vec3 inPos;
uniform mat4 uModelView;

// Vertex shader entry point
void main() {
    float scale = 1.5f;
    bool active = true;
    gl_Position = uModelView * vec4(inPos * scale, 1.0);
}
