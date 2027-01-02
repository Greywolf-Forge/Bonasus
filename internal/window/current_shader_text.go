//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
)

func (w *Window) unitShaderCompiler() *shaderTextCache {
	if w == nil || !silvestris.X2() {
		return nil
	}
	return &w.shaderText
}

const alphaReferenceUniform = "x5_alpha_reference"

func sharedAlphaTest(code string, alpha *nap.NIFAlphaPropertyRaw) (string, bool) {
	const fragment = "void fragment()"
	if alpha == nil || alpha.Flags&0x200 == 0 || !strings.Contains(code, "blend_mix") {
		return code, false
	}
	cut := spatialAlphaCut(alpha)
	if cut == "" || cut == "discard;" || strings.Count(code, cut) != 1 ||
		strings.Count(code, fragment) != 1 || strings.Index(code, fragment) > strings.Index(code, cut) ||
		strings.Contains(code, alphaReferenceUniform) {
		return code, false
	}
	test := strings.Replace(cut, shaderFloat(float32(alpha.Threshold)/255), alphaReferenceUniform, 1)
	code = strings.Replace(code, cut, test, 1)
	return strings.Replace(code, fragment, "uniform float "+alphaReferenceUniform+";\n"+fragment, 1), true
}

type shaderTextStage uint8

const (
	unlitText shaderTextStage = iota + 1
	decalText
	decalDisplayText
	lightBankText
	type1DisplayText
	type1CoverageText
	diffuseType1CoverageText
	environmentCoverageText
	decalEnvironmentCoverageText
	oneOneCoverageText
	glowPrimaryText
	glowEmissiveText
	particlePrimaryText
	particleOneOneText
	particleGlowText
	skinInstanceText
	skinPoseText
	skinStreamText
	oneOneOutputText
	unclipText
	rigidPrimaryText
)

type shaderTextKey struct {
	source           string
	fw, fh           int
	flags            uint16
	base, clip       bool
	unit, split, fog bool
	threshold        uint8
	stage            shaderTextStage
	coordinate       string
	lights           int
	clamp, filter    uint32
	mipCount         uint32
	extraLevels      int
	rows, instances  int
}

type shaderTextCache struct {
	current, previous                map[shaderTextKey]string
	environment, previousEnvironment map[environmentTextKey]string
}

func (c *shaderTextCache) advance() {
	c.current, c.previous = c.previous, c.current
	clear(c.current)
	c.environment, c.previousEnvironment = c.previousEnvironment, c.environment
	clear(c.environment)
}

func (c *shaderTextCache) lookup(k shaderTextKey) (string, bool) {
	if c == nil {
		return "", false
	}
	if code, ok := c.current[k]; ok {
		return code, true
	}
	code, ok := c.previous[k]
	if ok {
		c.store(k, code)
	}
	return code, ok
}

func (c *shaderTextCache) store(k shaderTextKey, code string) {
	if c == nil {
		return
	}
	if c.current == nil {
		c.current = make(map[shaderTextKey]string)
	}
	c.current[k] = code
}

func (c *shaderTextCache) emit(k shaderTextKey, build func() (string, error)) (string, error) {
	if code, ok := c.lookup(k); ok {
		return code, nil
	}
	code, err := build()
	if err != nil {
		return "", err
	}
	c.store(k, code)
	return code, nil
}

func (c *shaderTextCache) skinText(k shaderTextKey, build func() (string, bool)) (string, bool) {
	if code, ok := c.lookup(k); ok {
		return code, true
	}
	code, ok := build()
	if ok {
		c.store(k, code)
	}
	return code, ok
}

func (c *shaderTextCache) clipProgram(clip currentSourcePrimitiveClip, code string) (string, error) {
	if err := clip.validate(); err != nil {
		return "", err
	}

	return c.emit(shaderTextKey{source: code, clip: true}, func() (string, error) {
		return currentSourceClipProgram(code)
	})
}

func (c *shaderTextCache) unclippedProgram(clip currentSourcePrimitiveClip, code, position string) (string, error) {
	if err := clip.validate(); err != nil {
		return "", err
	}
	key := shaderTextKey{stage: unclipText, source: code, coordinate: position}
	return c.emit(key, func() (string, error) {
		return currentSourceClipBaseProgram(code, position)
	})
}

func (c *shaderTextCache) checkDisplayCoverage(stage shaderTextStage, code string, alpha nap.NIFAlphaPropertyRaw) error {
	if stage != type1CoverageText && stage != diffuseType1CoverageText && stage != environmentCoverageText && stage != decalEnvironmentCoverageText && stage != oneOneCoverageText {
		return errors.New("unknown display coverage program")
	}
	key := shaderTextKey{stage: stage, source: code, flags: alpha.Flags, threshold: alpha.Threshold}
	_, err := c.emit(key, func() (string, error) {
		switch stage {
		case type1CoverageText:
			return code, sourceDisplayType1CodePostcondition(code, alpha)
		case diffuseType1CoverageText:
			return code, checkType1Alpha(code, alpha, true)
		case oneOneCoverageText:
			return code, sourceDisplayOrdinaryOneOneCodePostcondition(code, &alpha)
		case decalEnvironmentCoverageText:
			return code, checkEnvironmentOutput(code, alpha, false)
		default:
			return code, sourceDisplayEnvironmentCodePostcondition(code, alpha)
		}
	})
	return err
}
