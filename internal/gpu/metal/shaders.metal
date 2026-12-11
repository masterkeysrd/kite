#include <metal_stdlib>
using namespace metal;

constant uint KindQuad           = 0;
constant uint KindShadow         = 1;
constant uint KindGlyph          = 2;
constant uint KindImage          = 3;
constant uint KindCopy           = 4;
constant uint KindBlurH          = 5;
constant uint KindBackdropFilter = 6;
constant uint KindBlendComposite = 7;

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
    float4 clipRect;
    float4 clip2Bounds;
    float4 clip2Radii;
};

static_assert(sizeof(Instance) == 224, "Instance must match the Go batch layout");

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

float gaussianIntegral(float x, float sigma) {
    float z = clamp(x / sigma, -8.0, 8.0);
    return 0.5 + 0.5 * tanh(0.79788456 * z * (1.0 + 0.044715 * z * z));
}

float roundedExtent(float2 halfSize, float y, float radius) {
    float dy = max(abs(y) - (halfSize.y - radius), 0.0);
    return halfSize.x - radius + sqrt(max(radius * radius - dy * dy, 0.0));
}

float blurredShadow(float2 p, float2 halfSize, float4 radii, float sigma) {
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

    const float nodes[6] = {-0.9324695, -0.6612094, -0.2386192,
                             0.2386192,  0.6612094,  0.9324695};
    const float weights[6] = {0.1713245, 0.3607616, 0.4679139,
                              0.4679139, 0.3607616, 0.1713245};
    float midpoint = (lower + upper) * 0.5;
    float halfRange = (upper - lower) * 0.5;
    float weightedCoverage = 0.0;
    float totalWeight = 0.0;
    for (int j = 0; j < 6; ++j) {
        float y = midpoint + halfRange * nodes[j];
        float2 corners = y < 0.0 ? radii.xy : radii.wz;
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

float2 atlasUV(float2 uv, float4 region, texture2d<float> atlas) {
    float2 inset = 0.5f / float2(atlas.get_width(), atlas.get_height());
    return clamp(uv, region.xy + inset, region.xy + region.zw - inset);
}

float2 clampedScreenUV(float2 logical, float2 viewSize, texture2d<float> tex) {
    float2 texel = 1.0f / float2(tex.get_width(), tex.get_height());
    return clamp(logical / viewSize, 0.5f * texel, 1.0f - 0.5f * texel);
}

float4 sampleGaussian1D(texture2d<float> tex, sampler s, float2 uv, float2 dir, float sigmaPx) {
    float2 texel = 1.0f / float2(tex.get_width(), tex.get_height());
    float2 minUV = 0.5f * texel;
    float2 maxUV = 1.0f - minUV;
    if (sigmaPx <= 0.0f) {
        return tex.sample(s, clamp(uv, minUV, maxUV));
    }
    float support = ceil(3.0f * sigmaPx);
    int samples = int(min(support, 48.0f));
    float stepPx = max(1.0f, support / float(samples));
    float invTwoSigma2 = 1.0f / (2.0f * sigmaPx * sigmaPx);

    float4 sum = tex.sample(s, clamp(uv, minUV, maxUV));
    float weightSum = 1.0f;
    for (int k = 1; k <= samples; ++k) {
        float d = float(k) * stepPx;
        float w = exp(-d * d * invTwoSigma2);
        float2 offset = dir * d * texel;
        sum += tex.sample(s, clamp(uv + offset, minUV, maxUV)) * w;
        sum += tex.sample(s, clamp(uv - offset, minUV, maxUV)) * w;
        weightSum += 2.0f * w;
    }
    return sum / weightSum;
}

float4 applyColorMatrix(device const Instance& i, float4 premul) {
    float a = premul.a;
    float3 straight = a > 0.0f ? clamp(premul.rgb / a, 0.0f, 1.0f) : float3(0.0f);
    float4 c = float4(straight, a);
    float nr = dot(i.color, c) + i.shadow.x;
    float ng = dot(i.borderColor, c) + i.shadow.y;
    float nb = dot(i.borderWidths, c) + i.shadow.z;
    float na = clamp(dot(i.uv, c) + i.shadow.w, 0.0f, 1.0f);
    return float4(clamp(float3(nr, ng, nb), 0.0f, 1.0f) * na, na);
}

float hardLight(float cb, float cs) {
    if (cs <= 0.5f) {
        return 2.0f * cb * cs;
    }
    return 1.0f - 2.0f * (1.0f - cb) * (1.0f - cs);
}

float softLight(float cb, float cs) {
    if (cs <= 0.5f) {
        return cb - (1.0f - 2.0f * cs) * cb * (1.0f - cb);
    }
    float d = cb <= 0.25f ? ((16.0f * cb - 12.0f) * cb + 4.0f) * cb : sqrt(cb);
    return cb + (2.0f * cs - 1.0f) * (d - cb);
}

float blendChannel(float cb, float cs, uint mode) {
    switch (mode) {
    case 1u:  return cb * cs;
    case 2u:  return cb + cs - cb * cs;
    case 3u:  return hardLight(cs, cb);
    case 4u:  return min(cb, cs);
    case 5u:  return max(cb, cs);
    case 6u:  return cb <= 0.0f ? 0.0f : (cs >= 1.0f ? 1.0f : min(1.0f, cb / (1.0f - cs)));
    case 7u:  return cb >= 1.0f ? 1.0f : (cs <= 0.0f ? 0.0f : 1.0f - min(1.0f, (1.0f - cb) / cs));
    case 8u:  return hardLight(cb, cs);
    case 9u:  return softLight(cb, cs);
    case 10u: return abs(cb - cs);
    case 11u: return cb + cs - 2.0f * cb * cs;
    default:  return cs;
    }
}

float4 compositeBlend(float4 dst, float4 src, uint mode) {
    float as = src.a;
    if (as <= 0.0f) {
        return dst;
    }
    float ab = dst.a;
    if (ab <= 0.0f) {
        return src;
    }
    if (mode == 0u && as >= 1.0f) {
        return src;
    }
    float3 cs = clamp(src.rgb / as, 0.0f, 1.0f);
    float3 cb = clamp(dst.rgb / ab, 0.0f, 1.0f);
    float3 blended = float3(
        blendChannel(cb.r, cs.r, mode),
        blendChannel(cb.g, cs.g, mode),
        blendChannel(cb.b, cs.b, mode)
    );
    float3 outPremul = (1.0f - ab) * src.rgb + as * ab * blended + (1.0f - as) * dst.rgb;
    float ao = as + ab * (1.0f - as);
    return float4(clamp(outPremul, 0.0f, 1.0f), clamp(ao, 0.0f, 1.0f));
}

fragment float4 fragmentMain(Vertex v [[stage_in]],
                             constant Viewport& view [[buffer(0)]],
                             device const Instance* instances [[buffer(1)]],
                             texture2d<float> glyphs [[texture(0)]],
                             texture2d<float> images [[texture(1)]],
                             sampler linearClamp [[sampler(0)]]) {
    device const Instance& i = instances[v.instance];
    uint kind = i.kindAndPadding.x;

    if (kind == KindCopy) {
        return images.sample(linearClamp, clampedScreenUV(v.logical, view.size, images));
    }
    if (kind == KindBlurH) {
        float sigmaPx = as_type<float>(i.kindAndPadding.z) * view.scale;
        return sampleGaussian1D(images, linearClamp, v.logical / view.size, float2(1.0f, 0.0f), sigmaPx);
    }
    if (kind == KindBlendComposite) {
        float4 dst = glyphs.sample(linearClamp, clampedScreenUV(v.logical, view.size, glyphs));
        float4 src = images.sample(linearClamp, clampedScreenUV(v.logical, view.size, images));
        float transparency = clamp(as_type<float>(i.kindAndPadding.z), 0.0f, 1.0f);
        return compositeBlend(dst, src * (1.0f - transparency), i.kindAndPadding.y);
    }

    float pixel = 1.0f / view.scale;
    float clip = coverage(sdRoundedBox(v.logical, i.clipRect, float4(0.0f)), pixel);
    clip = min(clip, coverage(sdRoundedBox(v.logical, i.clipBounds, i.clipRadii), pixel));
    clip = min(clip, coverage(sdRoundedBox(v.logical, i.clip2Bounds, i.clip2Radii), pixel));
    if (clip == 0) {
        discard_fragment();
    }

    switch (kind) {
    case KindQuad: {
        return shadeQuad(i, v.logical, pixel) * clip;
    }

    case KindShadow: {
        float spread = i.shadow.w;
        float4 shifted(i.box.xy + i.shadow.xy - spread, i.box.zw + 2.0f * spread);
        float2 halfSize = shifted.zw * 0.5f;
        float2 p = v.logical - (shifted.xy + halfSize);
        float sigma = max(i.shadow.z * 0.5f, 0.001f);
        float shadow = i.shadow.z <= 0.01f
            ? coverage(sdRoundedBox(v.logical, shifted, i.radii + spread), pixel)
            : blurredShadow(p, halfSize, i.radii + spread, sigma);

        float casterDistance = sdRoundedBox(v.logical, i.box, i.radii) + 0.5f * pixel;
        float outsideCaster = smoothstep(-0.5f * pixel, 0.5f * pixel, casterDistance);
        float alpha = clamp(i.color.a * shadow * outsideCaster, 0.0f, 1.0f);
        return float4(i.color.rgb * alpha, alpha) * clip;
    }

    case KindGlyph: {
        float2 uv = atlasUV(v.uv, i.uv, glyphs);
        float c = clamp(glyphs.sample(linearClamp, uv).r, 0.0f, 1.0f);
        float luminance = dot(i.color.rgb, float3(0.2126f, 0.7152f, 0.0722f));
        float gamma = mix(1.05f, 1.35f, smoothstep(0.15f, 0.85f, luminance));
        float glyphAlpha = pow(c, 1.0f / gamma);
        return premultiply(i.color) * (clip * glyphAlpha);
    }

    case KindBackdropFilter: {
        float cov = coverage(sdRoundedBox(v.logical, i.box, i.radii), pixel) * clip;
        if (cov <= 0.0f) {
            discard_fragment();
        }
        float4 bg = glyphs.sample(linearClamp, clampedScreenUV(v.logical, view.size, glyphs));
        float sigmaPx = as_type<float>(i.kindAndPadding.z) * view.scale;
        float4 filtered = sigmaPx > 0.0f
            ? sampleGaussian1D(images, linearClamp, v.logical / view.size, float2(0.0f, 1.0f), sigmaPx)
            : bg;
        if (i.kindAndPadding.y != 0u) {
            filtered = applyColorMatrix(i, filtered);
        }
        return mix(bg, filtered, cov);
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
