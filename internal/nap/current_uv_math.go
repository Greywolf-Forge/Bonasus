// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/pc24"

func applyCurrentUVTransform(d *CurrentGeometryData, set uint16, previous, next [4]float32) error {
	ru, err := currentUVScaleRatio(next[2], previous[2], "U")
	if err != nil {
		return err
	}
	rv, err := currentUVScaleRatio(next[3], previous[3], "V")
	if err != nil {
		return err
	}
	return d.writeUVSet(set, func(values []NIFVec2) error {

		centerU := pc24.Mul(pc24.Sub(1, float64(ru)), .5)
		if !finite32(previous[0]) {
			return unsupportedCurrent("CURRENT UV old U translation is outside the qualified finite arithmetic")
		}
		oldU := pc24.Mul(float64(previous[0]), float64(ru))
		if !finite32(next[0]) {
			return unsupportedCurrent("CURRENT UV new U translation is outside the qualified finite arithmetic")
		}
		offsetU := float32(pc24.Sub(centerU, pc24.Sub(float64(next[0]), oldU)))
		if !finite32(offsetU) {
			return unsupportedCurrent("CURRENT UV U offset spill is outside the qualified finite arithmetic")
		}

		if !finite32(previous[1]) {
			return unsupportedCurrent("CURRENT UV old V translation is outside the qualified finite arithmetic")
		}
		oldV := pc24.Mul(float64(previous[1]), float64(rv))
		if !finite32(next[1]) {
			return unsupportedCurrent("CURRENT UV new V translation is outside the qualified finite arithmetic")
		}
		deltaV := pc24.Sub(float64(next[1]), oldV)
		centerV := pc24.Mul(pc24.Sub(1, float64(rv)), .5)
		offsetV := float32(pc24.Add(deltaV, centerV))
		if !finite32(offsetV) {
			return unsupportedCurrent("CURRENT UV V offset spill is outside the qualified finite arithmetic")
		}
		for i := range values {
			if !finite32(values[i].X) {
				return unsupportedCurrent("CURRENT UV vertex %d U is outside the qualified finite arithmetic", i)
			}
			u := float32(pc24.Add(pc24.Mul(float64(ru), float64(values[i].X)), float64(offsetU)))
			if !finite32(u) {
				return unsupportedCurrent("CURRENT UV vertex %d U store is outside the qualified finite arithmetic", i)
			}
			values[i].X = u
			if !finite32(values[i].Y) {
				return unsupportedCurrent("CURRENT UV vertex %d V is outside the qualified finite arithmetic", i)
			}
			v := float32(pc24.Add(pc24.Mul(float64(rv), float64(values[i].Y)), float64(offsetV)))
			if !finite32(v) {
				return unsupportedCurrent("CURRENT UV vertex %d V store is outside the qualified finite arithmetic", i)
			}
			values[i].Y = v
		}
		return nil
	})
}

func currentUVScaleRatio(next, previous float32, axis string) (float32, error) {
	if !finite32(next) {
		return 0, unsupportedCurrent("CURRENT UV new %s scale is outside the qualified finite arithmetic", axis)
	}
	if !finite32(previous) || previous == 0 {
		return 0, unsupportedCurrent("CURRENT UV old %s scale is nonfinite or zero at its reached division", axis)
	}
	ratio := float32(pc24.Div(float64(next), float64(previous)))
	if !finite32(ratio) {
		return 0, unsupportedCurrent("CURRENT UV %s scale ratio spill is outside the qualified finite arithmetic", axis)
	}
	return ratio, nil
}
