//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"bonasusx5/internal/nap"
)

type globeMip struct {
	texture *residentSourceTexture
	sampler CurrentOrdinarySamplerWords
}

type globeMipSet struct {
	sky   globeMip
	night []globeMip
}

func (s *globeMipSet) nightIndex(r *residentSourceTexture, filter, clamp uint32) int {
	for i, m := range s.night {
		if m.texture == r && m.sampler.Filter == filter && m.sampler.Clamp == clamp {
			return i + 1
		}
	}
	return 0
}

func globeMipSampler(w *Window, r *residentSourceTexture, filter, clamp uint32) (globeMip, error) {
	if len(r.extra) == 0 || uint32(len(r.extra)+1) != r.levels {
		return globeMip{}, errors.New("inconsistent authored globe texture levels")
	}
	sampler, err := w.CaptureCurrentOrdinarySampler(filter, clamp)
	if err != nil {
		return globeMip{}, err
	}
	words, err := sampler.Snapshot()
	return globeMip{r, words}, err
}

func (s *globeMipSet) collect(pool *GeometryResidency, sky *residentSourceTexture, surface *nap.GlobeSurface) error {
	if len(sky.extra) != 0 {
		m, err := globeMipSampler(pool.w, sky, 2, 3)
		if err != nil {
			return err
		}
		s.sky = m
	}
	if surface == nil || surface.Curvature == 0 {
		return nil
	}
	for _, mesh := range surface.Night {
		r, err := pool.currentSourceTextureLease(mesh.Texture)
		if err != nil {
			return err
		}
		if len(r.extra) == 0 || s.nightIndex(r, mesh.Filter, mesh.Clamp) != 0 {
			continue
		}
		if len(s.night) == 255 {
			return errors.New("night sampler index exceeds the globe canvas color channel")
		}
		m, err := globeMipSampler(pool.w, r, mesh.Filter, mesh.Clamp)
		if err != nil {
			return err
		}
		s.night = append(s.night, m)
	}
	return nil
}

func (m globeMip) reader(prefix string) string {
	v := m.sampler
	axis := ""
	if v.AddressU != v.AddressV {
		axis = "x"
		if v.AddressV == 3 {
			axis = "y"
		}
	}
	words := currentOrdinaryFilterWords{v.Min, v.Mag, v.Mip}
	return authoredMipReader(len(m.texture.extra), m.texture.levels, words, prefix+"_base", prefix, currentOrdinarySamplerWrap(v), axis, "", true)
}

func (s *globeMipSet) shader() string {
	if s.sky.texture == nil && len(s.night) == 0 {
		return globeTintShader
	}
	var readers, night strings.Builder
	code := globeTintShader
	if s.sky.texture != nil {
		readers.WriteString(s.sky.reader("cloud"))
		code = strings.NewReplacer(
			"textureGrad(cloud_base,cloud_uv(at),dx,dy)", "cloud_authored(cloud_uv(at),dx,dy)",
			"texture(cloud_base,cloud_uv(st))", "cloud_authored(cloud_uv(st),dFdx(cloud_uv(st)),dFdy(cloud_uv(st)))",
		).Replace(code)
	}
	for i, m := range s.night {
		prefix := fmt.Sprintf("night_%d", i)
		filter := "filter_linear"
		if m.sampler.Min == 1 {
			filter = "filter_nearest"
		}
		fmt.Fprintf(&readers, "uniform sampler2D %s_base:%s,%s;\n", prefix, filter, currentOrdinarySamplerWrap(m.sampler))
		readers.WriteString(m.reader(prefix))
		fmt.Fprintf(&night, "if(int(round(surface_stream.g*255.))==%d){COLOR=%s_authored(st,dFdx(st),dFdy(st));}else ", i+1, prefix)
	}
	const sample = "COLOR = textureGrad(TEXTURE,fract(st),dFdx(st),dFdy(st));"
	code = strings.Replace(code, sample, night.String()+sample, 1)
	return strings.Replace(code, "void fragment()", readers.String()+"void fragment()", 1)
}

func (t *globeTint) bindMips(w *Window, next globeMipSet) error {
	if next.sky == t.mips.sky && slices.Equal(next.night, t.mips.night) {
		return nil
	}
	if err := t.clearShape(); err != nil {
		return err
	}
	if err := w.bindShader(t.draw, next.shader()); err != nil {
		return err
	}
	t.layers = globeLayerState{}
	if t.mask != nil {
		if err := bindCanvasTexture(t.draw, "layer_colors", t.mask); err != nil {
			return err
		}
	}
	bind := func(prefix string, m globeMip) error {
		for i, texture := range m.texture.extra {
			if err := bindCanvasTexture(t.draw, fmt.Sprintf("%s_mip_%d", prefix, i+1), texture); err != nil {
				return err
			}
		}
		return nil
	}
	if next.sky.texture != nil {
		if err := bind("cloud", next.sky); err != nil {
			return err
		}
	}
	for i, m := range next.night {
		prefix := fmt.Sprintf("night_%d", i)
		if err := bindCanvasTexture(t.draw, prefix+"_base", m.texture.native); err != nil {
			return err
		}
		if err := bind(prefix, m); err != nil {
			return err
		}
	}
	t.mips = next
	return nil
}
