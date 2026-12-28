// SPDX-License-Identifier: MIT
package session

func applyUnitSubWater(sourceKind int32, cull *float32, renderClass *int, belowWater, initialAlpha func() (bool, error)) error {
	if sourceKind == 2 {
		return nil
	}
	below, err := belowWater()
	if err != nil {
		return err
	}
	if !below {
		return nil
	}
	*cull = 0
	alpha, err := initialAlpha()
	if err != nil {
		return err
	}
	if alpha {
		*renderClass = 0
	} else {
		*renderClass = 5
	}
	return nil
}
