// SPDX-License-Identifier: MIT
package nap

import "errors"

func (g *CurrentGlobe) CaptureActive() (bool, error) {
	if err := g.Ready(); err != nil {
		return false, err
	}
	return g.byte128 != 0, nil
}

func (g *CurrentGlobe) NormalAt(point [3]float32) ([3]float32, error) {
	if err := g.Ready(); err != nil {
		return [3]float32{}, err
	}
	if g.inputs.Current == nil {
		return [3]float32{}, unsupportedCurrent("globe projection: cannot query the current terrain")
	}
	current, err := g.inputs.Current()
	if err != nil {
		return [3]float32{}, err
	}
	if current == nil {
		return [3]float32{}, errors.New("globe projection: current terrain is null")
	}
	xy, err := globeNormalizedCurrent([2]float32{point[0], point[1]}, current.dimensions,
		func() (bool, error) {
			if current.inputs.WrapX == nil {
				return false, unsupportedCurrent("globe projection: horizontal wrap query is missing")
			}
			return current.inputs.WrapX()
		},
		func() (bool, error) {
			if current.inputs.WrapY == nil {
				return false, unsupportedCurrent("globe projection: vertical wrap query is missing")
			}
			return current.inputs.WrapY()
		})
	if err != nil {
		return [3]float32{}, err
	}
	if g.terrain == nil || g.inputs.WrapY == nil {
		return [3]float32{}, unsupportedCurrent("globe projection: saved terrain or vertical wrap query is missing")
	}
	wrap, err := g.inputs.WrapY()
	if err != nil {
		return [3]float32{}, err
	}
	basis := g.terrain.basis(xy, 0, wrap)
	return [3]float32{basis[2], basis[5], basis[8]}, nil
}
