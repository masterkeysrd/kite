#include <metal_stdlib>
using namespace metal;

constant uint KindQuad   = 0;
constant uint KindShadow = 1;
constant uint KindGlyph  = 2;
constant uint KindImage  = 3;

struct Instance {
    float4 bounds;
    float4 box;
    float4 color;
    float4 borderColor;
    float4 borderWidths;
    float4 radii;
    float4 clipBounds;
    float4 clipRadii;
    float4 uv;
    float4 shadow;
    uint4 kindAndPadding;
};

static_assert(sizeof(Instance) == 176, "Instance must match the Go batch layout");

struct Viewport {
    float2 size;
    float scale;
    float padding;
};

struct Vertex {
    float4 position [[position]];
    float2 logical;
    float2 uv;
    uint instance [[flat]];
};

vertex Vertex vertexMain(uint vertexID [[vertex_id]],
                         uint id [[instance_id]],
                         constant Viewport& view [[buffer(0)]],
                         device const Instance* instances [[buffer(1)]]) {
    device const Instance& i = instances[id];
    float2 corner(vertexID & 1u, vertexID >> 1u);
    float2 logical = i.bounds.xy + corner * i.bounds.zw;
    float2 ndc = logical / view.size * float2(2, -2) + float2(-1, 1);
    float2 uv = i.uv.xy + corner * i.uv.zw;
    return {float4(ndc, 0, 1), logical, uv, id};
}

float selectCornerRadius(float2 p, float4 radii) {
    float topLeft = radii.x;
    float topRight = radii.y;
    float bottomRight = radii.z;
    float bottomLeft = radii.w;

    if (p.y < 0) {
        if (p.x < 0) {
            return topLeft;
        }
        return topRight;
    } else {
        if (p.x < 0) {
            return bottomLeft;
        }
        return bottomRight;
    }
}

float sdRoundedBox(float2 point, float4 box, float4 radii) {
    float2 halfSize = box.zw * 0.5f;
    float maxRadius = min(halfSize.x, halfSize.y);
    if (maxRadius <= 0) {
        return 1e20f;
    }

    float2 p = point - (box.xy + halfSize);
    float radius = clamp(selectCornerRadius(p, radii), 0.0f, maxRadius);
    float2 q = abs(p) - halfSize + radius;
    return length(max(q, 0.0f)) + min(max(q.x, q.y), 0.0f) - radius;
}

float coverage(float distance, float pixel) {
    return 1.0f - smoothstep(-0.5f * pixel, 0.5f * pixel, distance);
}

float4 premultiply(float4 color) {
    return float4(color.rgb * color.a, color.a);
}

float4 shadeQuad(device const Instance& i, float2 p, float pixel) {
    float outerDistance = sdRoundedBox(p, i.box, i.radii);
    float outer = coverage(outerDistance, pixel);

    float top = i.borderWidths.x;
    float right = i.borderWidths.y;
    float bottom = i.borderWidths.z;
    float left = i.borderWidths.w;
    float2 innerOrigin = i.box.xy + float2(left, top);
    float2 innerSize = i.box.zw - float2(right + left, top + bottom);
    float4 innerBox(innerOrigin, innerSize);
    float4 innerRadii = i.radii - float4(max(top, left), max(top, right),
                                         max(bottom, right), max(bottom, left));

    float innerDistance = sdRoundedBox(p, innerBox, innerRadii);
    float inner = min(outer, coverage(innerDistance, pixel));
    float4 fill = premultiply(i.color) * inner;
    float4 border = premultiply(i.borderColor) * (outer - inner);
    return fill + border;
}

float shadowCoverage(device const Instance& i, float2 p) {
    float spread = i.shadow.w;
    float2 origin = i.box.xy + i.shadow.xy - spread;
    float2 size = i.box.zw + 2.0f * spread;
    float4 box(origin, size);
    float distance = sdRoundedBox(p, box, i.radii + spread);

    float sigma = max(i.shadow.z * 0.5f, 0.5f);
    float z = clamp(distance / sigma, -8.0f, 8.0f);
    float cubicTerm = 0.044715f * z * z * z;
    float curve = tanh(0.79788456f * (z + cubicTerm));
    return 0.5f * (1.0f - curve);
}

float2 atlasUV(float2 uv, float4 region, texture2d<float> atlas) {
    float2 inset = 0.5f / float2(atlas.get_width(), atlas.get_height());
    return clamp(uv, region.xy + inset, region.xy + region.zw - inset);
}

fragment float4 fragmentMain(Vertex v [[stage_in]],
                             constant Viewport& view [[buffer(0)]],
                             device const Instance* instances [[buffer(1)]],
                             texture2d<float> glyphs [[texture(0)]],
                             texture2d<float> images [[texture(1)]],
                             sampler linearClamp [[sampler(0)]]) {
    device const Instance& i = instances[v.instance];
    float pixel = 1.0f / view.scale;
    float clipDistance = sdRoundedBox(v.logical, i.clipBounds, i.clipRadii);
    float clip = coverage(clipDistance, pixel);
    if (clip == 0) {
        discard_fragment();
    }

    switch (i.kindAndPadding.x) {
    case KindQuad: {
        return shadeQuad(i, v.logical, pixel) * clip;
    }

    case KindShadow: {
        float shadow = shadowCoverage(i, v.logical);
        float casterDistance = sdRoundedBox(v.logical, i.box, i.radii) + 1.5f * pixel;
        float outsideCaster = smoothstep(-0.5f * pixel, 0.5f * pixel, casterDistance);
        return premultiply(i.color) * (clip * shadow * outsideCaster);
    }

    case KindGlyph: {
        float2 uv = atlasUV(v.uv, i.uv, glyphs);
        float glyphAlpha = glyphs.sample(linearClamp, uv).r;
        float luminance = dot(i.color.rgb, float3(0.2126f, 0.7152f, 0.0722f));
        float gamma = mix(1.35f, 1.0f, clamp(luminance, 0.0f, 1.0f));
        glyphAlpha = pow(clamp(glyphAlpha, 0.0f, 1.0f), 1.0f / gamma);
        return premultiply(i.color) * (clip * glyphAlpha);
    }

    case KindImage:
    default: {
        float distance = sdRoundedBox(v.logical, i.box, i.radii);
        float mask = coverage(distance, pixel);
        float2 uv = atlasUV(v.uv, i.uv, images);
        float4 sampled = images.sample(linearClamp, uv);
        return premultiply(i.color * sampled) * (mask * clip);
    }
    }
}
