static const uint KindQuad           = 0u;
static const uint KindShadow         = 1u;
static const uint KindGlyph          = 2u;
static const uint KindImage          = 3u;
static const uint KindCopy           = 4u;
static const uint KindBlurH          = 5u;
static const uint KindBackdropFilter = 6u;
static const uint KindBlendComposite = 7u;

static const float shadowNodes[6] = {
    -0.9324695, -0.6612094, -0.2386192,
     0.2386192,  0.6612094,  0.9324695
};

static const float shadowWeights[6] = {
    0.1713245, 0.3607616, 0.4679139,
    0.4679139, 0.3607616, 0.1713245
};

cbuffer Viewport : register(b0) {
    float2 size;
    float scale;
    float padding;
};

cbuffer Batch : register(b1) {
    uint firstInstance;
    uint3 batchPadding;
};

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

StructuredBuffer<Instance> instances : register(t0);
Texture2D<float4> glyphs : register(t1);
Texture2D<float4> images : register(t2);
SamplerState linearSampler : register(s0);

struct VSOut {
    float4 position : SV_Position;
    float2 logical : TEXCOORD0;
    float2 texCoord : TEXCOORD1;
    nointerpolation uint instanceIndex : INSTANCE;
};

VSOut VSMain(uint vertexID : SV_VertexID, uint instanceID : SV_InstanceID) {
    uint idx = instanceID + firstInstance;
    Instance i = instances[idx];
    float2 corner = float2(float(vertexID & 1u), float(vertexID >> 1u));

    VSOut output;
    output.logical = i.bounds.xy + corner * i.bounds.zw;
    output.texCoord = i.uv.xy + corner * i.uv.zw;
    output.instanceIndex = idx;

    float2 ndc = output.logical / size * float2(2.0, -2.0) + float2(-1.0, 1.0);
    output.position = float4(ndc, 0.0, 1.0);
    return output;
}

float selectCornerRadius(float2 p, float4 radii) {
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

float sdRoundedBox(float2 pt, float4 box, float4 radii) {
    float2 halfSize = box.zw * 0.5;
    float maxRadius = min(halfSize.x, halfSize.y);
    if (maxRadius <= 0.0) {
        return 1e20;
    }

    float2 p = pt - (box.xy + halfSize);
    float radius = clamp(selectCornerRadius(p, radii), 0.0, maxRadius);
    float2 q = abs(p) - halfSize + radius;
    return length(max(q, float2(0.0, 0.0))) + min(max(q.x, q.y), 0.0) - radius;
}

float coverage(float dist, float pixel) {
    return 1.0 - smoothstep(-0.5 * pixel, 0.5 * pixel, dist);
}

float4 premultiply(float4 col) {
    return float4(col.rgb * col.a, col.a);
}

float4 shadeQuad(Instance i, float2 p, float pixel) {
    float outerDistance = sdRoundedBox(p, i.box, i.radii);
    float outer = coverage(outerDistance, pixel);

    float top = i.borderWidths.x;
    float right = i.borderWidths.y;
    float bottom = i.borderWidths.z;
    float left = i.borderWidths.w;
    float2 innerOrigin = i.box.xy + float2(left, top);
    float2 innerSize = i.box.zw - float2(right + left, top + bottom);
    float4 innerBox = float4(innerOrigin, innerSize);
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
    radii = clamp(radii, float4(0.0, 0.0, 0.0, 0.0), float4(maxRadius, maxRadius, maxRadius, maxRadius));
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

    float midpoint = (lower + upper) * 0.5;
    float halfRange = (upper - lower) * 0.5;
    float weightedCoverage = 0.0;
    float totalWeight = 0.0;
    [unroll]
    for (int j = 0; j < 6; ++j) {
        float y = midpoint + halfRange * shadowNodes[j];
        float2 corners = y < 0.0 ? radii.xy : radii.wz;
        float left = -roundedExtent(halfSize, y, corners.x);
        float right = roundedExtent(halfSize, y, corners.y);
        float integralX = gaussianIntegral(right - p.x, sigma)
                        - gaussianIntegral(left - p.x, sigma);
        float z = (y - p.y) / sigma;
        float weight = shadowWeights[j] * exp(-0.5 * z * z);
        weightedCoverage += weight * integralX;
        totalWeight += weight;
    }
    return integralY * weightedCoverage / totalWeight;
}

float2 atlasUV(float2 uv, float4 region, uint2 pageSize) {
    float2 inset = 0.5 / float2(float(pageSize.x), float(pageSize.y));
    return clamp(uv, region.xy + inset, region.xy + region.zw - inset);
}

float2 clampedScreenUV(float2 pt, float2 viewSize, uint w, uint h) {
    float2 texel = 1.0 / float2(float(w), float(h));
    return clamp(pt / viewSize, 0.5 * texel, 1.0 - 0.5 * texel);
}

float4 sampleGaussian1D(Texture2D<float4> tex, float2 uv, float2 dir, float sigmaPx) {
    uint w, h;
    tex.GetDimensions(w, h);
    float2 texel = 1.0 / float2(float(w), float(h));
    float2 minUV = 0.5 * texel;
    float2 maxUV = 1.0 - minUV;
    if (sigmaPx <= 0.0) {
        return tex.SampleLevel(linearSampler, clamp(uv, minUV, maxUV), 0.0);
    }
    float support = ceil(3.0 * sigmaPx);
    int samples = int(min(support, 48.0));
    float stepPx = max(1.0, support / float(samples));
    float invTwoSigma2 = 1.0 / (2.0 * sigmaPx * sigmaPx);

    float4 sum = tex.SampleLevel(linearSampler, clamp(uv, minUV, maxUV), 0.0);
    float weightSum = 1.0;
    [loop]
    for (int k = 1; k <= samples; ++k) {
        float d = float(k) * stepPx;
        float weight = exp(-d * d * invTwoSigma2);
        float2 offset = dir * d * texel;
        sum += tex.SampleLevel(linearSampler, clamp(uv + offset, minUV, maxUV), 0.0) * weight;
        sum += tex.SampleLevel(linearSampler, clamp(uv - offset, minUV, maxUV), 0.0) * weight;
        weightSum += 2.0 * weight;
    }
    return sum / weightSum;
}

float4 applyColorMatrix(Instance i, float4 premul) {
    float a = premul.a;
    float3 straight = a > 0.0 ? saturate(premul.rgb / a) : float3(0.0, 0.0, 0.0);
    float4 c = float4(straight, a);
    float nr = dot(i.color, c) + i.shadow.x;
    float ng = dot(i.borderColor, c) + i.shadow.y;
    float nb = dot(i.borderWidths, c) + i.shadow.z;
    float na = saturate(dot(i.uv, c) + i.shadow.w);
    return float4(saturate(float3(nr, ng, nb)) * na, na);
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

float4 compositeBlend(float4 dst, float4 src, uint mode) {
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
    float3 cs = saturate(src.rgb / as);
    float3 cb = saturate(dst.rgb / ab);
    float3 blended = float3(
        blendChannel(cb.r, cs.r, mode),
        blendChannel(cb.g, cs.g, mode),
        blendChannel(cb.b, cs.b, mode)
    );
    float3 outPremul = (1.0 - ab) * src.rgb + as * ab * blended + (1.0 - as) * dst.rgb;
    float ao = as + ab * (1.0 - as);
    return float4(saturate(outPremul), saturate(ao));
}

float4 PSMain(VSOut input) : SV_Target {
    Instance i = instances[input.instanceIndex];
    uint kind = i.kindAndPadding.x;

    if (kind == KindCopy) {
        uint w, h;
        images.GetDimensions(w, h);
        float2 uv = clampedScreenUV(input.logical, size, w, h);
        return images.SampleLevel(linearSampler, uv, 0.0);
    }
    if (kind == KindBlurH) {
        float sigmaPx = asfloat(i.kindAndPadding.z) * scale;
        return sampleGaussian1D(images, input.logical / size, float2(1.0, 0.0), sigmaPx);
    }
    if (kind == KindBlendComposite) {
        uint bw, bh, fw, fh;
        glyphs.GetDimensions(bw, bh);
        images.GetDimensions(fw, fh);
        float4 dst = glyphs.SampleLevel(linearSampler, clampedScreenUV(input.logical, size, bw, bh), 0.0);
        float4 src = images.SampleLevel(linearSampler, clampedScreenUV(input.logical, size, fw, fh), 0.0);
        float transparency = saturate(asfloat(i.kindAndPadding.z));
        return compositeBlend(dst, src * (1.0 - transparency), i.kindAndPadding.y);
    }

    float pixel = 1.0 / scale;
    float clipAlpha = coverage(sdRoundedBox(input.logical, i.clipRect, float4(0.0, 0.0, 0.0, 0.0)), pixel);
    clipAlpha = min(clipAlpha, coverage(sdRoundedBox(input.logical, i.clipBounds, i.clipRadii), pixel));
    clipAlpha = min(clipAlpha, coverage(sdRoundedBox(input.logical, i.clip2Bounds, i.clip2Radii), pixel));
    if (clipAlpha == 0.0) {
        discard;
    }

    switch (kind) {
    case KindQuad:
        return shadeQuad(i, input.logical, pixel) * clipAlpha;

    case KindShadow: {
        float spread = i.shadow.w;
        float4 shifted = float4(i.box.xy + i.shadow.xy - spread, i.box.zw + 2.0 * spread);
        float2 halfSize = shifted.zw * 0.5;
        float2 p = input.logical - (shifted.xy + halfSize);
        float sigma = max(i.shadow.z * 0.5, 0.001);
        float shadow = i.shadow.z <= 0.01
            ? coverage(sdRoundedBox(input.logical, shifted, i.radii + spread), pixel)
            : blurredShadow(p, halfSize, i.radii + spread, sigma);

        float casterDistance = sdRoundedBox(input.logical, i.box, i.radii) + 0.5 * pixel;
        float outsideCaster = smoothstep(-0.5 * pixel, 0.5 * pixel, casterDistance);
        float alpha = saturate(i.color.a * shadow * outsideCaster);
        return float4(i.color.rgb * alpha, alpha) * clipAlpha;
    }

    case KindGlyph: {
        uint w, h;
        glyphs.GetDimensions(w, h);
        float2 uv = atlasUV(input.texCoord, i.uv, uint2(w, h));
        float c = saturate(glyphs.SampleLevel(linearSampler, uv, 0.0).r);
        float luminance = dot(i.color.rgb, float3(0.2126, 0.7152, 0.0722));
        // DirectWrite CreateAlphaTexture outputs linear-light coverage. Blending
        // into an sRGB backbuffer needs gamma < 1 (~0.70 -> exponent ~1.43) for
        // dark text on light backgrounds to match Direct2D/WinUI 3 stroke weight,
        // and gamma > 1 (~1.35) for light text on dark backgrounds.
        float gamma = lerp(0.70, 1.35, smoothstep(0.15, 0.85, luminance));
        float glyphAlpha = c > 0.0 ? pow(c, 1.0 / gamma) : 0.0;
        return premultiply(i.color) * (clipAlpha * glyphAlpha);
    }

    case KindBackdropFilter: {
        float cov = coverage(sdRoundedBox(input.logical, i.box, i.radii), pixel) * clipAlpha;
        if (cov <= 0.0) {
            discard;
        }
        uint bw, bh;
        glyphs.GetDimensions(bw, bh);
        float4 bg = glyphs.SampleLevel(linearSampler, clampedScreenUV(input.logical, size, bw, bh), 0.0);
        float sigmaPx = asfloat(i.kindAndPadding.z) * scale;
        float4 filtered = sigmaPx > 0.0
            ? sampleGaussian1D(images, input.logical / size, float2(0.0, 1.0), sigmaPx)
            : bg;
        if (i.kindAndPadding.y != 0u) {
            filtered = applyColorMatrix(i, filtered);
        }
        return lerp(bg, filtered, cov);
    }

    case KindImage:
    default: {
        float dist = sdRoundedBox(input.logical, i.box, i.radii);
        float mask = coverage(dist, pixel);
        uint w, h;
        images.GetDimensions(w, h);
        float2 uv = atlasUV(input.texCoord, i.uv, uint2(w, h));
        float4 sampled = images.SampleLevel(linearSampler, uv, 0.0);
        return premultiply(i.color * sampled) * (mask * clipAlpha);
    }
    }
}
