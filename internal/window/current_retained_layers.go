//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
)

type currentBaseLayer struct {
	texture cachedTexture
	sampler CurrentOrdinarySampler
	x, y    vec3
}

type currentBaseLayers [2]currentBaseLayer

func (l *currentBaseLayers) profile() ordinaryBaseProfile {
	if l != nil {
		return rigidLayersWithoutEnv
	}
	return rigidBaseWithoutEnv
}

func currentBaseLayerUV(sh *nap.RestShape) (*uint32, error) {
	var other *uint32
	for _, slot := range [...]int{1, 2} {
		if !hasSpatialMap(sh, slot) {
			continue
		}
		set := sh.Texturing.Textures[slot].UVSet
		if set == sh.Texturing.Textures[0].UVSet {
			continue
		}
		if int(set) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[set]) != len(sh.Positions) {
			return nil, &nap.UnsupportedCurrent{Operation: "retained layer lacks its selected authored UV stream"}
		}
		if other != nil && *other != set {
			return nil, &nap.UnsupportedCurrent{Operation: "retained layers exceed the two available UV streams"}
		}
		other = &set
	}
	return other, nil
}

func currentBaseLayerSameUV(sh *nap.RestShape, part, prepared *spatialPart) bool {
	set := prepared.auxUVSet
	if set == nil {
		return part.auxUVSet == nil && part.auxUV == nil && !part.auxLighting
	}
	if part.auxUVSet == nil || *part.auxUVSet != *set || part.auxLighting || len(part.auxUV) != len(sh.Positions) {
		return false
	}
	for i, uv := range sh.Data.UVSets[*set] {
		if !sameMeshUV(part.auxUV[i], [2]float32{uv.X, uv.Y}) {
			return false
		}
	}
	return true
}

func packCurrentBaseLayerUV(sh *nap.RestShape, part *spatialPart) error {
	if part.auxUVSet == nil {
		return nil
	}
	part.auxUV = make([][2]float32, len(sh.Positions))
	for i, uv := range sh.Data.UVSets[*part.auxUVSet] {
		if !currentTextureFinite(float64(uv.X)) || !currentTextureFinite(float64(uv.Y)) {
			return &nap.UnsupportedCurrent{Operation: "retained layer has a nonfinite UV"}
		}
		part.auxUV[i] = [2]float32{uv.X, uv.Y}
	}
	return nil
}

func (c currentDrawContext) prepareRigidBaseSamplers(pool *GeometryResidency, shape *nap.RestShape, part *spatialPart, preparePlot func() error, l *currentBaseLayers) error {
	var inputs [3]nap.CurrentOrdinaryBaseSamplerInput
	var err error
	if preparePlot != nil {

		if err = preparePlot(); err != nil {
			return err
		}
		for slot := range inputs {
			if hasSpatialMap(shape, slot) {
				m := shape.Texturing.Textures[slot]
				inputs[slot], err = c.window.currentOrdinaryBaseSamplerInput(m.Filter, m.Clamp)
				if err != nil {
					return err
				}
			}
		}
	} else {
		var refreshed nap.RestShape
		refreshed, inputs, err = c.sourceMaterial.PrepareBaseLayers(c.window.currentOrdinaryBaseSamplerInput)
		if err != nil {
			return err
		}
		shape.Texturing = refreshed.Texturing
	}
	part.currentSampler, err = currentObservedBaseSampler(inputs[0], shape.Texturing.Textures[0])
	if err != nil || l == nil {
		return err
	}
	for i := range l {
		slot := i + 1
		if !hasSpatialMap(shape, slot) {
			continue
		}
		mapping := shape.Texturing.Textures[slot]
		source, known, err := mapping.ObserveCurrentSourceTexture()
		if err != nil {
			return err
		}
		if !known || source == nil {
			return &nap.UnsupportedCurrent{Operation: "retained BASE layer lacks its physical SourceTexture"}
		}
		l[i].texture, err = currentOrdinaryEnvironmentTexture(pool, source)
		if err != nil {
			return err
		}
		l[i].sampler, err = currentObservedBaseSampler(inputs[slot], mapping)
		if err != nil {
			return err
		}
	}
	return nil
}

func (d *currentBaseLayer) reader(name, coordinate string, t nap.NIFTextureDescriptorRaw) (string, string, error) {
	if err := d.sampler.matchesMap(t.Filter, t.Clamp); err != nil {
		return "", "", err
	}
	v := d.sampler.words
	filter, err := spatialFilterWords(v.Min, v.Mag, v.Mip)
	if err != nil {
		return "", "", err
	}
	tex := name + "_tex"
	uv, setup, err := spatialReaderUVLayoutWords(v.AddressU, v.AddressV, true, tex, name, coordinate)
	if err != nil {
		return "", "", err
	}
	d.x, d.y, err = currentSpatialUVRows(t)
	if err != nil {
		return "", "", err
	}
	decl := "uniform sampler2D " + tex + ":" + filter + "," + currentOrdinarySamplerWrap(v) + ";" + setup + "\n"
	return decl, "texture(" + tex + "," + uv + ").rgb", nil
}

func (l *currentBaseLayers) program(code string, sh *nap.RestShape, part *spatialPart) (string, error) {
	const cascade = "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	if strings.Count(code, cascade) != 1 || strings.Count(code, "void fragment()") != 1 {
		return "", errors.New("retained layers lost their single BASE cascade")
	}
	set, err := currentBaseLayerUV(sh)
	if err != nil {
		return "", err
	}
	part.auxUVSet = set
	rgb := "v.rgb*current_primary0.rgb"
	for i, name := range [...]string{"dark", "detail"} {
		if !hasSpatialMap(sh, i+1) {
			if l[i].sampler.observed {
				return "", errors.New("retained BASE layer lost its reader")
			}
			continue
		}
		mapping := sh.Texturing.Textures[i+1]
		coordinate := "UV"
		if set != nil && mapping.UVSet == *set {
			coordinate = "UV2"
		}
		decl, sample, err := l[i].reader(name, coordinate, mapping)
		if err != nil {
			return "", err
		}
		if strings.Contains(code, name+"_tex") {
			return "", errors.New("duplicate retained BASE layer")
		}
		code = strings.Replace(code, "void fragment()", decl+"void fragment()", 1)
		if i == 0 {
			rgb = "v.rgb*clamp(current_primary0.rgb*" + sample + ",vec3(0.),vec3(1.))"
		} else {
			rgb = "clamp(2.0*" + sample + "*clamp(" + rgb + ",vec3(0.),vec3(1.)),vec3(0.),vec3(1.))"
		}
	}
	code = strings.Replace(code, cascade, "ALBEDO=fog*"+rgb+";", 1)
	for i, tex := range [...]string{"dark_tex", "detail_tex"} {
		d := &l[i]
		if !d.sampler.observed {
			continue
		}
		var err error
		code, err = currentOrdinaryMipLevels(code, len(d.texture.levels), d.texture.mipCount, d.sampler, tex, tex)
		if err != nil {
			return "", err
		}
	}
	return code, nil
}

func (l *currentBaseLayers) publish(w *Window, part *spatialPart) error {
	for i, name := range [...]string{"dark", "detail"} {
		d := &l[i]
		if !d.sampler.observed {
			continue
		}
		if err := bindSpatialTexture(part, name+"_tex", d.texture); err != nil {
			return err
		}
		s := scene{w: w}
		part.currentParameter(&s, name+"_uv_x", d.x)
		part.currentParameter(&s, name+"_uv_y", d.y)
		if s.err != nil {
			return s.err
		}
	}
	return nil
}
