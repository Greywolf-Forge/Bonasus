// SPDX-License-Identifier: MIT
package nap

import "math"

func (dst *CurrentImport) cloneNativeCurrentLights(source *CurrentImport, owners map[int32]bool) {
	for record, value := range source.lightValues {
		if !owners[record] {
			continue
		}
		if dst.lightValues == nil {
			dst.lightValues = make(map[int32]*CurrentLightState)
		}
		dst.lightValues[record] = copyCurrentLight(value)
	}
	for record, control := range source.lightControls {
		if !owners[control.source] {
			continue
		}
		if dst.lightControls == nil {
			dst.lightControls = make(map[int32]*currentLightController)
		}
		copy := *control

		copy.state.scaled = -math.MaxFloat32
		dst.lightControls[record] = &copy
	}
}
