// SPDX-License-Identifier: MIT
package nap

import "errors"

func (a *CurrentActor) sampleInputFloat(input *trackBinding, at float32) (float32, bool, error) {
	if input == nil || input.scalar == nil {
		return 0, false, errors.New("CURRENT Float slot lost its typed input")
	}
	return a.floats.sample(input, at)
}
