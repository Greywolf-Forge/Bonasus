// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

func currentLegacyParticleVersion(version uint32) bool {
	return version >= 0x04010007
}
func currentLegacyParticleAVKind(kind string) bool {
	return kind == "NiParticles" || kind == "NiAutoNormalParticles" || kind == "NiRotatingParticles" || kind == "NiParticleMeshes"
}
func currentLegacyParticleDataKind(kind string) bool {
	return kind == "NiParticlesData" || kind == "NiAutoNormalParticlesData" || kind == "NiRotatingParticlesData" || kind == "NiParticleMeshesData"
}
func (n *plotCurrentAV) legacyParticle() bool {
	return n != nil && !n.replaced && n.record != nil && currentLegacyParticleAVKind(n.record.Type)
}

type currentLegacyParticleData struct {
	meshes         *currentLegacyParticleMeshes
	arrays         NIFParticleArrays
	rotating       bool
	active         uint16
	loadPhase      string
	radiiKnown     bool
	sizesReadBytes int
	sizeTail       [3]byte
	rotationWords  int
	execution      *currentPlotExecutionState
}

func (p *currentLegacyParticleData) updatable() bool {
	return p != nil && p.execution != nil && !p.execution.closed
}

func (p *currentLegacyParticleData) snapshot() *currentLegacyParticleData {
	if p == nil {
		return nil
	}
	copy := *p
	copy.execution = nil
	copy.meshes = nil
	copy.arrays.Radii = slices.Clone(p.arrays.Radii)
	copy.arrays.Sizes = slices.Clone(p.arrays.Sizes)
	copy.arrays.Rotations = slices.Clone(p.arrays.Rotations)
	copy.arrays.Angles = slices.Clone(p.arrays.Angles)
	copy.arrays.Axes = slices.Clone(p.arrays.Axes)
	return &copy
}

func (r *nifRecordReader) readCurrentLegacyParticleData() error {
	s := r.sourceStream
	if s == nil || !currentLegacyParticleVersion(r.version) {
		return unsupportedCurrent("SOURCE old ParticleData requires its physical receiver")
	}
	d := s.records[r.sourceRecord].geometryData
	if d == nil || d.current == nil || d.legacyParticles == nil {
		return errors.New("SOURCE old ParticleData lost its physical factory")
	}
	if err := d.live(); err != nil {
		return err
	}
	p, life := d.legacyParticles, d.current
	if p.loadPhase != "constructed" {
		return unsupportedCurrent("SOURCE old ParticleData Load cannot replay its %s prefix", p.loadPhase)
	}
	p.loadPhase = "geometry-base"
	if err := r.readNiGeometryData(); err != nil {
		return err
	}
	count := int(d.value.VertexCount)
	f := nifFields{r: r}
	p.loadPhase = "radii"
	p.arrays.Radii = make([]float32, count)
	life.buffers |= geometryParticleRadii
	radius, radiiFlag := float32(1), uint8(0)
	if r.version < 0x0a00010d {
		radius = f.float()
	} else {
		radiiFlag = f.byte()
	}
	if f.err != nil {
		return f.err
	}
	for j := range p.arrays.Radii {
		p.arrays.Radii[j] = radius
	}
	if radiiFlag != 0 {
		if err := readLegacyParticleFloats(&f, p.arrays.Radii); err != nil {
			return err
		}
	}
	p.radiiKnown = true
	p.loadPhase = "active"
	active := f.half()
	if f.err != nil {
		return f.err
	}
	p.active = active
	p.loadPhase = "sizes-presence"
	sizesFlag := f.byte()
	if f.err != nil {
		return f.err
	}
	p.loadPhase = "sizes"
	p.arrays.Sizes = make([]float32, count)
	life.buffers |= geometryParticleSizes
	if sizesFlag != 0 {
		f.sourceBytes(uint64(count)*4, func(raw []byte) error {
			p.sizesReadBytes = len(raw)
			for j := 0; j < len(raw)/4; j++ {
				p.arrays.Sizes[j] = math.Float32frombits(binary.LittleEndian.Uint32(raw[j*4:]))
			}
			copy(p.sizeTail[:], raw[len(raw)/4*4:])
			return nil
		})
		if f.err != nil {
			return f.err
		}
	} else {
		for j := range p.arrays.Sizes {
			p.arrays.Sizes[j] = 1
		}
		p.sizesReadBytes = count * 4
	}
	var rotationsFlag uint8
	if p.rotating {
		p.loadPhase = "rotations-presence"
		rotationsFlag = f.byte()
		if f.err != nil {
			return f.err
		}
		p.loadPhase = "rotations"
		p.arrays.Rotations = make([][4]float32, count)
		life.buffers |= geometryParticleRotations
		if rotationsFlag != 0 {
			for j := range p.arrays.Rotations {
				for component := range p.arrays.Rotations[j] {

					value := f.float()
					if f.err != nil {
						return f.err
					}
					p.arrays.Rotations[j][component] = value
					p.rotationWords++
				}
			}
		} else {
			for j := range p.arrays.Rotations {
				p.arrays.Rotations[j] = [4]float32{1, 0, 0, 0}
			}
			p.rotationWords = count * 4
		}
	}
	if !p.rotating && r.version >= 0x05000008 {

		p.loadPhase = "rotations-presence"
		rotationsFlag = f.byte()
		if f.err != nil {
			return f.err
		}
		if rotationsFlag != 0 {
			p.loadPhase = "rotations"
			rows := make([][4]float32, count)
			p.arrays.Rotations = rows
			life.buffers |= geometryParticleRotations
			for j := range rows {
				for component := range rows[j] {
					value := f.float()
					if f.err != nil {
						return f.err
					}
					rows[j][component] = value
					p.rotationWords++
				}
			}
			if r.version <= 0x0a000100 {
				p.arrays.Rotations = nil
				life.freed |= geometryParticleRotations
			}
		}
	}
	if r.version < 0x0a000110 {
		d.maskConsistency(0x0fff, 0x8000)
	}
	var anglesFlag, axesFlag uint8
	if r.version >= 0x0a030005 {
		p.loadPhase = "angles"
		anglesFlag = f.byte()
		if f.err != nil {
			return f.err
		}
		if anglesFlag != 0 {
			p.arrays.Angles = make([]float32, count)
			life.buffers |= geometryParticleAngles
			if err := readLegacyParticleFloats(&f, p.arrays.Angles); err != nil {
				return err
			}
		}
		p.loadPhase = "axes"
		axesFlag = f.byte()
		if f.err != nil {
			return f.err
		}
		if axesFlag != 0 {
			p.arrays.Axes = make([]NIFVec3, count)
			life.buffers |= geometryParticleAxes
			for j := range p.arrays.Axes {
				v := NIFVec3{X: f.float(), Y: f.float(), Z: f.float()}
				if f.err != nil {
					return f.err
				}
				p.arrays.Axes[j] = v
			}
		}
	}
	p.loadPhase, life.loaded = "loaded", true

	immutableArrays := p.snapshot().arrays
	r.particleData = &NIFParticleData{VersionCode: r.version,
		Geometry: d.value.NIFGeometryDataRaw, NIFParticleArrays: immutableArrays,
		Active: p.active, RadiiFlag: radiiFlag, SizesFlag: sizesFlag, RotationsFlag: rotationsFlag,
		AnglesFlag: anglesFlag, AxesFlag: axesFlag,
	}
	if r.version <= 0x0a000100 {
		r.particleData.Old = &NIFOldParticleData{Radius: &radius, SizesFlag: uint32(sizesFlag),
			RotationsFlag: uint32(rotationsFlag), Rotations: immutableArrays.Rotations}
	}
	return nil
}

func readLegacyParticleFloats(f *nifFields, dst []float32) error {
	for j := range dst {
		v := f.float()
		if f.err != nil {
			return f.err
		}
		dst[j] = v
	}
	return nil
}
