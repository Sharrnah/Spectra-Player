#version 330 core
uniform vec2 iResolution;
uniform float iBass, iMid, iHigh;
out vec4 color;

void main() {
    vec2 p = (gl_FragCoord.xy - 0.5 * iResolution) / iResolution.y;
    float slot = floor((p.x + 0.213) / 0.142);
    float x = abs(p.x - (slot - 1.0) * 0.142);
    float level = slot < 1.0 ? iBass : slot < 2.0 ? iMid : iHigh;
    vec3 bg = vec3(0.031, 0.035, 0.063);
    vec3 rail = vec3(0.10, 0.12, 0.17);
    vec3 ink = vec3(0.38, 0.43, 0.53);
    float edge = 1.0 / iResolution.y;
    float sides = 1.0 - smoothstep(0.037 - edge, 0.037 + edge, x);
    float limits = step(0.0, slot) * (1.0 - step(3.0, slot));
    float track = sides * limits * (1.0 - smoothstep(0.16 - edge, 0.16 + edge, abs(p.y)));
    float top = -0.16 + max(0.004, 0.32 * clamp(level, 0.0, 1.0));
    float fill = 1.0 - smoothstep(top - edge, top + edge, p.y);
    color = vec4(mix(bg, mix(rail, ink, fill), track), 1.0);
}
