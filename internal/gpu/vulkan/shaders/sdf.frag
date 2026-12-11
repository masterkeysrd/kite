#version 450

// Fragment stage for the Kite 2D scene renderer: a port of the Metal SDF pipeline in
// internal/gpu/metal/shaders.metal. Every instance is resolved with signed-distance math
// so rounded corners, borders, blurred shadows, backdrop filters, and blend modes stay unified.

layout(set = 0, binding = 0) uniform Viewport {
    vec2 size;
    float scale;
    float padding;
};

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

// Combined image samplers with an immutable linear/clamp sampler in the descriptor set
// layout. The driver always binds both: an atlas page or scratch texture, and a 1x1
// white placeholder otherwise, so a batch never samples an unbound image.
layout(set = 0, binding = 2) uniform sampler2D glyphs;
layout(set = 0, binding = 3) uniform sampler2D images;

layout(location = 0) in vec2 logical;
layout(location = 1) in vec2 texCoord;
layout(location = 2) flat in int instanceIndex;

layout(location = 0) out vec4 outputColor;

const uint KindQuad = 0u;
const uint KindShadow = 1u;
const uint KindGlyph = 2u;
const uint KindImage = 3u;
const uint KindCopy = 4u;
const uint KindBlurH = 5u;
const uint KindBackdropFilter = 6u;
const uint KindBlendComposite = 7u;

float selectCornerRadius(vec2 p, vec4 radii) {
    float topLeft = radii.x;
    float topRight = radii.y;
    float bottomRight = radii.z;
    float bottomLeft = radii.w;

    if (p.y < 0.0) {
        if (p.x < 0.0) {
            return topLeft;
        }
        return topRight;
    }
    if (p.x < 0.0) {
        return bottomLeft;
    }
    return bottomRight;
}

float sdRoundedBox(vec2 point, vec4 box, vec4 radii) {
    vec2 halfSize = box.zw * 0.5;
    float maxRadius = min(halfSize.x, halfSize.y);
    if (maxRadius <= 0.0) {
        return 1e20;
    }

    vec2 p = point - (box.xy + halfSize);
    float radius = clamp(selectCornerRadius(p, radii), 0.0, maxRadius);
    vec2 q = abs(p) - halfSize + radius;
    return length(max(q, vec2(0.0))) + min(max(q.x, q.y), 0.0) - radius;
}

float coverage(float distance, float pixel) {
    return 1.0 - smoothstep(-0.5 * pixel, 0.5 * pixel, distance);
}

vec4 premultiply(vec4 color) {
    return vec4(color.rgb * color.a, color.a);
}

vec4 shadeQuad(Instance i, vec2 p, float pixel) {
    float outerDistance = sdRoundedBox(p, i.box, i.radii);
    float outer = coverage(outerDistance, pixel);

    float top = i.borderWidths.x;
    float right = i.borderWidths.y;
    float bottom = i.borderWidths.z;
    float left = i.borderWidths.w;
    vec2 innerOrigin = i.box.xy + vec2(left, top);
    vec2 innerSize = i.box.zw - vec2(right + left, top + bottom);
    vec4 innerBox = vec4(innerOrigin, innerSize);
    vec4 innerRadii = i.radii - vec4(max(top, left), max(top, right),
                                     max(bottom, right), max(bottom, left));

    float innerDistance = sdRoundedBox(p, innerBox, innerRadii);
    float inner = min(outer, coverage(innerDistance, pixel));
    vec4 fill = premultiply(i.color) * inner;
    vec4 border = premultiply(i.borderColor) * (outer - inner);
    return fill + border;
}

// The error function, from the Abramowitz-Stegun rational approximation: GLSL has tanh but
// the approximation keeps this identical to the Metal path on drivers without tanh.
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
    radii = clamp(radii, vec4(0.0), vec4(maxRadius));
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
        vec2 corners = y < 0.0 ? radii.xy : radii.zw;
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

// Clamp to the inner half-texel of the region so linear sampling never bleeds in the
// neighbouring atlas entry's gutter.
vec2 atlasUV(vec2 uv, vec4 region, ivec2 pageSize) {
    vec2 inset = 0.5 / vec2(pageSize);
    return clamp(uv, region.xy + inset, region.xy + region.zw - inset);
}

vec2 clampedScreenUV(vec2 pt, vec2 viewSize, ivec2 texSize) {
    vec2 texel = 1.0 / vec2(texSize);
    return clamp(pt / viewSize, 0.5 * texel, 1.0 - 0.5 * texel);
}

vec4 sampleGaussian1D(sampler2D tex, vec2 uv, vec2 dir, float sigmaPx) {
    vec2 texel = 1.0 / vec2(textureSize(tex, 0));
    vec2 minUV = 0.5 * texel;
    vec2 maxUV = 1.0 - minUV;
    if (sigmaPx <= 0.0) {
        return texture(tex, clamp(uv, minUV, maxUV));
    }
    float support = ceil(3.0 * sigmaPx);
    int samples = int(min(support, 48.0));
    float stepPx = max(1.0, support / float(samples));
    float invTwoSigma2 = 1.0 / (2.0 * sigmaPx * sigmaPx);

    vec4 sum = texture(tex, clamp(uv, minUV, maxUV));
    float weightSum = 1.0;
    for (int k = 1; k <= samples; ++k) {
        float d = float(k) * stepPx;
        float w = exp(-d * d * invTwoSigma2);
        vec2 offset = dir * d * texel;
        sum += texture(tex, clamp(uv + offset, minUV, maxUV)) * w;
        sum += texture(tex, clamp(uv - offset, minUV, maxUV)) * w;
        weightSum += 2.0 * w;
    }
    return sum / weightSum;
}

vec4 applyColorMatrix(Instance i, vec4 premul) {
    float a = premul.a;
    vec3 straight = a > 0.0 ? clamp(premul.rgb / a, 0.0, 1.0) : vec3(0.0);
    vec4 c = vec4(straight, a);
    float nr = dot(i.color, c) + i.shadow.x;
    float ng = dot(i.borderColor, c) + i.shadow.y;
    float nb = dot(i.borderWidths, c) + i.shadow.z;
    float na = clamp(dot(i.uv, c) + i.shadow.w, 0.0, 1.0);
    return vec4(clamp(vec3(nr, ng, nb), 0.0, 1.0) * na, na);
}

float hardLight(float cb, float cs) {
    if (cs <= 0.5) {
        return 2.0 * cb * cs;
    }
    return 1.0 - 2.0 * (1.0 - cb) * (1.0 - cs);
}

float softLight(float cb, float cs) {
    if (cs <= 0.5) {
        return cb - (1.0 - 2.0 * cs) * cb * (1.0 - cb);
    }
    float d = cb <= 0.25 ? ((16.0 * cb - 12.0) * cb + 4.0) * cb : sqrt(cb);
    return cb + (2.0 * cs - 1.0) * (d - cb);
}

float blendChannel(float cb, float cs, uint mode) {
    switch (mode) {
    case 1u:  return cb * cs;
    case 2u:  return cb + cs - cb * cs;
    case 3u:  return hardLight(cs, cb);
    case 4u:  return min(cb, cs);
    case 5u:  return max(cb, cs);
    case 6u:  return cb <= 0.0 ? 0.0 : (cs >= 1.0 ? 1.0 : min(1.0, cb / (1.0 - cs)));
    case 7u:  return cb >= 1.0 ? 1.0 : (cs <= 0.0 ? 0.0 : 1.0 - min(1.0, (1.0 - cb) / cs));
    case 8u:  return hardLight(cb, cs);
    case 9u:  return softLight(cb, cs);
    case 10u: return abs(cb - cs);
    case 11u: return cb + cs - 2.0 * cb * cs;
    default:  return cs;
    }
}

vec4 compositeBlend(vec4 dst, vec4 src, uint mode) {
    float as = src.a;
    if (as <= 0.0) {
        return dst;
    }
    float ab = dst.a;
    if (ab <= 0.0) {
        return src;
    }
    if (mode == 0u && as >= 1.0) {
        return src;
    }
    vec3 cs = clamp(src.rgb / as, 0.0, 1.0);
    vec3 cb = clamp(dst.rgb / ab, 0.0, 1.0);
    vec3 blended = vec3(
        blendChannel(cb.r, cs.r, mode),
        blendChannel(cb.g, cs.g, mode),
        blendChannel(cb.b, cs.b, mode)
    );
    vec3 outPremul = (1.0 - ab) * src.rgb + as * ab * blended + (1.0 - as) * dst.rgb;
    float ao = as + ab * (1.0 - as);
    return vec4(clamp(outPremul, 0.0, 1.0), clamp(ao, 0.0, 1.0));
}

void main() {
    Instance i = instances[instanceIndex];
    uint kind = i.kindAndPadding.x;

    if (kind == KindCopy) {
        outputColor = texture(images, clampedScreenUV(logical, size, textureSize(images, 0)));
        return;
    }
    if (kind == KindBlurH) {
        float sigmaPx = uintBitsToFloat(i.kindAndPadding.z) * scale;
        outputColor = sampleGaussian1D(images, logical / size, vec2(1.0, 0.0), sigmaPx);
        return;
    }
    if (kind == KindBlendComposite) {
        vec4 dst = texture(glyphs, clampedScreenUV(logical, size, textureSize(glyphs, 0)));
        vec4 src = texture(images, clampedScreenUV(logical, size, textureSize(images, 0)));
        float transparency = clamp(uintBitsToFloat(i.kindAndPadding.z), 0.0, 1.0);
        outputColor = compositeBlend(dst, src * (1.0 - transparency), i.kindAndPadding.y);
        return;
    }

    float pixel = 1.0 / scale;
    float clip = coverage(sdRoundedBox(logical, i.clipRect, vec4(0.0)), pixel);
    clip = min(clip, coverage(sdRoundedBox(logical, i.clipBounds, i.clipRadii), pixel));
    clip = min(clip, coverage(sdRoundedBox(logical, i.clip2Bounds, i.clip2Radii), pixel));
    if (clip == 0.0) {
        discard;
    }

    switch (kind) {
    case KindQuad:
        outputColor = shadeQuad(i, logical, pixel) * clip;
        return;

    case KindShadow: {
        float spread = i.shadow.w;
        vec4 shifted = vec4(i.box.xy + i.shadow.xy - spread, i.box.zw + 2.0 * spread);
        vec2 halfSize = shifted.zw * 0.5;
        vec2 p = logical - (shifted.xy + halfSize);
        float sigma = max(i.shadow.z * 0.5, 0.001);
        float shadow = i.shadow.z <= 0.01
            ? coverage(sdRoundedBox(logical, shifted, i.radii + spread), pixel)
            : blurredShadow(p, halfSize, i.radii + spread, sigma);

        float casterDistance = sdRoundedBox(logical, i.box, i.radii) + 0.5 * pixel;
        float outsideCaster = smoothstep(-0.5 * pixel, 0.5 * pixel, casterDistance);
        float alpha = clamp(i.color.a * shadow * outsideCaster, 0.0, 1.0);
        outputColor = vec4(i.color.rgb * alpha, alpha) * clip;
        return;
    }

    case KindGlyph: {
        vec2 uv = atlasUV(texCoord, i.uv, textureSize(glyphs, 0));
        float c = clamp(texture(glyphs, uv).r, 0.0, 1.0);
        float luminance = dot(i.color.rgb, vec3(0.2126, 0.7152, 0.0722));
        float gamma = mix(1.05, 1.35, smoothstep(0.15, 0.85, luminance));
        float glyphAlpha = pow(c, 1.0 / gamma);
        outputColor = premultiply(i.color) * (clip * glyphAlpha);
        return;
    }

    case KindBackdropFilter: {
        float cov = coverage(sdRoundedBox(logical, i.box, i.radii), pixel) * clip;
        if (cov <= 0.0) {
            discard;
        }
        vec4 bg = texture(glyphs, clampedScreenUV(logical, size, textureSize(glyphs, 0)));
        float sigmaPx = uintBitsToFloat(i.kindAndPadding.z) * scale;
        vec4 filtered = sigmaPx > 0.0
            ? sampleGaussian1D(images, logical / size, vec2(0.0, 1.0), sigmaPx)
            : bg;
        if (i.kindAndPadding.y != 0u) {
            filtered = applyColorMatrix(i, filtered);
        }
        outputColor = mix(bg, filtered, cov);
        return;
    }

    case KindImage:
    default: {
        float distance = sdRoundedBox(logical, i.box, i.radii);
        float mask = coverage(distance, pixel);
        vec2 uv = atlasUV(texCoord, i.uv, textureSize(images, 0));
        vec4 sampled = texture(images, uv);
        outputColor = premultiply(i.color * sampled) * (mask * clip);
        return;
    }
    }
}
