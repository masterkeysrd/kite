#version 300 es
precision highp float;
precision highp int;

uniform highp sampler2D uInstances;
uniform sampler2D uGlyphs;
uniform sampler2D uImages;
uniform vec2 uViewport;
uniform float uScale;
flat in int vInstance;
in vec2 vLogical;
in vec2 vUV;
out vec4 outColor;

const int KindQuad = 0;
const int KindShadow = 1;
const int KindGlyph = 2;
const int KindImage = 3;
const int KindCopy = 4;
const int KindBlurH = 5;
const int KindBackdropFilter = 6;
const int KindBlendComposite = 7;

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
const int ColumnClipRect = 11;
const int ColumnClip2Bounds = 12;
const int ColumnClip2Radii = 13;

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

// WebGL FBO textures store row 0 at NDC y=-1, whereas vertexMain maps logical y=0 to NDC y=+1.
vec2 fboUV() {
    return vec2(vLogical.x / uViewport.x, 1.0 - vLogical.y / uViewport.y);
}

vec2 clampedScreenUV(sampler2D tex) {
    vec2 texel = 1.0 / vec2(textureSize(tex, 0));
    return clamp(fboUV(), 0.5 * texel, 1.0 - 0.5 * texel);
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
    for (int k = 1; k <= 48; ++k) {
        if (k > samples) {
            break;
        }
        float d = float(k) * stepPx;
        float w = exp(-d * d * invTwoSigma2);
        vec2 offset = dir * d * texel;
        sum += texture(tex, clamp(uv + offset, minUV, maxUV)) * w;
        sum += texture(tex, clamp(uv - offset, minUV, maxUV)) * w;
        weightSum += 2.0 * w;
    }
    return sum / weightSum;
}

vec4 applyColorMatrix(vec4 premul) {
    float a = premul.a;
    vec3 straight = a > 0.0 ? clamp(premul.rgb / a, 0.0, 1.0) : vec3(0.0);
    vec4 c = vec4(straight, a);
    vec4 m0 = field(ColumnColor);
    vec4 m1 = field(ColumnBorderColor);
    vec4 m2 = field(ColumnBorderWidths);
    vec4 m3 = field(ColumnUV);
    vec4 m4 = field(ColumnShadow);
    float nr = dot(m0, c) + m4.x;
    float ng = dot(m1, c) + m4.y;
    float nb = dot(m2, c) + m4.z;
    float na = clamp(dot(m3, c) + m4.w, 0.0, 1.0);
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

float blendChannel(float cb, float cs, int mode) {
    switch (mode) {
    case 1:  return cb * cs;
    case 2:  return cb + cs - cb * cs;
    case 3:  return hardLight(cs, cb);
    case 4:  return min(cb, cs);
    case 5:  return max(cb, cs);
    case 6:  return cb <= 0.0 ? 0.0 : (cs >= 1.0 ? 1.0 : min(1.0, cb / (1.0 - cs)));
    case 7:  return cb >= 1.0 ? 1.0 : (cs <= 0.0 ? 0.0 : 1.0 - min(1.0, (1.0 - cb) / cs));
    case 8:  return hardLight(cb, cs);
    case 9:  return softLight(cb, cs);
    case 10: return abs(cb - cs);
    case 11: return cb + cs - 2.0 * cb * cs;
    default: return cs;
    }
}

vec4 compositeBlend(vec4 dst, vec4 src, int mode) {
    float as = src.a;
    if (as <= 0.0) {
        return dst;
    }
    float ab = dst.a;
    if (ab <= 0.0) {
        return src;
    }
    if (mode == 0 && as >= 1.0) {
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

vec4 fragmentMain() {
    vec4 kindVec = field(ColumnKind);
    int kind = int(kindVec.x + 0.5);

    if (kind == KindCopy) {
        return texture(uImages, clampedScreenUV(uImages));
    }
    if (kind == KindBlurH) {
        float sigmaPx = kindVec.z * uScale;
        return sampleGaussian1D(uImages, fboUV(), vec2(1.0, 0.0), sigmaPx);
    }
    if (kind == KindBlendComposite) {
        vec4 dst = texture(uGlyphs, clampedScreenUV(uGlyphs));
        vec4 src = texture(uImages, clampedScreenUV(uImages));
        float transparency = clamp(kindVec.z, 0.0, 1.0);
        return compositeBlend(dst, src * (1.0 - transparency), int(kindVec.w + 0.5));
    }

    float clip = coverage(roundedDistance(field(ColumnClipRect), vec4(0.0)));
    clip = min(clip, coverage(roundedDistance(field(ColumnClipBounds), field(ColumnClipRadii))));
    clip = min(clip, coverage(roundedDistance(field(ColumnClip2Bounds), field(ColumnClip2Radii))));
    if (clip == 0.0) {
        discard;
    }
    vec4 box = field(ColumnBox);
    vec4 color = field(ColumnColor);
    vec4 radii = field(ColumnRadii);
    float distance = roundedDistance(box, radii);
    switch (kind) {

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

    case KindBackdropFilter: {
        float cov = coverage(distance) * clip;
        if (cov <= 0.0) {
            discard;
        }
        vec4 bg = texture(uGlyphs, clampedScreenUV(uGlyphs));
        float sigmaPx = kindVec.z * uScale;
        vec4 filtered = sigmaPx > 0.0
            ? sampleGaussian1D(uImages, fboUV(), vec2(0.0, 1.0), sigmaPx)
            : bg;
        if (int(kindVec.w + 0.5) != 0) {
            filtered = applyColorMatrix(filtered);
        }
        return mix(bg, filtered, cov);
    }

    case KindImage:
    default:
        return premultiply(color * atlasSample(uImages)) * (coverage(distance) * clip);
    }
}

void main() {
    outColor = fragmentMain();
}
