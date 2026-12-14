#define MAX_LIGHTS 4
cbuffer SceneCB : register(b0) {
    float4x4 viewProj;
};

Texture2D albedoMap : register(t0);
SamplerState linearSampler : register(s0);

float4 PSMain(float2 uv : TEXCOORD0) : SV_Target {
    return albedoMap.Sample(linearSampler, uv);
}
