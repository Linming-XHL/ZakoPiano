Shader "ZakoPiano/Vertex Color"
{
    SubShader
    {
        Tags { "RenderType"="Opaque" }
        Pass
        {
            CGPROGRAM
            #pragma vertex vert
            #pragma fragment frag
            #include "UnityCG.cginc"

            struct VertexInput { float4 position : POSITION; float3 normal : NORMAL; fixed4 color : COLOR; };
            struct VertexOutput { float4 position : SV_POSITION; fixed4 color : COLOR; };

            VertexOutput vert(VertexInput v)
            {
                VertexOutput o;
                o.position = UnityObjectToClipPos(v.position);
                float shade = 0.65 + 0.35 * saturate(dot(UnityObjectToWorldNormal(v.normal), normalize(float3(0.35, 0.9, -0.4))));
                o.color = fixed4(v.color.rgb * shade, 1);
                return o;
            }

            fixed4 frag(VertexOutput input) : SV_Target { return input.color; }
            ENDCG
        }
    }
}
