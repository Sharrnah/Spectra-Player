#version 300 es
precision highp float;
precision highp int;
uniform vec2 iResolution;
uniform float iTime, iBeat, iBeatPhase, iBeatCount, iBass, iMid, iHigh;
uniform float svjReactivity;
uniform bool svjAudioLink;
uniform vec4 svjBandHistory[128];
uniform sampler2D svjDFT;
uniform float svjBandHistoryFraction;
#define SVJ_FALLBACK_BPM 140.0
#define AUDIOLINK_4BAND_TARGET_RATE 90.0
float SVJ_Band(uint delay, int band) {
    if (delay >= 128u || band < 0 || band > 3) return 0.0;
    return svjBandHistory[int(delay)][band];
}
float SVJ_Band(int delay, int band) {return SVJ_Band(uint(max(delay, 0)), band);}
float SVJ_Band(uint delay, uint band) {return SVJ_Band(delay, int(band));}
float SVJ_Band(int delay, uint band) {return SVJ_Band(uint(max(delay, 0)), int(band));}
out vec4 svjColor;
#define float2 vec2
#define float3 vec3
#define float4 vec4
#define uint2 uvec2
#define float2x2 mat2
#define lerp mix
#define frac fract
#define atan2 atan
#define saturate(x) clamp((x),0.0,1.0)
#define LOOP
#define GLOBAL
#define PI 3.14159265359
#define TAU 6.28318530718

// Expose the part of the AudioLink texture backed by local playback analysis.
// Four band rows, two DFT rows and the history clock are backed by PCM.
#define SVJ_AUDIOLINK_WIDTH 128
#define SVJ_ALPASS_AUDIOLINK uvec2(0u, 0u)
#define ALPASS_AUDIOLINK SVJ_ALPASS_AUDIOLINK
#define ALPASS_AUDIOLINKHISTORY uvec2(1u, 0u)
#define ALPASS_DFT uvec2(0u, 4u)
#define AUDIOLINK_ETOTALBINS 240
#define ALPASS_GENERALVU uvec2(0u, 22u)
#define AUDIOLINK_WIDTH SVJ_AUDIOLINK_WIDTH

bool SVJ_AudioLinkIsAvailable() { return svjAudioLink; }
vec4 SVJ_AudioLinkData(uvec2 xy) {
    if (!SVJ_AudioLinkIsAvailable()) return vec4(0.0);
    if (xy.y < 4u && xy.x < uint(SVJ_AUDIOLINK_WIDTH)) return vec4(vec3(SVJ_Band(xy.x, xy.y)), 1.0);
    if (xy.y >= 4u && xy.y < 6u && xy.x < 128u) return texelFetch(svjDFT, ivec2(xy - ALPASS_DFT), 0);
    if (all(equal(xy, ALPASS_GENERALVU + uvec2(4u, 1u)))) return vec4(svjBandHistoryFraction, 0.0, 0.0, 0.0);
    return vec4(0.0);
}
vec4 SVJ_AudioLinkDataMultiline(uvec2 xy) {
    uint width = uint(SVJ_AUDIOLINK_WIDTH);
    return SVJ_AudioLinkData(uvec2(xy.x % width, xy.y + xy.x / width));
}
vec4 SVJ_AudioLinkLerpMultiline(vec2 xy) {
    uvec2 index = uvec2(xy);
    return mix(SVJ_AudioLinkDataMultiline(index), SVJ_AudioLinkDataMultiline(index + uvec2(1u, 0u)), fract(xy.x));
}
#define AudioLinkIsAvailable SVJ_AudioLinkIsAvailable
#define AudioLinkData SVJ_AudioLinkData
#define AudioLinkDataMultiline SVJ_AudioLinkDataMultiline
#define AudioLinkLerpMultiline SVJ_AudioLinkLerpMultiline
mat2 mat2Rows(float a,float b,float c,float d){return mat2(a,c,b,d);}
vec2 mul(vec2 v,mat2 m){return v*m;}
vec2 mul(mat2 m,vec2 v){return m*v;}
float spectrum(float x) {
    if (!svjAudioLink) return 0.0;
    return saturate(SVJ_AudioLinkLerpMultiline(vec2(clamp(x, 0.0, 1.0) * float(AUDIOLINK_ETOTALBINS), 4.0)).r * 1.4 * svjReactivity);
}

float2x2 rot(float a)
{
    float c = cos(a);
    float s = sin(a);
    return mat2Rows(c, -s, s, c);
}

// Floored modulo like GLSL mod(). HLSL fmod() keeps the sign of x, which breaks tilings
// and kaleidoscope segments for negative coordinates.
float modulo(float x, float y) { return x - y * floor(x / y); }
float2 modulo(float2 x, float y) { return x - y * floor(x / y); }
float2 modulo(float2 x, float2 y) { return x - y * floor(x / y); }
float3 modulo(float3 x, float y) { return x - y * floor(x / y); }

float hash11(float p)
{
    p = frac(p * 0.1031);
    p *= p + 33.33;
    p *= p + p;
    return frac(p);
}

float hash21(float2 p)
{
    float3 p3 = frac(float3(p.xyx) * 0.1031);
    p3 += dot(p3, p3.yzx + 33.33);
    return frac((p3.x + p3.y) * p3.z);
}

float2 hash22(float2 p)
{
    float3 p3 = frac(float3(p.xyx) * float3(0.1031, 0.1030, 0.0973));
    p3 += dot(p3, p3.yzx + 33.33);
    return frac((p3.xx + p3.yz) * p3.zy);
}

float vnoise(float2 p)
{
    float2 i = floor(p);
    float2 f = frac(p);
    float2 u = f * f * (3.0 - 2.0 * f);
    return lerp(lerp(hash21(i), hash21(i + float2(1.0, 0.0)), u.x), lerp(hash21(i + float2(0.0, 1.0)), hash21(i + float2(1.0, 1.0)), u.x), u.y);
}

float fbm(float2 p)
{
    float v = 0.0;
    float a = 0.5;
    float2x2 m = mat2Rows(1.6, 1.2, -1.2, 1.6);

    for (int i = 0; i < 5; i++)
    {
        v += a * vnoise(p);
        p = mul(p, m);
        a *= 0.5;
    }

    return v;
}

// Cosine palette by Inigo Quilez.
float3 pal(float t, float3 a, float3 b, float3 c, float3 d)
{
    return a + b * cos(TAU * (c * t + d));
}

float3 hsv(float h, float s, float v)
{
    float3 k = saturate(abs(frac(h + float3(0.0, 2.0, 1.0) / 3.0) * 6.0 - 3.0) - 1.0);
    return v * lerp(float3(1.0, 1.0, 1.0), k, s);
}

// Centered coordinates, y from -0.5 to 0.5, x scaled by the aspect ratio.
float2 uvc(float2 fc)
{
    return (fc - 0.5 * iResolution) / iResolution.y;
}



// Older machine shaders adjust their own per-fragment copy of the Spectra
// inputs in wxSelectMachineInput. Never write the GL uniform or simulate Udon.
float svjPackBeat, svjPackBass, svjPackMid, svjPackHigh;
bool svjPackUsesAudio;
void svjInitPackInputs() {
    svjPackBeat = iBeat; svjPackBass = iBass; svjPackMid = iMid; svjPackHigh = iHigh;
    svjPackUsesAudio = svjAudioLink;
}
#define iBeat svjPackBeat
#define iBass svjPackBass
#define iMid svjPackMid
#define iHigh svjPackHigh
#define svjAudioLink svjPackUsesAudio
#define _UdonEsskaSpectraResolution vec4(iResolution, 0.0, 0.0)
#define _UdonEsskaSpectraAudioInput 1.0
