// SPDX-License-Identifier: MIT
package lsystem

import "fmt"

func CityDecorationAllowed(attributes []AttributePayload, context CityContext) (bool, error) {
	return cityDefinitionAllowed(attributes, context, false)
}

func CityDecorationScale(artScale, groundScale float32, p DefinitionPrecision) (float32, error) {
	if !p.valid() || !finiteRegion(artScale) || !finiteRegion(groundScale) {
		return 0, fmt.Errorf("unadmitted City decoration scale input/profile")
	}
	return float32(p.mul(float64(artScale), float64(groundScale))), nil
}

func CityDecorationAllowedFrom(attributes []AttributePayload, source CityAttributeSource) (bool, error) {
	return cityDefinitionAllowedFrom(attributes, source, false)
}
