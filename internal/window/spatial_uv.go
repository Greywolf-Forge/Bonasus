//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"math"
)

type spatialUV struct {
	slot        int
	transform   nap.NIFTextureTransformRaw
	retained    bool
	rows        [6]uint32
	initialized bool

	inputUVSet   uint32
	inputUVKnown bool
}

func uvRows(t nap.NIFTextureTransformRaw) (vec3, vec3, error) {
	a, b, err := nap.TextureTransformRows(t)
	return vec3{X: a.X, Y: a.Y, Z: a.Z}, vec3{X: b.X, Y: b.Y, Z: b.Z}, err
}

func updateSpatialUV(s *scene, part *spatialPart, sh *nap.RestShape, slot int) error {
	if sh.Texturing == nil || slot < 0 || slot >= len(sh.Texturing.Textures) {
		return errors.New("spatial UV lost its current descriptor")
	}
	if part.mapping == nil {
		part.mapping = &spatialUV{slot: slot}
	}
	if part.mapping.retained {
		return updateCurrentSpatialReaderUV(s, part.material, part.mapping, sh.Texturing.Textures[slot], "source")
	}
	return updateSpatialMaterialUV(s, part.material, part.mapping, sh.Texturing.Textures[slot])
}

func updateSpatialMaterialUV(s *scene, material nodeRef, state *spatialUV, descriptor nap.NIFTextureDescriptorRaw) error {
	return updateSpatialReaderUV(s, material, state, descriptor, "source")
}

func updateSpatialReaderUV(s *scene, material nodeRef, state *spatialUV, descriptor nap.NIFTextureDescriptorRaw, reader string) error {
	t := spatialUVTransform(descriptor)
	if state.initialized && !state.retained && t == state.transform {
		return nil
	}
	row0, row1, e := uvRows(t)
	if e != nil {
		return e
	}

	state.initialized = false
	s.set(material, "set_shader_parameter", reader+"_uv_x", row0)
	s.set(material, "set_shader_parameter", reader+"_uv_y", row1)
	if s.err != nil {
		return s.err
	}
	state.transform, state.retained, state.initialized = t, false, true
	return nil
}

func updateCurrentSpatialReaderUV(s *scene, material nodeRef, state *spatialUV, descriptor nap.NIFTextureDescriptorRaw, reader string) error {
	row0, row1, err := currentSpatialUVRows(descriptor)
	if err != nil {
		return err
	}
	words := [6]uint32{math.Float32bits(row0.X), math.Float32bits(row0.Y), math.Float32bits(row0.Z),
		math.Float32bits(row1.X), math.Float32bits(row1.Y), math.Float32bits(row1.Z)}
	if state.initialized && state.retained && state.rows == words {
		return nil
	}
	state.initialized = false
	s.set(material, "set_shader_parameter", reader+"_uv_x", row0)
	s.set(material, "set_shader_parameter", reader+"_uv_y", row1)
	if s.err != nil {
		return s.err
	}
	state.rows, state.retained, state.initialized = words, true, true
	return nil
}

func currentSpatialUVRows(d nap.NIFTextureDescriptorRaw) (vec3, vec3, error) {
	if !d.HasTransform {

		return vec3{X: 1}, vec3{Y: 1}, nil
	}
	matrix, err := d.Transform.ReadCurrentTextureMatrix()
	if err != nil {
		return vec3{}, vec3{}, err
	}
	return vec3{X: matrix[0], Y: matrix[1], Z: matrix[2]}, vec3{X: matrix[3], Y: matrix[4], Z: matrix[5]}, nil
}

func spatialUVTransform(d nap.NIFTextureDescriptorRaw) nap.NIFTextureTransformRaw {
	if d.HasTransform {
		return d.Transform
	}
	return nap.NIFTextureTransformRaw{Scale: nap.NIFVec2{X: 1, Y: 1}}
}

func currentUVDescriptor(d nap.NIFTextureDescriptorRaw) nap.NIFTextureDescriptorRaw {
	d.Transform = spatialUVTransform(d)
	d.HasTransform = true
	return d
}

func spatialTextureUV(t nap.NIFTextureDescriptorRaw) (string, string, error) {
	return spatialReaderUV(t, "albedo_tex", "source", "UV")
}

func spatialReaderUV(t nap.NIFTextureDescriptorRaw, sampler, reader, coordinate string) (string, string, error) {
	uv, transform, err := spatialReaderUVLayout(t.Clamp, t.HasTransform, sampler, reader, coordinate)
	if err != nil {
		return "", "", err
	}
	if t.HasTransform {
		if _, _, err := uvRows(t.Transform); err != nil {
			return "", "", err
		}
	}
	return uv, transform, nil
}

func currentSpatialTextureUV(t nap.NIFTextureDescriptorRaw) (string, string, error) {
	uv, transform, err := spatialReaderUVLayout(t.Clamp, true, "albedo_tex", "source", "UV")
	if err != nil {
		return "", "", err
	}
	if _, _, err := currentSpatialUVRows(t); err != nil {
		return "", "", err
	}
	return uv, transform, nil
}

func spatialReaderUVLayout(clamp uint32, transformed bool, sampler, reader, coordinate string) (string, string, error) {
	var u, v uint32
	switch clamp {
	case 0:
		u, v = 3, 3
	case 1:
		u, v = 3, 1
	case 2:
		u, v = 1, 3
	case 3:
		u, v = 1, 1
	default:
		return "", "", errors.New("unknown source texture wrap")
	}
	return spatialReaderUVLayoutWords(u, v, transformed, sampler, reader, coordinate)
}

func spatialReaderUVLayoutWords(u, v uint32, transformed bool, sampler, reader, coordinate string) (string, string, error) {
	if (u != 1 && u != 3) || (v != 1 && v != 3) {
		return "", "", errors.New("unknown source texture address words")
	}
	clampU, clampV := u == 3 && v == 1, u == 1 && v == 3
	uv := coordinate
	if clampU {
		uv = fmt.Sprintf("vec2(clamp(%s.x,0.,1.),%s.y)", coordinate, coordinate)
	} else if clampV {
		uv = fmt.Sprintf("vec2(%s.x,clamp(%s.y,0.,1.))", coordinate, coordinate)
	}
	var transform string
	if transformed {
		transform = fmt.Sprintf("uniform vec3 %[1]s_uv_x;uniform vec3 %[1]s_uv_y; vec2 %[1]s_uv(vec2 q){vec3 v=vec3(q,1.0);vec2 p=vec2(dot(%[1]s_uv_x,v),dot(%[1]s_uv_y,v));", reader)
		if clampU {
			transform += spatialTexelClamp(sampler, "0", "p", "x")
		}
		if clampV {
			transform += spatialTexelClamp(sampler, "0", "p", "y")
		}
		transform += "return p;}"
		uv = reader + "_uv(" + coordinate + ")"
	}
	return uv, transform, nil
}

func spatialTexelClamp(sampler, level, point, axis string) string {
	return fmt.Sprintf("float d%[4]s=.5/float(textureSize(%[1]s,%[2]s).%[4]s);%[3]s.%[4]s=clamp(%[3]s.%[4]s,d%[4]s,1.-d%[4]s);", sampler, level, point, axis)
}
