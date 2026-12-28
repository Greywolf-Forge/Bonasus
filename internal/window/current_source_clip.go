//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"
	"strings"
)

type currentSourcePrimitiveClip struct{ plane [4]float32 }

func (clip currentSourcePrimitiveClip) validate() error {
	var normal float64
	for i, value := range clip.plane {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return errors.New("primitive clip has a nonfinite source coefficient")
		}
		if i < 3 {
			normal += float64(value) * float64(value)
		}
	}
	if normal == 0 {
		return errors.New("primitive clip has no source normal")
	}
	return nil
}

func (clip currentSourcePrimitiveClip) program(code string) (string, error) {
	if err := clip.validate(); err != nil {
		return "", err
	}
	return currentSourceClipProgram(code)
}

func currentSourceClipProgram(code string) (string, error) {
	return currentSourceClipProgramAfter(code, "void vertex(){")
}

const currentSourceSkinPosition = "VERTEX = vec3(source_world.x, source_world.z, -source_world.y);"

func (clip currentSourcePrimitiveClip) skinProgram(code string) (string, error) {
	if err := clip.validate(); err != nil {
		return "", err
	}
	return currentSourceClipProgramAfter(code, currentSourceSkinPosition)
}

const currentSourceClipDeclarations = `
uniform float source_primitive_clip_a;
uniform float source_primitive_clip_b;
uniform float source_primitive_clip_c;
uniform float source_primitive_clip_d;
varying float source_primitive_clip_distance;
`

const currentSourceClipVertex = `
vec4 source_primitive_clip_world=MODEL_MATRIX*vec4(VERTEX,1.0);
source_primitive_clip_distance=dot(
    vec4(source_primitive_clip_a,source_primitive_clip_b,source_primitive_clip_c,source_primitive_clip_d),
    vec4(source_primitive_clip_world.x,-source_primitive_clip_world.z,source_primitive_clip_world.y,source_primitive_clip_world.w));
`

const currentSourceClipFragment = "if(source_primitive_clip_distance<0.0){discard;}"

func currentSourceClipProgramAfter(code, position string) (string, error) {
	if strings.Count(code, position) != 1 || strings.Count(code, "shader_type spatial;") != 1 ||
		strings.Count(code, "void vertex(){") != 1 ||
		strings.Count(code, "void fragment(){") != 1 ||
		strings.Contains(code, "source_primitive_clip") {
		return "", errors.New("primitive clip lost the shared spatial program shape")
	}

	const fragment = "void fragment(){"
	return editShaderText(code,
		insertAt(strings.Index(code, "void vertex(){"), currentSourceClipDeclarations),
		insertAt(strings.Index(code, position)+len(position), currentSourceClipVertex),
		insertAt(strings.Index(code, fragment)+len(fragment), currentSourceClipFragment)), nil
}

func currentSourceClipBaseProgram(code, position string) (string, error) {
	base := code
	for _, snippet := range [...]string{currentSourceClipDeclarations, currentSourceClipVertex, currentSourceClipFragment} {
		if strings.Count(base, snippet) != 1 {
			return "", errors.New("primitive clip lost its exact shared composition")
		}
		base = strings.Replace(base, snippet, "", 1)
	}
	if strings.Contains(base, "source_primitive_clip") {
		return "", errors.New("primitive clip retains an unowned source symbol")
	}
	repeated, err := currentSourceClipProgramAfter(base, position)
	if err != nil {
		return "", err
	}
	if repeated != code {
		return "", errors.New("primitive clip moved from its actual vertex or fragment prefix")
	}
	return base, nil
}

func (clip currentSourcePrimitiveClip) publish(s *scene, part *spatialPart) {

	h := part.rigidUniforms
	var words [4]uint32
	if h != nil {
		for i, v := range clip.plane {
			words[i] = math.Float32bits(v)
		}
		if h.hasClip && h.clip == words {
			return
		}
	}
	for i, name := range [...]string{"source_primitive_clip_a", "source_primitive_clip_b", "source_primitive_clip_c", "source_primitive_clip_d"} {
		part.currentParameter(s, name, float64(clip.plane[i]))
	}
	if h != nil {
		h.clip, h.hasClip = words, s.err == nil
	}
}
