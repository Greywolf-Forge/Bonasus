// SPDX-License-Identifier: MIT
package nap

import "errors"

func (d *CurrentLightDevice) ObserveMaterialSourceRenderState(state, value uint32) error {
	if err := d.valid(); err != nil {
		return err
	}
	if d.projectionProof != nil {
		return unsupportedCurrent("CURRENT material-source observation cannot mix with projection-only frame history")
	}
	if value > 2 {
		return errors.New("CURRENT material-source observation exceeds its admitted selector domain")
	}
	switch state {
	case 145:
		d.diffuseSource = value
	case 147:
		d.ambientSource = value
	case 148:
		d.emissiveSource = value
	default:
		return unsupportedCurrent("CURRENT material-source observation has unqualified render state %d", state)
	}
	d.sourceBound = true
	return nil
}
