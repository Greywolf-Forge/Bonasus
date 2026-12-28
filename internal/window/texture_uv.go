//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"math"
)

func textureUV(name, sampler string, desc nap.NIFTextureDescriptorRaw) (string, error) {
	if !desc.Enabled || desc.Filter != 2 || desc.UVSet != 0 || !desc.HasTransform || desc.Transform.Method != 1 || desc.Clamp > 3 {
		return "", errors.New("unsupported source UV transform or sampler")
	}
	t := desc.Transform
	for _, x := range []float32{t.Origin.X, t.Origin.Y, t.Offset.Y, t.Scale.X, t.Scale.Y, t.Rotation} {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return "", errors.New("nonfinite source UV transform")
		}
	}
	sn, cs := math.Sincos(float64(t.Rotation))

	uv := fmt.Sprintf("vec2 %s(vec2 q,float u){vec2 o=vec2(%s,%s);vec2 v=vec2(%s,%s)*vec2(%s*(q.x-o.x-u)+%s*(q.y+%s-o.y),%s*(q.x-o.x-u)+%s*(q.y+%s-o.y))+o;", name, shaderFloat(t.Origin.X), shaderFloat(t.Origin.Y), shaderFloat(t.Scale.X), shaderFloat(t.Scale.Y), shaderFloat(float32(cs)), shaderFloat(float32(sn)), shaderFloat(t.Offset.Y), shaderFloat(-float32(sn)), shaderFloat(float32(cs)), shaderFloat(t.Offset.Y))

	if desc.Clamp == 0 || desc.Clamp == 1 {
		uv += "float dx=.5/float(textureSize(" + sampler + ",0).x);v.x=clamp(v.x,dx,1.-dx);"
	}
	if desc.Clamp == 0 || desc.Clamp == 2 {
		uv += "float dy=.5/float(textureSize(" + sampler + ",0).y);v.y=clamp(v.y,dy,1.-dy);"
	}
	return uv + "return v;}\n", nil
}
