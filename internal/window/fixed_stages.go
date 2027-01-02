//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

type fixedOperation uint8

const (
	fixedSelect1          fixedOperation = 2
	fixedSelect2          fixedOperation = 3
	fixedModulate         fixedOperation = 4
	fixedModulate2X       fixedOperation = 5
	fixedAdd              fixedOperation = 7
	fixedBlendTexture     fixedOperation = 13
	fixedBumpEnvironment  fixedOperation = 22
	fixedBumpEnvLuminance fixedOperation = 23
)

type fixedArgument uint8

const (
	fixedDiffuse       fixedArgument = 0
	fixedCurrent       fixedArgument = 1
	fixedTexel         fixedArgument = 2
	fixedTexelAlphaRGB fixedArgument = 0x22
)

type fixedReader int

const (
	fixedNoReader    fixedReader = -1
	fixedEnvironment fixedReader = -2
	fixedShadow      fixedReader = -3
)

type fixedStage struct {
	reader                      fixedReader
	color, alpha                fixedOperation
	color1, color2, alpha1, al2 fixedArgument
}

const (
	fixedOne       = 0
	fixedZero      = 1
	fixedSrcColor  = 2
	fixedSrcAlpha  = 6
	fixedInvSrcAlp = 7
)

type fixedPass struct {
	authored bool
	src, dst uint16
	stages   []fixedStage
}

type fixedMaterial struct {
	apply     uint32
	alpha     uint16
	base      bool
	dark      bool
	detail    bool
	gloss     bool
	glow      bool
	bump      bool
	decals    []int
	shadow    bool
	envmap    bool
	stages    int
	bumpStage fixedOperation
}

type fixedBuilder struct {
	passes    []fixedPass
	open      bool
	room      int
	baseAlpha bool
	diffuse   bool
	limit     int
	base      bool
}

func (b *fixedBuilder) start(src, dst uint16, baseAlpha, diffuse bool) {
	if b.open {
		return
	}
	b.passes = append(b.passes, fixedPass{authored: len(b.passes) == 0, src: src, dst: dst})
	b.open, b.baseAlpha, b.diffuse, b.room = true, baseAlpha, diffuse, b.limit
	if baseAlpha {
		b.room--
	}
}

func (b *fixedBuilder) continues(src, dst uint16) bool {
	if !b.open || len(b.passes) == 1 {
		return true
	}
	p := &b.passes[len(b.passes)-1]
	return p.src == src && p.dst == dst
}

func (b *fixedBuilder) stage(reader fixedReader) *fixedStage {
	p := &b.passes[len(b.passes)-1]
	s := fixedStage{reader: reader, color: fixedSelect1, alpha: fixedSelect2,
		color1: fixedTexel, color2: fixedCurrent, alpha1: fixedTexel, al2: fixedCurrent}
	if reader == fixedNoReader {
		s.color1, s.alpha1 = fixedDiffuse, fixedDiffuse
		if b.diffuse {
			s.alpha = fixedSelect1
		}
	} else if b.diffuse {
		s.al2 = fixedDiffuse
	}
	b.diffuse = false
	b.room--
	p.stages = append(p.stages, s)
	return &p.stages[len(p.stages)-1]
}

func (b *fixedBuilder) close(withBase bool) {
	if !b.open {
		return
	}
	if b.baseAlpha && withBase {
		s := b.stage(0)
		s.color, s.alpha, s.al2 = fixedSelect2, fixedModulate, fixedDiffuse
	}
	b.open, b.room = false, 0
}

func (m *fixedMaterial) emptyReplace() bool {
	return m.apply == 0 && !m.base && !m.dark && !m.detail && !m.glow && !m.shadow && !m.envmap && len(m.decals) == 0
}

func (m *fixedMaterial) passes() []fixedPass {
	b := &fixedBuilder{limit: m.stages, base: m.base}
	lit := m.apply != 0
	blends := false
	source, destination := m.alpha>>1&15, m.alpha>>5&15
	if m.alpha&1 != 0 {
		blends = source >= 6 && source <= 10 || destination >= 6 && destination <= 10
	}
	coverage := blends || m.alpha&0x200 != 0
	baseAlpha := coverage && m.base && m.apply != 1
	diffuseAlpha := coverage && lit
	addSource := uint16(fixedOne)
	if blends {
		addSource = source
	}

	lights, colors := 0, 0
	if m.dark {
		lights = 1
	}
	if m.base {
		colors++
	}
	if m.detail {
		colors++
	}
	for lit || lights+colors > 0 {
		need := colors
		if lit && (lights > 1 || colors == 0) {
			need++
		}
		last := false
		if len(b.passes) == 0 {
			last = need+lights <= m.stages
		} else if lights == 0 {
			last = need <= m.stages
		}
		alphaTail := !last && baseAlpha
		if lights > 0 {
			b.start(addSource, fixedOne, alphaTail, !last && diffuseAlpha)
		} else {
			b.start(fixedZero, fixedSrcColor, alphaTail, !last && diffuseAlpha)
		}
		staged := false
		if m.dark && lights > 0 && b.room > 0 {
			s := b.stage(1)
			if lit {
				s.color, s.color2, s.alpha, s.al2 = fixedModulate, fixedDiffuse, fixedSelect2, fixedDiffuse
				lit = false
			}
			staged, lights = true, lights-1
		}
		if !last {
			b.close(m.base)
			continue
		}
		if m.base && colors > 0 {
			s := b.stage(0)
			switch {
			case staged && diffuseAlpha && !lit:
				s.color, s.alpha = fixedModulate, fixedModulate
			case staged:
				s.color, s.alpha = fixedModulate, fixedSelect1
			case lit:
				s.color, s.color2, s.alpha, s.al2 = fixedModulate, fixedDiffuse, fixedModulate, fixedDiffuse
				lit = false
			default:
				s.color, s.alpha = fixedSelect1, fixedSelect1
			}
			staged = true
		}
		if m.detail && colors > 0 {
			s := b.stage(2)
			s.color = fixedModulate2X
			if !staged {
				s.color2, s.al2, s.alpha = fixedDiffuse, fixedDiffuse, fixedModulate2X
				lit, staged = false, true
			}
		}
		colors = 0
		if lit {
			s := b.stage(fixedNoReader)
			s.color, s.alpha = fixedSelect1, fixedSelect1
			if staged && m.apply == 2 {
				s.color, s.alpha = fixedModulate, fixedModulate
			}
			lit = false
		}
	}

	next := 0
	if len(m.decals) > 0 {
		if len(b.passes) <= 1 && !blends && m.alpha&0x200 == 0 && m.apply == 0 && b.open {
			for next < len(m.decals) && b.room > 0 {
				b.stage(fixedReader(m.decals[next])).color = fixedBlendTexture
				next++
			}
			if next < len(m.decals) {
				b.close(false)
			}
		} else {
			b.close(m.base)
		}
		for next < len(m.decals) {
			b.start(fixedSrcAlpha, fixedInvSrcAlp, false, false)
			s := b.stage(fixedReader(m.decals[next]))
			next++
			if m.apply != 0 {
				s.color, s.color2, s.alpha, s.al2 = fixedModulate, fixedDiffuse, fixedModulate, fixedDiffuse
				b.close(false)
				continue
			}
			s.color, s.color2, s.alpha = fixedModulate, fixedTexelAlphaRGB, fixedSelect1
			for next < len(m.decals) && b.room > 0 {
				s = b.stage(fixedReader(m.decals[next]))
				s.color, s.alpha = fixedBlendTexture, fixedAdd
				next++
			}
			if next < len(m.decals) {
				b.close(false)
			}
		}
	}

	if m.shadow {
		if !b.continues(fixedZero, fixedSrcColor) || b.open && b.room == 0 {
			b.close(m.base)
		}
		staged := b.open
		b.start(fixedZero, fixedSrcColor, baseAlpha, diffuseAlpha)
		s := b.stage(fixedShadow)
		if staged {
			s.color = fixedModulate
		}
	}

	if m.envmap {
		bump, gloss := m.bump && m.bumpStage != 0, m.gloss
		need := func() int {
			n := 1
			for _, used := range [...]bool{bump, gloss, baseAlpha} {
				if used {
					n++
				}
			}
			return n
		}
		if need() > m.stages && gloss {
			gloss = false
		}
		if need() > m.stages {
			bump = false
		}
		readers := need()
		if baseAlpha {
			readers--
		}
		if gloss || !b.continues(fixedOne, fixedOne) || b.open && b.room < readers {
			b.close(m.base)
		}
		staged := b.open
		b.start(addSource, fixedOne, baseAlpha, diffuseAlpha)
		if bump {
			b.stage(5).color = m.bumpStage
		}
		s := b.stage(fixedEnvironment)
		if staged {
			s.color = fixedAdd
		}
		if gloss {
			b.stage(3).color = fixedModulate
		}
	}

	if m.glow {
		if !b.continues(fixedOne, fixedOne) || b.open && b.room == 0 {
			b.close(m.base)
		}
		staged := b.open
		b.start(addSource, fixedOne, baseAlpha, diffuseAlpha)
		s := b.stage(4)
		if staged {
			s.color = fixedAdd
		}
	}
	b.close(m.base)
	return b.passes
}
