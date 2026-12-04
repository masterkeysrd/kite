#version 300 es
precision highp float;
precision highp int;

uniform highp sampler2D uInstances;
uniform vec2 uViewport;
uniform vec2 uBackingSize;
uniform float uScale;
uniform int uBaseInstance;
flat out int vInstance;
out vec2 vLogical;
out vec2 vUV;

const int ColumnBounds = 0;
const int ColumnUV = 8;
const int ColumnKind = 10;

void vertexMain() {
    vInstance = uBaseInstance + gl_InstanceID;
    vec4 bounds = texelFetch(uInstances, ivec2(ColumnBounds, vInstance), 0);
    vec4 region = texelFetch(uInstances, ivec2(ColumnUV, vInstance), 0);
    vec2 glyphSize = texelFetch(uInstances, ivec2(ColumnKind, vInstance), 0).yz;
    vec2 corner = vec2(gl_VertexID & 1, gl_VertexID >> 1);
    vLogical = bounds.xy + corner * bounds.zw;
    vUV = region.xy + corner * region.zw;
    vec2 position = vLogical / uViewport;
    if (glyphSize.x > 0.0 && glyphSize.y > 0.0) {
        position = (round(bounds.xy * uScale) + corner * glyphSize) / uBackingSize;
        vLogical = position * uViewport;
    }
    vec2 ndc = position * vec2(2, -2) + vec2(-1, 1);
    gl_Position = vec4(ndc, 0, 1);
}

void main() {
    vertexMain();
}
