// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"math"
)

func currentSourceCompactTransformRead(p *currentTransformInterpolator) error {
	if p == nil || p.life.kind != "NiBSplineCompTransformInterpolator" ||
		p.life.snapshot || p.life.terminal || p.life.retired {
		return unsupportedCurrent("SOURCE compact Transform field requires a live physical receiver")
	}
	return nil
}

func currentSourceCompactTransformFields(p *currentTransformInterpolator) (*KFCompact, error) {
	if err := currentSourceCompactTransformRead(p); err != nil {
		return nil, err
	}
	if p.compact == nil {
		return nil, unsupportedCurrent("SOURCE compact Transform lost its physical field storage")
	}
	return p.compact, nil
}

func currentSourceCompactFloatRead(p *currentScalarInterpolator) error {
	if p == nil || p.life.kind != "NiBSplineCompFloatInterpolator" ||
		p.life.snapshot || p.life.terminal || p.life.retired {
		return unsupportedCurrent("SOURCE compact Float field requires a live physical receiver")
	}
	return nil
}

func currentSourceCompactFloatFields(p *currentScalarInterpolator) (*KFCompactChannel, error) {
	if err := currentSourceCompactFloatRead(p); err != nil {
		return nil, err
	}
	if p.compact == nil {
		return nil, unsupportedCurrent("SOURCE compact Float lost its physical field storage")
	}
	return p.compact, nil
}

func currentSourceCompactPoint3Read(p *currentPoint3Interpolator) error {
	if p == nil || p.life.kind != "NiBSplineCompPoint3Interpolator" ||
		p.life.snapshot || p.life.terminal || p.life.retired {
		return unsupportedCurrent("SOURCE compact Point3 field requires a live physical receiver")
	}
	return nil
}

func currentSourceCompactPoint3Fields(p *currentPoint3Interpolator) (*KFCompactChannel, error) {
	if err := currentSourceCompactPoint3Read(p); err != nil {
		return nil, err
	}
	if p.compact == nil {
		return nil, unsupportedCurrent("SOURCE compact Point3 lost its physical field storage")
	}
	return p.compact, nil
}

func currentSourceCompactDataRead(d *currentCompactData) error {
	if d == nil || !d.physical || d.life.kind != "NiBSplineData" ||
		d.life.snapshot || d.life.terminal || d.life.retired {
		return unsupportedCurrent("SOURCE compact Data field requires a live physical receiver")
	}
	return nil
}

func currentSourceCompactBasisRead(b *currentCompactBasis) error {
	if b == nil || !b.physical || b.life.kind != "NiBSplineBasisData" ||
		b.life.snapshot || b.life.terminal || b.life.retired {
		return unsupportedCurrent("SOURCE compact Basis field requires a live physical receiver")
	}
	return nil
}

func (s *currentSourceStream) registerSaveCompactTransform(p *currentTransformInterpolator) error {
	if err := currentSourceCompactTransformRead(p); err != nil {
		return err
	}
	if p.compactData != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{compactData: p.compactData}); err != nil {
			return err
		}
	}
	if err := currentSourceCompactTransformRead(p); err != nil {
		return err
	}
	if p.compactBasis != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{compactBasis: p.compactBasis}); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) saveCompactTransform(p *currentTransformInterpolator) error {
	c, err := currentSourceCompactTransformFields(p)
	if err != nil {
		return err
	}
	if err := s.saveFloat(c.Start); err != nil {
		return err
	}
	c, err = currentSourceCompactTransformFields(p)
	if err != nil {
		return err
	}
	if err := s.saveFloat(c.Stop); err != nil {
		return err
	}
	if err := currentSourceCompactTransformRead(p); err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{compactData: p.compactData}); err != nil {
		return err
	}
	if err := currentSourceCompactTransformRead(p); err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{compactBasis: p.compactBasis}); err != nil {
		return err
	}
	if err := currentSourceCompactTransformRead(p); err != nil {
		return err
	}
	pose := &p.value.Pose
	if p.sampled != nil {
		pose = &p.sampled.value
	}
	if err := s.savePoseWithReadGuard(pose, func() error {
		return currentSourceCompactTransformRead(p)
	}); err != nil {
		return err
	}
	for i := 0; i < 3; i++ {
		c, err = currentSourceCompactTransformFields(p)
		if err != nil {
			return err
		}
		if err := s.saveU32(c.Handles[i]); err != nil {
			return err
		}
	}
	c, err = currentSourceCompactTransformFields(p)
	if err != nil {
		return err
	}
	var raw [24]byte
	for i, value := range c.Ranges {
		binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(value))
	}
	return s.saveBytes(raw[:])
}

func (s *currentSourceStream) registerSaveCompactFloat(p *currentScalarInterpolator) error {
	if err := currentSourceCompactFloatRead(p); err != nil {
		return err
	}
	if p.compactData != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{compactData: p.compactData}); err != nil {
			return err
		}
	}
	if err := currentSourceCompactFloatRead(p); err != nil {
		return err
	}
	if p.compactBasis != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{compactBasis: p.compactBasis}); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) saveCompactFloat(p *currentScalarInterpolator) error {
	c, err := currentSourceCompactFloatFields(p)
	if err != nil {
		return err
	}
	if err := s.saveFloat(c.Start); err != nil {
		return err
	}
	c, err = currentSourceCompactFloatFields(p)
	if err != nil {
		return err
	}
	if err := s.saveFloat(c.Stop); err != nil {
		return err
	}
	if err := currentSourceCompactFloatRead(p); err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{compactData: p.compactData}); err != nil {
		return err
	}
	if err := currentSourceCompactFloatRead(p); err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{compactBasis: p.compactBasis}); err != nil {
		return err
	}
	if err := currentSourceCompactFloatRead(p); err != nil {
		return err
	}
	if p.floating == nil || p.scalarKnown != 0x0f {
		return unsupportedCurrent("SOURCE compact Float Save reached unknown scalar bytes")
	}
	if err := s.saveFloat(p.floating.value); err != nil {
		return err
	}
	c, err = currentSourceCompactFloatFields(p)
	if err != nil {
		return err
	}
	if err := s.saveU32(c.Handle); err != nil {
		return err
	}
	c, err = currentSourceCompactFloatFields(p)
	if err != nil {
		return err
	}
	var raw [8]byte
	binary.LittleEndian.PutUint32(raw[:4], math.Float32bits(c.Bias))
	binary.LittleEndian.PutUint32(raw[4:], math.Float32bits(c.Multiplier))
	return s.saveBytes(raw[:])
}

func (s *currentSourceStream) registerSaveCompactPoint3(p *currentPoint3Interpolator) error {
	if err := currentSourceCompactPoint3Read(p); err != nil {
		return err
	}
	if p.compactData != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{compactData: p.compactData}); err != nil {
			return err
		}
	}
	if err := currentSourceCompactPoint3Read(p); err != nil {
		return err
	}
	if p.compactBasis != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{compactBasis: p.compactBasis}); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) saveCompactPoint3(p *currentPoint3Interpolator) error {
	c, err := currentSourceCompactPoint3Fields(p)
	if err != nil {
		return err
	}
	if err := s.saveFloat(c.Start); err != nil {
		return err
	}
	c, err = currentSourceCompactPoint3Fields(p)
	if err != nil {
		return err
	}
	if err := s.saveFloat(c.Stop); err != nil {
		return err
	}
	if err := currentSourceCompactPoint3Read(p); err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{compactData: p.compactData}); err != nil {
		return err
	}
	if err := currentSourceCompactPoint3Read(p); err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{compactBasis: p.compactBasis}); err != nil {
		return err
	}
	for axis := 0; axis < 3; axis++ {
		if err := currentSourceCompactPoint3Read(p); err != nil {
			return err
		}
		mask := uint16(0x0f) << (axis * 4)
		if p.sampled == nil || p.pointKnown&mask != mask {
			return unsupportedCurrent("SOURCE compact Point3 Save reached unknown axis%d bytes", axis)
		}
		if err := s.saveFloat(p.sampled.value[axis]); err != nil {
			return err
		}
	}
	c, err = currentSourceCompactPoint3Fields(p)
	if err != nil {
		return err
	}
	if err := s.saveU32(c.Handle); err != nil {
		return err
	}
	c, err = currentSourceCompactPoint3Fields(p)
	if err != nil {
		return err
	}
	var raw [8]byte
	binary.LittleEndian.PutUint32(raw[:4], math.Float32bits(c.Bias))
	binary.LittleEndian.PutUint32(raw[4:], math.Float32bits(c.Multiplier))
	return s.saveBytes(raw[:])
}

func (s *currentSourceStream) saveCompactData(d *currentCompactData) error {
	if err := currentSourceCompactDataRead(d); err != nil {
		return err
	}
	if err := s.saveU32(d.floatCount); err != nil {
		return err
	}
	if err := currentSourceCompactDataRead(d); err != nil {
		return err
	}
	if count := d.floatCount; count != 0 {
		var points []float32
		if d.source != nil {
			points = d.source.FloatPoints
		}
		size := count * uint32(4)
		var raw []byte
		if size != 0 {
			if d.allocated&1 == 0 || d.freed&1 != 0 || uint64(size) > uint64(len(points))*4 {
				return unsupportedCurrent("SOURCE compact Data Save lost its reached Float allocation")
			}
			raw = make([]byte, int(size))
			for i := 0; i < len(raw)/4; i++ {
				binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(points[i]))
			}
		}
		if err := s.saveBytes(raw); err != nil {
			return err
		}
	}
	if err := currentSourceCompactDataRead(d); err != nil {
		return err
	}
	if err := s.saveU32(d.shortCount); err != nil {
		return err
	}
	if err := currentSourceCompactDataRead(d); err != nil {
		return err
	}
	if count := d.shortCount; count != 0 {
		var points []int16
		if d.source != nil {
			points = d.source.ShortPoints
		}
		size := count * uint32(2)
		var raw []byte
		if size != 0 {
			if d.allocated&2 == 0 || d.freed&2 != 0 || uint64(size) > uint64(len(points))*2 {
				return unsupportedCurrent("SOURCE compact Data Save lost its reached Short allocation")
			}
			raw = make([]byte, int(size))
			for i := 0; i < len(raw)/2; i++ {
				binary.LittleEndian.PutUint16(raw[i*2:], uint16(points[i]))
			}
		}
		return s.saveBytes(raw)
	}
	return nil
}

func (s *currentSourceStream) saveCompactBasis(b *currentCompactBasis) error {
	if err := currentSourceCompactBasisRead(b); err != nil {
		return err
	}
	count, err := b.read(0, "save control point count")
	if err != nil {
		return err
	}
	return s.saveU32(count)
}
