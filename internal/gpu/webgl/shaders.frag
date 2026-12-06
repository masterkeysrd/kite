#version 300 es
precision highp float;
precision highp int;

uniform highp sampler2D uInstances;
uniform sampler2D uGlyphs;
uniform sampler2D uImages;
uniform float uScale;
flat in int vInstance;
in vec2 vLogical;
in vec2 vUV;
out vec4 outColor;

const int KindQuad = 0;
const int KindShadow = 1;
const int KindGlyph = 2;
const int KindImage = 3;

const int ColumnBox = 1;
const int ColumnColor = 2;
const int ColumnBorderColor = 3;
const int ColumnBorderWidths = 4;
const int ColumnRadii = 5;
const int ColumnClipBounds = 6;
const int ColumnClipRadii = 7;
const int ColumnUV = 8;
const int ColumnShadow = 9;
const int ColumnKind = 10;

vec4 field(int col) {
    return texelFetch(uInstances, ivec2(col, vInstance), 0);
}

float roundedDistance(vec4 box, vec4 radii) {
    vec2 halfSize = 0.5 * box.zw;
    float maxRadius = min(halfSize.x, halfSize.y);
    if (maxRadius <= 0.0) {
        return 1e20;
    }
    vec2 p = vLogical - (box.xy + halfSize);
    float top = p.x < 0.0 ? radii.x : radii.y;
    float bottom = p.x < 0.0 ? radii.w : radii.z;
    float radius = clamp(p.y < 0.0 ? top : bottom, 0.0, maxRadius);
    vec2 q = abs(p) - halfSize + radius;
    return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - radius;
}

float coverage(float distance) {
    return 1.0 - smoothstep(-0.5 / uScale, 0.5 / uScale, distance);
}

float gaussianIntegral(float x, float sigma) {
    float z = clamp(x / sigma, -8.0, 8.0);
    return 0.5 + 0.5 * tanh(0.79788456 * z * (1.0 + 0.044715 * z * z));
}

float roundedExtent(vec2 halfSize, float y, float radius) {
    float dy = max(abs(y) - (halfSize.y - radius), 0.0);
    return halfSize.x - radius + sqrt(max(radius * radius - dy * dy, 0.0));
}

float blurredShadow(vec2 p, vec2 halfSize, vec4 radii, float sigma) {
    float maxRadius = min(halfSize.x, halfSize.y);
    if (maxRadius <= 0.0) {
        return 0.0;
    }
    radii = clamp(radii, 0.0, maxRadius);
    float lower = max(-halfSize.y, p.y - 3.5 * sigma);
    float upper = min(halfSize.y, p.y + 3.5 * sigma);
    if (lower >= upper) {
        return 0.0;
    }

    float integralY = gaussianIntegral(halfSize.y - p.y, sigma)
                    - gaussianIntegral(-halfSize.y - p.y, sigma);
    if (lower >= -halfSize.y + max(radii.x, radii.y) &&
        upper <= halfSize.y - max(radii.z, radii.w)) {
        float integralX = gaussianIntegral(halfSize.x - p.x, sigma)
                        - gaussianIntegral(-halfSize.x - p.x, sigma);
        return integralX * integralY;
    }

    const float nodes[6] = float[6](-0.9324695, -0.6612094, -0.2386192,
                                     0.2386192,  0.6612094,  0.9324695);
    const float weights[6] = float[6](0.1713245, 0.3607616, 0.4679139,
                                      0.4679139, 0.3607616, 0.1713245);
    float midpoint = (lower + upper) * 0.5;
    float halfRange = (upper - lower) * 0.5;
    float weightedCoverage = 0.0;
    float totalWeight = 0.0;
    for (int j = 0; j < 6; ++j) {
        float y = midpoint + halfRange * nodes[j];
        vec2 corners = y < 0.0 ? radii.xy : radii.wz;
        float left = -roundedExtent(halfSize, y, corners.x);
        float right = roundedExtent(halfSize, y, corners.y);
        float integralX = gaussianIntegral(right - p.x, sigma)
                        - gaussianIntegral(left - p.x, sigma);
        float z = (y - p.y) / sigma;
        float weight = weights[j] * exp(-0.5 * z * z);
        weightedCoverage += weight * integralX;
        totalWeight += weight;
    }
    return integralY * weightedCoverage / totalWeight;
}

vec4 premultiply(vec4 color) {
    return vec4(color.rgb * color.a, color.a);
}

vec4 atlasSample(sampler2D atlas) {
    vec4 region = field(ColumnUV);
    vec2 inset = 0.5 / vec2(textureSize(atlas, 0));
    return texture(atlas, clamp(vUV, region.xy + inset, region.xy + region.zw - inset));
}

vec4 fragmentMain() {
    float clip = coverage(roundedDistance(field(ColumnClipBounds), field(ColumnClipRadii)));
    if (clip == 0.0) {
        discard;
    }
    vec4 box = field(ColumnBox);
    vec4 color = field(ColumnColor);
    vec4 radii = field(ColumnRadii);
    float distance = roundedDistance(box, radii);
    switch (int(field(ColumnKind).x)) {

    case KindQuad: {
        vec4 widths = field(ColumnBorderWidths);
        vec2 inset = widths.wx;
        vec4 innerBox = vec4(box.xy + inset, box.zw - inset - widths.yz);
        vec4 innerRadii = radii - max(widths.xxzz, widths.wyyw);
        float outer = coverage(distance);
        float inner = min(outer, coverage(roundedDistance(innerBox, innerRadii)));
        return (premultiply(color) * inner + premultiply(field(ColumnBorderColor)) * (outer - inner)) * clip;
    }

    case KindShadow: {
        vec4 shadow = field(ColumnShadow);
        float spread = shadow.w;
        vec4 shifted = vec4(box.xy + shadow.xy - spread, box.zw + 2.0 * spread);
        vec2 halfSize = shifted.zw * 0.5;
        vec2 p = vLogical - (shifted.xy + halfSize);
        float sigma = max(shadow.z * 0.5, 0.001);
        float mask = shadow.z <= 0.01
            ? coverage(roundedDistance(shifted, radii + spread))
            : blurredShadow(p, halfSize, radii + spread, sigma);

        float pixel = 1.0 / uScale;
        float outsideCaster = smoothstep(-0.5 * pixel, 0.5 * pixel, distance + 0.5 * pixel);
        float alpha = clamp(color.a * mask * outsideCaster, 0.0, 1.0);
        return vec4(color.rgb * alpha, alpha) * clip;
    }

    case KindGlyph: {
        float c = clamp(atlasSample(uGlyphs).r, 0.0, 1.0);
        float luminance = dot(color.rgb, vec3(0.2126, 0.7152, 0.0722));
        float gamma = mix(1.05, 1.35, smoothstep(0.15, 0.85, luminance));
        float alpha = pow(c, 1.0 / gamma);
        return premultiply(color) * (clip * alpha);
    }

    case KindImage:
    default:
        return premultiply(color * atlasSample(uImages)) * (coverage(distance) * clip);
    }
}

void main() {
    outColor = fragmentMain();
}
