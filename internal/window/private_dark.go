//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"strings"
)

func privateDarkStage(code string, sh *nap.RestShape, p *spatialPart, tex cachedTexture, baseSlot int) (string, error) {
	if sh.Texturing.ApplyMode != 2 || baseSlot != 0 {
		return "", errors.New("unbound private DARK apply mode")
	}
	t := sh.Texturing.Textures[1]
	coordinate, err := p.bindSceneLayerUV(sh, baseSlot, 1)
	if err != nil {
		return "", err
	}
	uv, setup, e := spatialReaderUV(t, "dark_tex", "dark", coordinate)
	if e != nil {
		return "", e
	}
	filter, err := spatialFilter(t.Filter)
	if err != nil {
		return "", fmt.Errorf("private DARK sampler: %w", err)
	}
	for _, anchor := range []string{"void fragment()", "float alpha=", "*scene_light;"} {
		if strings.Count(code, anchor) != 1 {
			return "", fmt.Errorf("private DARK shader needs one %q binding", anchor)
		}
	}
	code = strings.Replace(code, "void fragment()", "uniform sampler2D dark_tex:"+filter+","+spatialSamplerWrap(t.Clamp)+";"+setup+" void fragment()", 1)
	code = strings.Replace(code, "float alpha=", "vec3 dark=texture(dark_tex,"+uv+").rgb;float alpha=", 1)
	code = strings.Replace(code, "*scene_light;", "*clamp(scene_light*dark,vec3(0.),vec3(1.));", 1)
	consumes := func(x uint16) bool { return x >= 6 && x <= 10 }
	var flags uint16
	if sh.Alpha != nil {
		flags = sh.Alpha.Flags
	}
	if flags&0x200 == 0 && (flags&1 == 0 || !consumes(flags>>1&15) && !consumes(flags>>5&15)) {
		if !strings.Contains(code, "float alpha=v.a*opacity;") {
			return "", errors.New("private DARK shader lacks source base alpha")
		}
		code = strings.Replace(code, "float alpha=v.a*opacity;", "float alpha=v.a;", 1)
	}
	return spatialMips(code, tex, int(t.Filter), "dark_tex", "dark_tex", spatialSamplerWrap(t.Clamp)), nil
}
