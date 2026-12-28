// SPDX-License-Identifier: MIT
package nap

func (c *currentTimeController) samplePhysicalSinglePoint3(poseHook bool, sample currentBlendPoint3Sample) ([3]float32, bool, error) {
	family := "LightColor"
	if c.life.kind == "NiMaterialColorController" {
		family = "MaterialColor"
	}
	if c.input == nil && c.scalar == nil && c.point3 == nil && c.singleBlend == nil {
		return [3]float32{}, false, nil
	}
	if c.input != nil || c.scalar != nil || c.point3 != nil && c.singleBlend != nil {
		return [3]float32{}, false, unsupportedCurrent("physical %s requires its actual Point3 input receiver", family)
	}
	if p := c.point3; p != nil {
		if p.life.terminal || p.life.snapshot != c.life.snapshot || !isCurrentPhysicalPoint3Kind(p.life.kind) {
			return [3]float32{}, false, unsupportedCurrent("physical %s reached an unqualified Point3 input", family)
		}
	}
	if b := c.singleBlend; b != nil {
		if b.life == nil || b.life.terminal || b.life.snapshot != c.life.snapshot || b.life.kind != "NiBlendPoint3Interpolator" {
			return [3]float32{}, false, unsupportedCurrent("physical %s reached an unqualified Point3 Blend", family)
		}
		if c.life.snapshot {
			if err := requireSnapshotSingleBlend(c, b); err != nil {
				return [3]float32{}, false, err
			}
		}
	}
	if poseHook {
		return [3]float32{}, false, nil
	}
	var point [3]float32
	var valid bool
	var err error
	if p := c.point3; p != nil {
		if !p.loaded || p.pointKnown != 0x0fff {
			return [3]float32{}, false, unsupportedCurrent("physical %s reached an incomplete Point3 input", family)
		}
		if c.life.snapshot {
			err = requireSnapshotPoint3Sampler(p)
		} else {
			err = p.preparePhysicalPoint3Sampler()
		}
		if err != nil {
			return [3]float32{}, false, err
		}
		point, valid, err = p.sampled.sample(c.state.scaled)
	} else {
		b := c.singleBlend
		point, valid, err = b.samplePoint3(c.state.scaled,
			func(input *trackBinding, at float32) ([3]float32, bool, error) {
				if c.life.snapshot {
					err = b.requireSnapshotPoint3Input(input)
				} else {
					err = b.requirePhysicalPoint3Input(input)
				}
				if err != nil {
					return [3]float32{}, false, err
				}
				if sample == nil {
					return [3]float32{}, false, unsupportedCurrent("physical Point3 Blend lacks its canonical input sampler")
				}
				return sample(input, at)
			})
	}
	return point, valid, err
}
