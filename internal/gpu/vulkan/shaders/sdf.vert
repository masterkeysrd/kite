#version 450

// Vertex stage for the Kite 2D scene renderer. Instances live in a storage buffer and each
// instance draws one triangle strip, so the four vertices only differ by corner selection.

layout(set = 0, binding = 0) uniform Viewport {
    vec2 size;
    float scale;
    float padding;
};

// Every member is 16 bytes, so std430 needs no padding and matches the Go instance struct
// byte for byte.
struct Instance {
    vec4 bounds;
    vec4 box;
    vec4 color;
    vec4 borderColor;
    vec4 borderWidths;
    vec4 radii;
    vec4 clipBounds;
    vec4 clipRadii;
    vec4 uv;
    vec4 shadow;
    uvec4 kindAndPadding;
    vec4 clipRect;
    vec4 clip2Bounds;
    vec4 clip2Radii;
};

layout(set = 0, binding = 1, std430) buffer Instances {
    Instance instances[];
};

layout(location = 0) out vec2 logical;
layout(location = 1) out vec2 texCoord;
layout(location = 2) flat out int instanceIndex;

void main() {
    Instance i = instances[gl_InstanceIndex];
    vec2 corner = vec2(float(gl_VertexIndex & 1u), float(gl_VertexIndex >> 1));

    logical = i.bounds.xy + corner * i.bounds.zw;
    texCoord = i.uv.xy + corner * i.uv.zw;
    instanceIndex = gl_InstanceIndex;

    // Logical space has its origin at the top-left. Vulkan's framebuffer y grows downward
    // and its viewport maps NDC y = -1 to the first row, so the top edge of the layout maps
    // to -1. Unlike Metal, no y flip is needed here.
    vec2 ndc = logical / size * vec2(2.0) - vec2(1.0);
    gl_Position = vec4(ndc, 0.0, 1.0);
}
