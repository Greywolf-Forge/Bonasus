// SPDX-License-Identifier: MIT
package lsystem

import (
	"errors"
	"math"
)

func CityRegionQueryRadius(plotSize float32, p DefinitionPrecision) (float32, error) {
	if !p.valid() || !finiteRegion(plotSize) {
		return 0, errors.New("City Region query radius lacks admitted source operands")
	}
	value := float32(p.mul(float64(plotSize), float64(math.Float32frombits(0x3f87c41e))))
	if !finiteRegion(value) {
		return 0, errors.New("City Region query radius exceeds finite source domain")
	}
	return value, nil
}

func CityDirectCutRadius(plotSize, treeCutScale float32, p DefinitionPrecision) (float32, error) {
	if !p.valid() || !finiteRegion(plotSize) || !finiteRegion(treeCutScale) {
		return 0, errors.New("City direct-cut radius lacks admitted source operands")
	}
	value := float32(p.mul(p.mul(float64(plotSize), float64(treeCutScale)), 0.5))

	return value, nil
}
