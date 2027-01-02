//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strings"

	"bonasusx5/internal/nap"
)

func boundedMipStorage(h nap.DDSHeader, data []byte) ([]byte, uint32, error) {
	full := uint32(bits.Len32(max(h.Width, h.Height)))
	levels := h.Levels()
	if h.Width == 0 || h.Height == 0 || levels == 0 || levels > full {
		return nil, 0, errors.New("invalid bounded mip extent")
	}
	if levels == 1 || levels == full {
		return data, levels, nil
	}
	unit, size := uint64(4), uint64(16)
	switch h.FourCC {
	case "":
		unit, size = 1, 4
	case "DXT1":
		size = 8
	case "DXT3", "DXT5":
	default:
		return nil, 0, fmt.Errorf("unknown bounded texture format %q", h.FourCC)
	}
	var n uint64
	for i := uint32(0); i < full; i++ {
		x := (uint64(max(1, h.Width>>i)) + unit - 1) / unit
		y := (uint64(max(1, h.Height>>i)) + unit - 1) / unit
		if x > (math.MaxInt-n)/y/size {
			return nil, 0, errors.New("bounded mip storage overflow")
		}
		n += x * y * size
		if i+1 == levels && n != uint64(len(data)) {
			return nil, 0, fmt.Errorf("bounded mip storage needs %d bytes, got %d", n, len(data))
		}
	}
	storage := make([]byte, n)
	copy(storage, data)
	return storage, full, nil
}

const terrainLOD = `
float terrain_lod(vec2 p, float last_level){
 vec2 dx=dFdx(p),dy=dFdy(p);
 float rho=max(dot(dx,dx),dot(dy,dy));
 return min(0.5*log2(max(rho,1e-20)),last_level);
}
`

func terrainMipProgram(code, sampler string, levels uint32, coords ...string) (string, error) {
	if levels == 0 {
		return code, nil
	}
	if levels < 2 || !strings.Contains(code, "void fragment()") {
		return "", errors.New("invalid terrain sampler program")
	}
	prefix := "texture(" + sampler + ","
	for _, uv := range coords {
		call := prefix + uv + ")"
		if !strings.Contains(code, call) {
			return "", fmt.Errorf("bounded mip clamp has no %s", call)
		}
		tap := fmt.Sprintf("textureLod(%s,%s,terrain_lod((%s)*vec2(textureSize(%s,0)),%d.))", sampler, uv, uv, sampler, levels-1)
		code = strings.ReplaceAll(code, call, tap)
	}
	if strings.Contains(code, prefix) {
		return "", fmt.Errorf("unclamped terrain sampler %s", sampler)
	}
	if !strings.Contains(code, terrainLOD) {
		code = strings.Replace(code, "void fragment()", terrainLOD+"void fragment()", 1)
	}
	return code, nil
}
