static const uint KindQuad   = 0u;
static const uint KindShadow = 1u;
static const uint KindGlyph  = 2u;
static const uint KindImage  = 3u;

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
};

StructuredBuffer<Instance> instances : register(t0);
Texture2D<float> glyphs : register(t1);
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

float4 PSMain(VSOut input) : SV_Target {
    Instance i = instances[input.instanceIndex];
    float pixel = 1.0 / scale;
    float clipDistance = sdRoundedBox(input.logical, i.clipBounds, i.clipRadii);
    float clipAlpha = coverage(clipDistance, pixel);
    if (clipAlpha == 0.0) {
        discard;
    }

    switch (i.kindAndPadding.x) {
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
        float glyphAlpha = glyphs.SampleLevel(linearSampler, uv, 0.0);
        float luminance = dot(i.color.rgb, float3(0.2126, 0.7152, 0.0722));
        float gamma = lerp(1.35, 1.0, saturate(luminance));
        glyphAlpha = glyphAlpha > 0.0 ? pow(saturate(glyphAlpha), 1.0 / gamma) : 0.0;
        return premultiply(i.color) * (clipAlpha * glyphAlpha);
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
